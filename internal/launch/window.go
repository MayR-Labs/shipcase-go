package launch

import (
	"cmp"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"github.com/MayR-Labs/shipcase-go/internal/window"
)

// hasScreen tells whether a window can be shown at all
func hasScreen() bool {
	switch runtime.GOOS {
	case "linux":
		return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
	case "darwin":
		return os.Getenv("SSH_CONNECTION") == ""
	}
	return true
}

const (
	lockName = "window.lock" // it has the path of the window's program
	pidName  = "window.pid"  // which process holds the lock, since Windows lets nobody read a locked file
)

// onlyWindow makes sure that the app has one window, because a second app
// would work on the same data. It is closed when the app ends.
func onlyWindow(name, home string) (*os.File, error) {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(home, lockName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if lock(f, true, false) != nil {
		program, _ := io.ReadAll(f)
		f.Close()
		return nil, &openError{name, string(program)}
	}
	if err := os.WriteFile(filepath.Join(home, pidName), []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		f.Close()
		return nil, err
	}
	return f, f.Truncate(0)
}

// openError means that the app is open already. program shows its window.
type openError struct{ name, program string }

func (e *openError) Error() string { return e.name + " is already open" }

// nearPort returns the port, or the first free one after it. Nobody types the
// address of a window, so another program on the port doesn't matter. It starts
// at the same one each time, because pages keep data by address.
func nearPort(host, port string) string {
	first, _ := strconv.Atoi(port)
	for n := first; n < first+50 && n < 65536; n++ {
		if l, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(n))); err == nil {
			l.Close()
			return strconv.Itoa(n)
		}
	}
	return port
}

// view is the program that shows the window, while it runs
type view struct {
	cmd    *exec.Cmd
	stdin  io.Closer
	closed chan error    // gets how it ended
	gone   chan struct{} // closes when it has
}

// openWindow shows a page of the app in its own window
func openWindow(b *bundle.Bundle, home, dir, url string, log io.Writer) (*view, error) {
	program := filepath.Join(dir, filepath.FromSlash(b.Window))
	v := &view{cmd: exec.Command(program, windowArgs(b.Window)...), closed: make(chan error, 1), gone: make(chan struct{})}
	v.cmd.Dir = filepath.Dir(program)
	v.cmd.Stdout, v.cmd.Stderr = log, log
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "ELECTRON_") && !strings.HasPrefix(e, "NODE_OPTIONS=") {
			v.cmd.Env = append(v.cmd.Env, e)
		}
	}
	v.cmd.Env = append(v.cmd.Env, window.URL+"="+url, window.Name+"="+cmp.Or(b.Title, b.Name), window.Data+"="+filepath.Join(home, "window"))
	apart(v.cmd)
	var err error
	if v.stdin, err = v.cmd.StdinPipe(); err != nil {
		return nil, err
	}
	if err := v.cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		v.closed <- v.cmd.Wait()
		close(v.gone)
	}()
	return v, nil
}

// close ends the window, if it is still there, and waits until it is gone
func (v *view) close() {
	if v == nil {
		return
	}
	v.stdin.Close()
	quit(v.cmd.Process)
	select {
	case <-v.gone:
	case <-time.After(5 * time.Second):
		v.cmd.Process.Kill()
	}
}

// noWindow explains why the browser opens instead
func noWindow(err error, url string) string {
	why := "The window closed because of a mistake: " + err.Error()
	var code *exec.ExitError
	if errors.As(err, &code) && code.ExitCode() == window.NoneCode {
		why = "This computer has no web view for a window of its own."
		switch runtime.GOOS {
		case "linux":
			why += " To get it, install libwebkit2gtk-4.1-0 (Debian and Ubuntu) or webkit2gtk4.1 (Fedora)."
		case "windows":
			why += " To get it, install the WebView2 Runtime from https://developer.microsoft.com/microsoft-edge/webview2"
		}
	}
	return why + "\nThe app is open in the browser instead, at " + url
}
