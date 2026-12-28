// Package cli holds the commands. The packed files are listed on stdout and
// everything else goes to stderr.
package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/project"
	"github.com/MayR-Labs/shipcase-go/internal/target"
	"github.com/spf13/cobra"
)

// Run runs the command line and returns the exit code
func Run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := root().ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "shipcase:", err)
		return 1
	}
	return 0
}

func root() *cobra.Command {
	c := &cobra.Command{
		Use:   "shipcase",
		Short: "Pack a web app into a single program, or an app of its own",
		Long: `Shipcase builds your web app and packs it into one program for each system, or
into an app with a window of its own.

Run shipcase init in the project's folder once. It makes ` + config.File + ` and opens
a page in your browser to choose what you want. Then run shipcase build.

GitHub can build it too: run shipcase ci:setup once, and then shipcase ci:build.`,
		Example:      "  shipcase init\n  shipcase configure\n  shipcase build",
		SilenceUsage: true, SilenceErrors: true, Version: version(),
	}
	c.AddCommand(initCommand(), configureCommand(), buildCommand(), ciSetupCommand(), ciBuildCommand(), ciPlanCommand())
	c.AddCommand(&cobra.Command{
		Use: "schema", Short: "Show the JSON Schema of " + config.File, Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := cmd.OutOrStdout().Write(config.Schema)
			return err
		},
	})
	c.AddCommand(&cobra.Command{
		Use: "version", Short: "Show the version", Args: cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) { fmt.Fprintln(cmd.OutOrStdout(), version()) },
	})
	return c
}

