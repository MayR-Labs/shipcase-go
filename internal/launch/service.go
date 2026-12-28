package launch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"github.com/MayR-Labs/shipcase-go/internal/envfile"
	"github.com/kardianos/service"
)

// The app can be installed as a service, so that it starts with the computer
// and again after a crash: systemd on Linux, launchd on a Mac, and a Windows
// service.

// unit is the systemd file. Unlike the library's own, it waits for the
// network, may use ports below 1024 without root, and restarts sooner.
const unit = `[Unit]
Description={{Description}}
After=network-online.target
Wants=network-online.target

[Service]
ExecStart={{Path | cmdEscape}}{{range Arguments}} {{. | cmd}}{{end}}
{{if UserName}}User={{UserName}}
{{end}}AmbientCapabilities=CAP_NET_BIND_SERVICE
NoNewPrivileges=yes
Restart=always
RestartSec=5
TimeoutStopSec=30

[Install]
WantedBy=multi-user.target
`

func isRoot() bool { return runtime.GOOS != "windows" && os.Geteuid() == 0 }

// newService describes the service. account is who runs it, if not us.
func newService(b *bundle.Bundle, o options, exe, account string, p service.Interface) (service.Service, error) {
	return service.New(p, &service.Config{
		Name: "shipcase-" + b.Name, DisplayName: b.Name, Description: b.Name + " (packed web app)",
		Executable: exe, Arguments: []string{"run", "--service", "--home", o.home}, UserName: account,
		Option: service.KeyValue{
			"SystemdScript": unit,
			"UserService":   runtime.GOOS == "darwin" && !isRoot(), "RunAtLoad": true,
			// macOS opens files here as the account that runs the app, and
			// doesn't start it if that fails, as it does in /var/log
			"LogDirectory": filepath.Dir(logFile(o.home)),
			"OnFailure":    "restart", "OnFailureDelayDuration": "5s",
		},
	})
}

// installed is where the service keeps its own copy of the program, so that
// it doesn't depend on a file in somebody's downloads
func installed(b *bundle.Bundle, o options) string {
	if isRoot() {
		return filepath.Join("/usr/local/bin", b.Name) // a folder that SELinux lets services run from
	}
	name := b.Name
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(o.home, "bin", name)
}

func control(b *bundle.Bundle, o options, self, command string) error {
	if runtime.GOOS == "linux" && !isRoot() && command != "status" {
		return fmt.Errorf("this needs root. Run: sudo %s %s", self, command)
	}
	exe := installed(b, o)
	s, err := newService(b, o, exe, "", nil)
	if err != nil {
		return err
	}
	switch command {
	case "install":
		err = install(b, o, self, exe)
	case "uninstall":
		s.Stop()
		if err = s.Uninstall(); err == nil {
			if isOurs(exe, b.Name) {
				os.Remove(exe)
			}
			fmt.Printf("%s no longer runs as a service. Its data is still in %s\n", b.Name, o.home)
		}
	case "status":
		status, e := s.Status()
		switch {
		case errors.Is(e, service.ErrNotInstalled):
			fmt.Println("not installed")
		case e != nil:
			return e
		case status == service.StatusRunning:
			fmt.Println("running")
		default:
			fmt.Println("stopped")
		}
		fmt.Printf("settings  %s\nlog       %s\n", filepath.Join(o.home, ".env"), logFile(o.home))
	default:
		err = service.Control(s, command)
	}
	if err != nil && runtime.GOOS == "windows" {
		return fmt.Errorf("%w\nThis needs a terminal that was opened with \"Run as administrator\"", err)
	}
	return err
}

func isOurs(exe, name string) bool {
	b, err := bundle.Open(exe)
	if err != nil {
		return false
	}
	defer b.Close()
	return b.Name == name
}

func install(b *bundle.Bundle, o options, self, exe string) error {
	if _, err := os.Stat(exe); err == nil && !isOurs(exe, b.Name) {
		return fmt.Errorf("%s is another program, so it was left alone. Pack the app with another --name", exe)
	}
	// Don't run a web app as root if somebody used sudo to get here
	account := o.user
	if account == "" && isRoot() {
		account = os.Getenv("SUDO_USER")
	}
	if account == "root" {
		account = ""
	}
	if err := os.MkdirAll(filepath.Dir(logFile(o.home)), 0o700); err != nil {
		return err
	}
	if err := saveSettings(o); err != nil {
		return err
	}
	env, err := settings(b, o)
	if err != nil {
		return err
	}

	s, err := newService(b, o, exe, account, nil)
	if err != nil {
		return err
	}
	_, err = s.Status()
	was := !errors.Is(err, service.ErrNotInstalled)
	if was {
		s.Stop() // an update
	}
	if err := servicePort(o, env, was); err != nil {
		return err
	}
	if was {
		if err := s.Uninstall(); err != nil {
			return err
		}
	}
	if err := copyProgram(self, exe); err != nil {
		return err
	}
	if account != "" && isRoot() {
		if err := giveTo(account, o.home); err != nil {
			return err
		}
	}
	if err := s.Install(); err != nil {
		return err
	}
	if err := s.Start(); err != nil {
		return err
	}
	url := pageURL(env["HOSTNAME"], env["PORT"])
	fmt.Printf("%s %s is installed and starts with this computer.\n", b.Name, b.Version)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if !waitFor(ctx, env["HOSTNAME"]+":"+env["PORT"]) {
		return fmt.Errorf("it doesn't answer at %s yet. Look in %s", url, logFile(o.home))
	}
	fmt.Printf("\nopen      %s\nsettings  %s\nlog       %s\n", url, filepath.Join(o.home, ".env"), logFile(o.home))
	if isRoot() && account == "" {
		fmt.Println("\nIt runs as root. To use another account, install it again with --user NAME")
	}
	return nil
}

