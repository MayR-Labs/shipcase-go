// Command window shows a packed app in a window of its own, with the web view
// that the system has. The launcher runs it once the app answers.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/MayR-Labs/shipcase-go/internal/window"
)

// Every system wants its windows on the first thread
func init() { runtime.LockOSThread() }

func main() {
	if os.Getenv(window.URL) == "" { // not opened by the launcher
		openApp()
		return
	}
	go func() { // the launcher holds the other end, so it is gone when this ends
		io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	}()
	err := window.Show(window.Options{URL: os.Getenv(window.URL), Name: os.Getenv(window.Name), Data: os.Getenv(window.Data)})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		if errors.Is(err, window.ErrNone) {
			os.Exit(window.NoneCode)
		}
		os.Exit(1)
	}
}

// openApp is for a person who kept this window's icon in the Dock of a Mac.
// The app that it belongs to is another one.
func openApp() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if id, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "..", "Resources", window.OpensFile)); err == nil {
		exec.Command("open", "-b", string(id)).Run()
	}
}
