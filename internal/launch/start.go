package launch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"github.com/MayR-Labs/shipcase-go/internal/semver"
)

// stopTime is how long the app gets to finish what it is doing
const stopTime = 15 * time.Second

// start runs the app until it stops or ctx ends
func start(ctx context.Context, b *bundle.Bundle, o options, stdout, stderr io.Writer) error {
	env, err := settings(b, o)
	if err != nil {
		return err
	}
	show := b.Window != "" && o.window && hasScreen()
	var only *os.File
	if show {
		if only, err = onlyWindow(b.Name, o.home); err != nil {
			return err
		}
		defer only.Close()
	}
	// A second copy would work on the same data. Whoever chooses a port wants
	// one all the same.
	running, at := alone(o.home)
	if running != nil {
		defer running.Close()
	} else if at != "" && !show && !o.service && o.port == 0 && os.Getenv("PORT") == "" {
		if !o.open {
			return fmt.Errorf("%s is running already, at %s", b.Name, at)
		}
		fmt.Fprintf(stderr, "%s is running already. Opening %s\n", b.Name, at)
		openBrowser(at)
		return nil
	}
	if o.port == 0 && !o.service { // or else somebody counts on that port
		wanted := env["PORT"]
		if env["PORT"], err = nearPort(env["HOSTNAME"], wanted); err != nil {
			return err
		}
		if env["PORT"] != wanted && !show {
			fmt.Fprintf(stderr, "Port %s is in use, so %s is at %s\n", wanted, b.Name, pageURL(env["HOSTNAME"], env["PORT"]))
		}
	}
	addr := net.JoinHostPort(env["HOSTNAME"], env["PORT"])
	if !free(env["HOSTNAME"], env["PORT"]) {
		return portInUse(addr)
	}
	if running != nil {
		if err := os.WriteFile(filepath.Join(o.home, runningURL), []byte(pageURL(env["HOSTNAME"], env["PORT"])), 0o600); err != nil {
			return err
		}
	}

	dir, held, err := unpack(b, o.home, stderr)
	if err != nil {
		return err
	}
	defer held.Close()
	// On Windows a double click opens a black window too. It goes away once
	// the app has its own, so what the app says goes in the log.
	hide, console := show && doubleClicked(), stderr
	if hide {
		log, err := openLog(logFile(o.home))
		if err != nil {
			return err
		}
		stdout, stderr = log, log
	}
	app := filepath.Join(dir, bundle.AppDir)
	if err := os.MkdirAll(env["SHIPCASE_DATA"], 0o700); err != nil {
		return err
	}
	if err := persist(filepath.Join(app, filepath.FromSlash(b.Dir)), env["SHIPCASE_DATA"], b.Persist); err != nil {
		return err
	}
	run, err := launchServer(b, dir, env, stdout, stderr, hide)
	if err != nil {
		return err
	}

	ready := make(chan struct{})
	waiting, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		if waitFor(waiting, addr) {
			close(ready)
		}
	}()
	url := pageURL(env["HOSTNAME"], env["PORT"])
	var win *view
	var closed <-chan error // stays nil without a window
	var settled <-chan time.Time
	browse := func(why error) {
		fmt.Fprintln(console, noWindow(why, url))
		openBrowser(url)
		if o.shown != nil {
			o.shown(false)
		}
	}
	for {
		select {
		case <-ready:
			ready = nil
			if show {
				if win, err = openWindow(b, o.home, dir, url, stderr); err != nil {
					browse(err)
				} else {
					closed = win.closed
					only.WriteString(win.cmd.Path)
					if hide {
						settled = time.After(3 * time.Second)
					}
					if o.shown != nil {
						o.shown(true)
					}
				}
			} else if o.open {
				openBrowser(url)
			}
			go removeOld(o.home, dir)
		case <-settled: // without a window, the console is the way to stop the app
			hideConsole()
		case err := <-closed:
			closed, settled = nil, nil
			if err == nil { // closing the window ends the app
				ctx, cancel = context.WithCancel(ctx)
				cancel()
				continue
			}
			browse(err)
		case err := <-run.ended:
			win.close()
			if err == nil {
				return errors.New("the app stopped by itself")
			}
			return fmt.Errorf("the app stopped: %w", err)
		case <-ctx.Done():
			win.close()
			run.stop()
			select {
			case <-run.ended:
			case <-time.After(stopTime):
				run.kill()
				<-run.ended
			}
			return nil
		}
	}
}

// running is what answers the browser: Node with the app's server, or our own
type running struct {
	ended      chan error
	stop, kill func()
}

func launchServer(b *bundle.Bundle, dir string, env map[string]string, stdout, stderr io.Writer, hide bool) (*running, error) {
	app := filepath.Join(dir, bundle.AppDir)
	if b.Static != nil {
		return serveStatic(filepath.Join(app, filepath.FromSlash(b.Dir)), b.Static.Fallback, net.JoinHostPort(env["HOSTNAME"], env["PORT"]))
	}
	node, err := findNode(b, dir)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(node, "--require", filepath.Join(dir, filepath.FromSlash(bundle.Bootstrap)), filepath.Join(app, filepath.FromSlash(b.Server)))
	cmd.Dir = filepath.Join(app, filepath.FromSlash(b.Dir))
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.Env = os.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	// The app stops when this closes, which also happens if we are killed.
	// It works the same on every system, unlike signals.
	stop, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if hide {
		noConsole(cmd)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("the app could not be started: %w", err)
	}
	r := &running{ended: make(chan error, 1), stop: func() { stop.Close() }, kill: func() { cmd.Process.Kill() }}
	go func() { r.ended <- cmd.Wait() }()
	return r, nil
}

// waitFor tells whether something answers at addr before ctx ends
func waitFor(ctx context.Context, addr string) bool {
	host, port, _ := net.SplitHostPort(addr)
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
		host = "localhost"
	}
	for ctx.Err() == nil {
		if c, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), time.Second); err == nil {
			c.Close()
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

func pageURL(host, port string) string {
	if ip := net.ParseIP(host); ip != nil && (ip.IsUnspecified() || ip.IsLoopback()) {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func openBrowser(url string) {
	switch runtime.GOOS {
	case "darwin":
		exec.Command("open", url).Run()
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Run()
	default:
		exec.Command("xdg-open", url).Run()
	}
}

// findNode returns the Node in the app, or the one on this computer
func findNode(b *bundle.Bundle, dir string) (string, error) {
	if b.Node != "" {
		name := "node"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		return filepath.Join(dir, bundle.NodeDir, name), nil
	}
	path, err := exec.LookPath("node")
	if err != nil && runtime.GOOS == "darwin" { // the Finder gives apps a short PATH
		for _, dir := range []string{"/usr/local/bin", "/opt/homebrew/bin"} {
			if path, err = exec.LookPath(dir + "/node"); err == nil {
				break
			}
		}
	}
	if err != nil {
		return "", fmt.Errorf("%s needs Node.js %s or newer. Get it from https://nodejs.org", b.Name, b.NodeMin)
	}
	out, err := exec.Command(path, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("%s did not run: %w", path, err)
	}
	if have := strings.TrimSpace(string(out)); semver.Older(have, b.NodeMin) {
		return "", fmt.Errorf("%s needs Node.js %s or newer, and this computer has %s. Get it from https://nodejs.org", b.Name, b.NodeMin, have)
	}
	return path, nil
}