// saveSettings keeps --port and --host, and what is in --env-file, for the
// next start
func saveSettings(o options) error {
	file := filepath.Join(o.home, ".env")
	old, err := envfile.Read(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var add strings.Builder
	if o.envFile != "" {
		b, err := os.ReadFile(o.envFile)
		if err != nil {
			return err
		}
		if _, line, err := envfile.Parse(string(b)); err != nil {
			return fmt.Errorf("%s, line %d: %w", o.envFile, line, err)
		}
		have, err := os.ReadFile(file)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if !strings.Contains(string(have), strings.TrimSpace(string(b))) {
			add.WriteString("\n" + strings.TrimSpace(string(b)) + "\n")
		}
	}
	if port := strconv.Itoa(o.port); o.port != 0 && old["PORT"] != port {
		fmt.Fprintf(&add, "\nPORT=%s\n", port)
	}
	if o.host != "" && old["HOST"] != o.host {
		fmt.Fprintf(&add, "\nHOST=%s\n", o.host)
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if len(old) == 0 && add.Len() == 0 {
		if st, err := f.Stat(); err == nil && st.Size() == 0 {
			add.WriteString("# Settings of the app, one NAME=value on each line. The last one wins.\n")
		}
	}
	_, err = f.WriteString(add.String())
	return err
}

func copyProgram(from, to string) error {
	if a, err := os.Stat(from); err == nil {
		if b, err := os.Stat(to); err == nil && os.SameFile(a, b) {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	part := to + ".part"
	defer os.Remove(part)
	out, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if e := out.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(part, to)
}

// giveTo makes an account the owner of a folder and everything in it
func giveTo(account, dir string) error {
	u, err := user.Lookup(account)
	if err != nil {
		return err
	}
	uid, err1 := strconv.Atoi(u.Uid)
	gid, err2 := strconv.Atoi(u.Gid)
	if err := errors.Join(err1, err2); err != nil {
		return err
	}
	return filepath.WalkDir(dir, func(p string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Lchown(p, uid, gid)
	})
}

// daemon is the app while the system's service manager runs it
type daemon struct {
	b    *bundle.Bundle
	o    options
	stop context.CancelFunc
	done chan struct{}
}

func (d *daemon) Start(service.Service) error {
	log, err := openLog(logFile(d.o.home))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.stop, d.done = cancel, make(chan struct{})
	go func() {
		err := start(ctx, d.b, d.o, log, log)
		if err != nil {
			fmt.Fprintln(log, time.Now().Format(time.DateTime), err)
			os.Exit(1) // the service manager starts us again
		}
		close(d.done)
	}()
	return nil
}

func (d *daemon) Stop(service.Service) error {
	d.stop()
	<-d.done
	return nil
}

func runService(b *bundle.Bundle, o options) error {
	s, err := newService(b, o, "", "", &daemon{b: b, o: o})
	if err != nil {
		return err
	}
	return s.Run()
}

func logFile(home string) string { return filepath.Join(home, "logs", "app.log") }

const logSize = 10 << 20

// logWriter is a file that starts again when it is full. One old file is kept.
type logWriter struct {
	mu   sync.Mutex
	path string
	file *os.File
	size int64
}

func openLog(path string) (*logWriter, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	l := &logWriter{path: path}
	return l, l.open()
}

func (l *logWriter) open() error {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	l.file, l.size = f, st.Size()
	return nil
}

// Write never fails, because a full disk should not stop the app
func (l *logWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.size+int64(len(p)) > logSize && l.size > 0 {
		l.file.Close()
		os.Rename(l.path, l.path+".old")
		if l.open() != nil {
			l.size = 0
			return len(p), nil
		}
	}
	n, _ := l.file.Write(p)
	l.size += int64(n)
	return len(p), nil
}
