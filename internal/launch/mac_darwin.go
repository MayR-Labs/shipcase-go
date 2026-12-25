package launch

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"github.com/MayR-Labs/shipcase-go/internal/window"
)

// A Mac only lets the first thread talk to it as an app
func init() { runtime.LockOSThread() }

// inMacApp tells whether the program was opened as an app, from the Finder or
// the Dock. In a terminal the same program works like any other.
func inMacApp(exe string) bool {
	return strings.HasSuffix(filepath.Dir(exe), ".app/Contents/MacOS") && os.Getppid() == 1
}

// runMacApp runs the app where nobody can see what it prints
func runMacApp(ctx context.Context, b *bundle.Bundle, o options) error {
	log, err := openLog(logFile(o.home))
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	ended := make(chan struct{})
	again := func() { showWindow(filepath.Join(o.home, lockName)) }
	quit := func() {
		stop()
		<-ended
	}
	agent, err := window.NewAgent(cmp.Or(b.Title, b.Name), again, quit)
	if err != nil {
		return err
	}
	// The first time takes a while, and people should see that it is coming
	slow := time.AfterFunc(time.Second, func() { agent.Dock(true) })
	o.shown = func(window bool) {
		slow.Stop()
		agent.Dock(!window) // the window has a place of its own there
	}
	go func() {
		err := start(ctx, b, o, log, log)
		slow.Stop()
		close(ended)
		var open *openError
		switch {
		case err == nil:
			os.Exit(0)
		case errors.As(err, &open) && show(open.program):
			os.Exit(0)
		}
		fmt.Fprintln(log, err)
		go func() { // nobody has to close the message first
			<-ctx.Done()
			os.Exit(1)
		}()
		agent.Alert(err.Error() + "\n\nMore is in " + logFile(o.home))
		os.Exit(1)
	}()
	agent.Run()
	return nil
}

// showWindow brings the window in front, if there is one
func showWindow(lock string) {
	if program, err := os.ReadFile(lock); err == nil {
		show(string(program))
	}
}

func show(program string) bool {
	app, ok := strings.CutSuffix(filepath.Dir(program), "/Contents/MacOS")
	return ok && exec.Command("open", app).Run() == nil
}
