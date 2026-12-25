//go:build !windows

package launch

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/sys/unix"
)

func lock(f *os.File, alone, wait bool) error {
	how := unix.LOCK_SH
	if alone {
		how = unix.LOCK_EX
	}
	if !wait {
		how |= unix.LOCK_NB
	}
	for {
		if err := unix.Flock(int(f.Fd()), how); err != unix.EINTR {
			return err
		}
	}
}

func unlock(f *os.File) error { return unix.Flock(int(f.Fd()), unix.LOCK_UN) }

func linkDir(to, at string) error {
	rel, err := filepath.Rel(filepath.Dir(at), to)
	if err != nil {
		return err
	}
	return os.Symlink(rel, at)
}

func waitIfDoubleClicked() {}

// Only Windows opens a console for a program
func doubleClicked() bool { return false }
func noConsole(*exec.Cmd) {}
func hideConsole()        {}

// apart keeps Ctrl+C in the terminal from the window, which we close ourselves
func apart(cmd *exec.Cmd) { cmd.SysProcAttr = &unix.SysProcAttr{Setpgid: true} }

func quit(p *os.Process) { p.Signal(unix.SIGTERM) }

// windowArgs lets Electron start where its sandbox can't: as root, and on
// systems that don't let programs make one, as Ubuntu does since 24.04. It
// only shows the app, but that may show pages of others, so the sandbox stays
// wherever it works.
func windowArgs(program string) []string {
	if runtime.GOOS != "linux" || filepath.Base(program) != "electron" {
		return nil
	}
	is := func(file, value string) bool {
		b, err := os.ReadFile("/proc/sys/" + file)
		return err == nil && strings.TrimSpace(string(b)) == value
	}
	if isRoot() || is("kernel/apparmor_restrict_unprivileged_userns", "1") || is("kernel/unprivileged_userns_clone", "0") || is("user/max_user_namespaces", "0") {
		return []string{"--no-sandbox"}
	}
	return nil
}
