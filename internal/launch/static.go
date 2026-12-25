package launch

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
)

// serveStatic serves an app that only has files for the browser
func serveStatic(dir, fallback, addr string) (*running, error) {
	root, err := os.OpenRoot(dir) // nothing outside can be asked for
	if err != nil {
		return nil, err
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		root.Close()
		return nil, err
	}
	s := &http.Server{Handler: static{root, fallback}, ReadHeaderTimeout: 10 * time.Second}
	r := &running{ended: make(chan error, 1), kill: func() { s.Close() }}
	r.stop = func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), stopTime)
			defer cancel()
			s.Shutdown(ctx)
		}()
	}
	go func() {
		err := s.Serve(l)
		root.Close()
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		r.ended <- err
	}()
	return r, nil
}

// types has the kinds of files that browsers are strict about. Go asks the
// system for them, and on some Windows computers scripts are plain text, which
// browsers refuse to run.
var types = map[string]string{
	".html": "text/html; charset=utf-8", ".css": "text/css; charset=utf-8",
	".js": "text/javascript; charset=utf-8", ".mjs": "text/javascript; charset=utf-8", ".wasm": "application/wasm",
	".json": "application/json", ".webmanifest": "application/manifest+json", ".svg": "image/svg+xml",
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
	".avif": "image/avif", ".ico": "image/x-icon", ".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf",
}

type static struct {
	root     *os.Root
	fallback string
}

func (s static) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "this address only has files", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	for _, try := range []string{name, name + ".html", path.Join(name, "index.html")} {
		if s.send(w, r, try, http.StatusOK) {
			return
		}
	}
	// The browser makes pages for addresses such as /items/3. A missing picture
	// has to stay missing.
	if s.fallback != "" && path.Ext(name) == "" && s.send(w, r, s.fallback, http.StatusOK) {
		return
	}
	if !s.send(w, r, "404.html", http.StatusNotFound) {
		http.NotFound(w, r)
	}
}

// send answers with a file, if there is one with that name
func (s static) send(w http.ResponseWriter, r *http.Request, name string, status int) bool {
	if name == "" {
		return false
	}
	f, err := s.root.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return false
	}
	if path.Ext(name) == ".html" {
		w.Header().Set("Cache-Control", "no-cache") // it names the files of this version
	}
	if t := types[strings.ToLower(path.Ext(name))]; t != "" {
		w.Header().Set("Content-Type", t)
	}
	if status != http.StatusOK {
		w = &withStatus{w, status}
		r.Header.Del("Range")
		r.Header.Del("If-Modified-Since")
	}
	http.ServeContent(w, r, name, info.ModTime(), f)
	return true
}

type withStatus struct {
	http.ResponseWriter
	status int
}

func (w *withStatus) WriteHeader(int) { w.ResponseWriter.WriteHeader(w.status) }
