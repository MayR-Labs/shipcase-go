// Package configure serves a page on this computer to change the project's
// options with.
//
// Whoever can call it can change the project, so it guards against other
// computers (it listens on loopback), other users of this one (every call needs
// a token made for this run), and other websites open in the same browser (Host
// and Origin have to be its own, which also defeats DNS rebinding).
package configure

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/ci"
	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/web"
)

// DefaultPort is tried first
const DefaultPort = 4080

const tokenHeader = "X-Shipcase-Token"

// Server shows the page of one project
type Server struct {
	dir, version, build string
	root                *os.Root // the project's folder, which paths from the page can't leave
	token               string
	handler             http.Handler
	quit                chan struct{}
	once                sync.Once
	lns                 []net.Listener
	port                int
	github              string // where to ask it
	pushing             sync.Mutex

	mu    sync.Mutex
	codes map[string]time.Time // each is exchanged once for the token
	saved bool
}

// New prepares the page for the project in dir. build is the command that the
// person runs next.
func New(dir, version, build string) (*Server, error) {
	if _, err := config.Read(dir); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	s := &Server{dir: dir, version: version, build: build, root: root, github: ci.API, token: random(), quit: make(chan struct{}), codes: map[string]time.Time{}}
	s.handler = s.routes()
	return s, nil
}

func random() string {
	b := make([]byte, 24)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Listen takes the port, or the next free one if another program has it
func (s *Server) Listen(port int) error {
	if port < 0 || port > 65535 {
		return fmt.Errorf("%d is not a port", port)
	}
	var err error
	for p := port; p < port+50 && p <= 65535; p++ {
		if s.lns, err = listen(p); err == nil {
			s.port = s.lns[0].Addr().(*net.TCPAddr).Port
			return nil
		}
	}
	return fmt.Errorf("no port is free: %w", err)
}

// listen takes a port on both loopback addresses. "localhost" may mean either,
// so one of them being busy makes the port busy.
func listen(port int) ([]net.Listener, error) {
	four, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	port = four.Addr().(*net.TCPAddr).Port
	six, err := net.Listen("tcp6", net.JoinHostPort("::1", strconv.Itoa(port)))
	if err == nil {
		return []net.Listener{four, six}, nil
	}
	if probe, perr := net.Listen("tcp6", "[::1]:0"); perr == nil { // IPv6 works here, so the port is taken
		probe.Close()
		four.Close()
		return nil, err
	}
	return []net.Listener{four}, nil
}

// Link opens the page. It holds a code that works once, for a short time, and
// not the token: other users can see the arguments of the program that opens
// the browser. Browsers never send what follows the #.
func (s *Server) Link() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	code := random()
	s.codes[code] = time.Now().Add(30 * time.Minute)
	return fmt.Sprintf("http://localhost:%d/#code=%s", s.port, code)
}

func (s *Server) trade(code string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ends, ok := s.codes[code]
	delete(s.codes, code)
	return ok && time.Now().Before(ends)
}

// Saved tells whether the project's file was written
func (s *Server) Saved() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saved
}

// Serve answers until ctx ends or the person is done
func (s *Server) Serve(ctx context.Context) error {
	defer s.root.Close()
	h := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, ErrorLog: log.New(io.Discard, "", 0)}
	errs := make(chan error, len(s.lns))
	for _, ln := range s.lns {
		go func() { errs <- h.Serve(ln) }()
	}
	var err error
	select {
	case <-ctx.Done():
	case <-s.quit:
	case err = <-errs:
	}
	stop, done := context.WithTimeout(context.Background(), 3*time.Second)
	defer done()
	if h.Shutdown(stop) != nil {
		h.Close()
	}
	return err
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' blob: data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	if err := local(r); err != nil {
		fail(w, http.StatusForbidden, "forbidden", err)
		return
	}
	s.handler.ServeHTTP(w, r)
}

// local checks that the request was made to this computer, by this page
func local(r *http.Request) error {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return errors.New("this page is only on localhost")
	}
	if o := r.Header.Get("Origin"); o != "" {
		if u, err := url.Parse(o); err != nil || u.Scheme != "http" || u.Host != r.Host {
			return errors.New("requests from other websites aren't allowed")
		}
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
	default:
		if strings.HasPrefix(r.URL.Path, "/api/") {
			return errors.New("requests from other websites aren't allowed")
		}
	}
	return nil
}

func (s *Server) routes() http.Handler {
	m := http.NewServeMux()
	files := http.FileServerFS(web.Files())
	m.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		files.ServeHTTP(w, r)
	})
	m.HandleFunc("POST /api/session", func(w http.ResponseWriter, r *http.Request) {
		q, err := read[struct{ Code string }](w, r)
		if err != nil || !s.trade(q.Code) {
			fail(w, http.StatusUnauthorized, "unauthorized", errors.New("this link was used already, or is too old"))
			return
		}
		reply(w, http.StatusOK, map[string]string{"token": s.token})
	})
	for pattern, f := range map[string]func(http.ResponseWriter, *http.Request) (any, error){
		"GET /api/state":     s.state,
		"GET /api/revision":  s.revisionNow,
		"POST /api/check":    s.check,
		"PUT /api/config":    s.save,
		"GET /api/files":     s.files,
		"GET /api/ci":        s.ci,
		"GET /api/ci/builds": s.ciBuilds,
		"POST /api/ci/setup": s.ciSetup,
		"POST /api/ci/build": s.ciBuild,
		"POST /api/finish": func(http.ResponseWriter, *http.Request) (any, error) {
			s.once.Do(func() { close(s.quit) }) // Serve still sends this answer
			return struct{}{}, nil
		},
	} {
		m.HandleFunc(pattern, s.guard(func(w http.ResponseWriter, r *http.Request) {
			v, err := f(w, r)
			var c conflict
			switch {
			case errors.As(err, &c):
				fail(w, http.StatusConflict, "changed", err)
			case err != nil:
				fail(w, http.StatusUnprocessableEntity, "failed", err)
			default:
				reply(w, http.StatusOK, v)
			}
		}))
	}
	m.HandleFunc("GET /api/picture", s.guard(s.picture))
	return m
}

func (s *Server) guard(f http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get(tokenHeader)), []byte(s.token)) != 1 {
			fail(w, http.StatusUnauthorized, "unauthorized", errors.New("this page has no key"))
			return
		}
		f(w, r)
	}
}

// picture sends a PNG file of the project
func (s *Server) picture(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("path")
	if !strings.EqualFold(pathExt(name), ".png") || !fs.ValidPath(name) {
		fail(w, http.StatusNotFound, "not_found", errors.New("that is not a picture in the project"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFileFS(w, r, s.root.FS(), name)
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	e := json.NewEncoder(w)
	e.SetEscapeHTML(false)
	e.Encode(v)
}

func fail(w http.ResponseWriter, status int, code string, err error) {
	reply(w, status, map[string]string{"error": code, "message": err.Error()})
}

// read takes the JSON of a request. A picture can be a few megabytes.
func read[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var v T
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 24<<20))
	d.DisallowUnknownFields()
	if err := d.Decode(&v); err != nil {
		return v, fmt.Errorf("the page sent something wrong: %w", err)
	}
	return v, nil
}
