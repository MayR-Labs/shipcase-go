// Package launch is the program in front of every packed app. It runs on the
// client's machine: it unpacks the app once, then starts Node on it.
package launch

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"github.com/MayR-Labs/shipcase-go/internal/envfile"
)

// options are what the person running the app can change
type options struct {
	home, host, envFile, user string
	port                      int
	open, service, window     bool
	remove, log               bool

	shown func(window bool) // called when the app is there to use, in a window or the browser
}

// Main runs a packed app and returns the exit code
func Main() int {
	err := run(os.Args[1:])
	if err == nil {
		return 0
	}
	fmt.Fprintln(os.Stderr, err)
	waitIfDoubleClicked()
	return 1
}

func run(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	b, err := bundle.Open(exe)
	if err != nil {
		return err
	}
	defer b.Close()

	command := "run"
	if installs(b, exe, args) {
		command = "app"
	} else if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		command, args = args[0], args[1:]
	}
	var o options
	fs := flag.NewFlagSet(b.Name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.home, "home", "", "")
	fs.StringVar(&o.host, "host", "", "")
	fs.IntVar(&o.port, "port", 0, "")
	fs.StringVar(&o.envFile, "env-file", "", "")
	fs.BoolVar(&o.open, "open", b.Open, "")
	fs.BoolVar(&o.window, "window", true, "")
	fs.StringVar(&o.user, "user", "", "")
	fs.BoolVar(&o.service, "service", false, "")
	fs.BoolVar(&o.remove, "remove", false, "")
	fs.BoolVar(&o.log, "log", false, "") // used by the menus of Windows and Linux, where nobody sees what we say
	switch err := fs.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		command = "help"
	case err != nil:
		return fmt.Errorf("%w. Run %s help", err, filepath.Base(exe))
	case fs.NArg() > 0:
		return fmt.Errorf("%q was not expected. Run %s help", fs.Arg(0), filepath.Base(exe))
	}
	if o.home, err = homeDir(o.home, b.Name); err != nil {
		return err
	}

	switch command {
	case "run":
		if o.service {
			o.window = false
			return runService(b, o)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if inMacApp(exe) {
			return runMacApp(ctx, b, o)
		}
		if o.log {
			log, err := openLog(logFile(o.home))
			if err != nil {
				return err
			}
			err = start(ctx, b, o, log, log)
			var open *openError
			if errors.As(err, &open) {
				// Opened a second time. With an error, Windows would keep a console
				// waiting for Enter, out of sight, and the app could not be taken away.
				return nil
			}
			if err != nil {
				fmt.Fprintln(log, err)
			}
			return err
		}
		return start(ctx, b, o, os.Stdout, os.Stderr)
	case "app":
		if o.remove {
			return removeApp(b, o.home)
		}
		return makeAndOpen(b, exe, o.home)
	case "install", "uninstall", "start", "stop", "restart", "status":
		o.open = false
		return control(b, o, exe, command)
	case "info":
		return info(b, o)
	case "version":
		fmt.Println(b.Version)
		return nil
	case "help":
		help(b, filepath.Base(exe), o)
		return nil
	}
	return fmt.Errorf("there is no command %q. Run %s help", command, filepath.Base(exe))
}

func help(b *bundle.Bundle, exe string, o options) {
	window, first := "", "  (none)            run the app here, until you press Ctrl+C\n"
	if b.Install != nil {
		first = "  (none), app       make " + title(b) + " an app on this computer, and open it\n" +
			"  app --remove      take that app away. The data stays\n" +
			"  run               run it here, until you press Ctrl+C\n"
	}
	if b.Window != "" {
		window = "  --window=false    don't show the app's window. Open it in a browser yourself\n"
	}
	fmt.Printf(`%s %s

Usage: %s [command] [options]

Commands
%s  install           run it in the background and start it with this computer.
                    To update, do this with the new version
  uninstall         undo that. The data stays
  start, stop, restart, status
                    control the installed app
  info              show the version and where files are kept
  version           show only the version

Options
  --port 8080       use this port only. Normally %d, or the next free one
  --host 0.0.0.0    let other computers open it. HOST does the same (normally %s)
  --env-file FILE   read more settings from a file
  --home DIR        keep the app's files in another folder. SHIPCASE_HOME does the same
  --user NAME       with install: the account that runs it (Linux and Mac, with sudo)
  --open            open the browser once the app runs. --open=false does not
%s
Settings are read from
  %s
`, title(b), b.Version, exe, first, b.Port, b.Host, window, filepath.Join(o.home, ".env"))
}