func buildCommand() *cobra.Command {
	var f config.Config
	var skipBuild, noSecrets, all bool
	c := &cobra.Command{
		Use:   "build [folder]",
		Short: "Build the app and pack it",
		Long: `Builds the web app in a folder and packs it into one program for each system.

It does what ` + config.File + ` says, and asks nothing. Flags win over the file, for
this time only. To change the file, run shipcase configure.`,
		Example: `  shipcase build
  shipcase build ../shop
  shipcase build --target windows,mac-arm64
  shipcase build --all-targets --out ../release`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := folder(args)
			if err != nil {
				return err
			}
			if !exists(filepath.Join(dir, config.File)) {
				return notSetUp(args)
			}
			o, err := config.Read(dir)
			if err != nil {
				return err
			}
			for _, x := range []struct {
				flag, option string
				set          func()
			}{
				{"framework", "framework", func() { o.Framework = f.Framework }},
				{"target", "targets", func() { o.Targets = f.Targets }},
				{"all-targets", "targets", func() { o.Targets = map[bool][]string{true: {"all"}}[all] }},
				{"include-node", "includeNode", func() { o.IncludeNode = f.IncludeNode }},
				{"node-version", "nodeVersion", func() { o.NodeVersion = f.NodeVersion }},
				{"bytecode", "bytecode", func() { o.Bytecode = f.Bytecode }},
				{"build-command", "buildCommand", func() { o.BuildCommand = f.BuildCommand }},
				{"name", "name", func() { o.Name = f.Name }},
				{"app-version", "version", func() { o.Version = f.Version }},
				{"window", "window", func() { o.Window = f.Window }},
				{"electron-version", "electron", func() { o.Electron.Version = f.Electron.Version }},
				{"mac-output", "mac.output", func() { o.Mac.Output = f.Mac.Output }},
				{"windows-output", "windows.output", func() { o.Windows.Output = f.Windows.Output }},
				{"linux-output", "linux.output", func() { o.Linux.Output = f.Linux.Output }},
				{"title", "title", func() { o.Title = f.Title }},
				{"icon", "icon", func() { o.Icon = f.Icon }},
				{"env-file", "envFile", func() { o.EnvFile = f.EnvFile }},
				{"out", "out", func() { o.Out = f.Out }},
			} {
				if cmd.Flags().Changed(x.flag) {
					x.set()
					o.Set[x.option] = true
				}
			}
			if err := o.Check(); err != nil {
				return err
			}
			p := &packer{dir: dir, Config: o, skipBuild: skipBuild, noSecrets: noSecrets, out: cmd.OutOrStdout(), log: cmd.ErrOrStderr()}
			return p.run(cmd.Context())
		},
	}
	fs := c.Flags()
	fs.SortFlags = false
	fs.StringVar(&f.Framework, "framework", "", "what the app is made with: "+strings.Join(project.Names(), ", ")+" (default what is in package.json)")
	fs.StringSliceVarP(&f.Targets, "target", "t", nil, "systems to pack for: "+strings.Join(target.Names(), ", ")+". linux and windows mean x64, and mac means both kinds (default this computer)")
	fs.BoolVar(&all, "all-targets", false, "pack for all of them")
	fs.BoolVar(&f.IncludeNode, "include-node", false, "put Node inside, so that the client doesn't need it")
	fs.StringVar(&f.NodeVersion, "node-version", "", "version of Node to include, such as 24 or 24.1.0 (default the one on this computer)")
	fs.BoolVar(&f.Bytecode, "bytecode", false, "compile the server code, so that its source is not shipped. Includes Node. Each system has to be packed on its own kind")
	fs.StringVar(&f.Window, "window", config.NoWindow, "show the app in a window of its own: webview uses the web view of the system, electron brings its own Chromium, and none leaves it to the browser")
	fs.StringVar(&f.Electron.Version, "electron-version", "", "version of Electron for --window electron, such as 45.8.2 (default the newest)")
	fs.StringVar(&f.Mac.Output, "mac-output", config.Installer, "what Macs get, if the app has a window: installer is a program that makes the .app on their Mac and opens it, app is a ready .app in a zip, and executable a plain program")
	fs.StringVar(&f.Windows.Output, "windows-output", config.Installer, "the same for Windows: installer adds the app to the Start menu, and executable only runs it")
	fs.StringVar(&f.Linux.Output, "linux-output", config.Installer, "the same for Linux, with the applications menu")
	fs.StringVar(&f.Title, "title", "", "the name that people see, such as \"Acme Shop\"")
	fs.StringVar(&f.Icon, "icon", "", "a square PNG file in the project")
	fs.StringVar(&f.Name, "name", "", "name of the program (default from package.json)")
	fs.StringVar(&f.Version, "app-version", "", "version of the app (default from package.json)")
	fs.StringVarP(&f.Out, "out", "o", "", "folder for the packed programs (default a new one in shipcase/builds, named after the time)")
	fs.StringVar(&f.EnvFile, "env-file", "", "pack the settings in this .env file as the app's defaults. They are plain text, so no secrets")
	fs.StringVar(&f.BuildCommand, "build-command", "", "how to build the app (default the build script, with the project's package manager)")
	fs.BoolVar(&skipBuild, "skip-build", false, "pack the last build that shipcase made")
	fs.BoolVar(&noSecrets, "no-secrets", false, "stop if secrets from the project's .env files are in the app, instead of only warning")
	fs.BoolP("yes", "y", false, "")
	fs.MarkDeprecated("yes", "shipcase build no longer asks anything")
	c.MarkFlagsMutuallyExclusive("target", "all-targets")
	return c
}

func exists(file string) bool { _, err := os.Stat(file); return err == nil }

// folder is the project's folder, which is this one if none is given
func folder(args []string) (string, error) {
	dir := "."
	if len(args) > 0 {
		dir = args[0]
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(dir)
}

// release is set when a release is built
var release string

func version() string {
	if release != "" {
		return release
	}
	i, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	return describe(i)
}

// betweenTags matches the version Go makes up for a commit without a tag
var betweenTags = regexp.MustCompile(`\d{14}-[0-9a-f]{12}`)

// describe puts the release first, if this is one, and then the commit
func describe(i *debug.BuildInfo) string {
	rev, when, dirty := "", "", ""
	for _, s := range i.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value[:min(7, len(s.Value))]
		case "vcs.time":
			when, _, _ = strings.Cut(s.Value, "T")
		case "vcs.modified":
			if s.Value == "true" {
				dirty = ", with changes"
			}
		}
	}
	v := i.Main.Version
	switch {
	case rev == "" && strings.HasPrefix(v, "v"):
		return v // from go install, which leaves the commit out
	case rev == "":
		return "dev"
	case dirty == "" && strings.HasPrefix(v, "v") && !betweenTags.MatchString(v):
		return v + " (" + rev + ", " + when + ")"
	}
	return rev + " (" + when + dirty + ")"
}