func info(b *bundle.Bundle, o options) error {
	node := b.Node + " (included)"
	if b.Static != nil {
		node = "not needed"
	} else if b.Node == "" {
		node = "from this computer, " + b.NodeMin + " or newer"
	}
	fmt.Printf("name      %s\nversion   %s\nbuild     %s\ntarget    %s\nnode      %s\nshipcase    %s\nsettings  %s\ndata      %s\n",
		b.Name, b.Version, b.ID(), b.Target, node, b.Shipcase, filepath.Join(o.home, ".env"), filepath.Join(o.home, "data"))
	if isOpen(o.home) {
		if pid, err := os.ReadFile(filepath.Join(o.home, pidName)); err == nil {
			fmt.Printf("pid       %s\n", pid)
		}
	}
	return nil
}

// homeDir is where the app keeps everything on this computer
func homeDir(flag, name string) (string, error) {
	if flag == "" {
		flag = os.Getenv("SHIPCASE_HOME")
	}
	if flag != "" {
		return filepath.Abs(flag)
	}
	if isRoot() && runtime.GOOS == "darwin" {
		return filepath.Join("/Library/Application Support", name), nil
	}
	if isRoot() {
		return filepath.Join("/var/lib", name), nil
	}
	if runtime.GOOS == "linux" {
		if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
			return filepath.Join(d, name), nil
		}
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, ".local", "share", name), nil
		}
	} else if runtime.GOOS == "windows" {
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, name), nil
		}
	} else if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, name), nil
	}
	return "", errors.New("no folder for the app's files was found. Choose one with --home")
}

// settings puts together the environment of the app. What is set in the
// environment wins, then the files, then what was packed.
func settings(b *bundle.Bundle, o options) (map[string]string, error) {
	data := filepath.Join(o.home, "data")
	env := map[string]string{}
	for k, v := range b.Env {
		env[k] = v
	}
	files := []string{filepath.Join(o.home, ".env")}
	if o.envFile != "" {
		files = append(files, o.envFile)
	}
	for i, file := range files {
		vars, err := envfile.Read(file)
		if err != nil && !(i == 0 && errors.Is(err, os.ErrNotExist)) {
			return nil, err
		}
		for k, v := range vars {
			env[k] = v
		}
	}
	// Settings can point into the data folder, wherever that is
	for k := range env {
		if v, ok := os.LookupEnv(k); ok {
			env[k] = v
		} else {
			env[k] = strings.ReplaceAll(env[k], "${SHIPCASE_DATA}", data)
		}
	}
	env["SHIPCASE_DATA"] = data

	pick := func(vs ...string) string {
		for _, v := range vs {
			if v != "" {
				return v
			}
		}
		return ""
	}
	// Linux shells set HOSTNAME to the computer's name, so it is not asked
	env["HOSTNAME"] = pick(o.host, os.Getenv("HOST"), env["HOST"], b.Host)
	env["HOST"] = env["HOSTNAME"] // Next.js reads the one, and Nuxt the other
	port := pick(os.Getenv("PORT"), env["PORT"], strconv.Itoa(b.Port))
	if o.port != 0 {
		port = strconv.Itoa(o.port)
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return nil, fmt.Errorf("%q is not a port. Use a number from 1 to 65535", port)
	}
	env["PORT"] = port
	return env, nil
}
