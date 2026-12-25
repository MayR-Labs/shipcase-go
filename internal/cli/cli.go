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
	var f config.Config
	var skipBuild, all, yes bool
	c := &cobra.Command{
		Use:   "shipcase [folder]",
		Short: "Pack a Next.js app into a single program",
		Long: `shipcase builds a Next.js app and packs it into one program for each system, to
install on a client's server or PC.

Run it in the project's folder. In a terminal it asks for what you leave out.
Options can also be kept in the project, in
` + config.File + `, which shipcase init makes. Flags win over the file.`,
		Example: `  shipcase
  shipcase init
  shipcase --all-targets --include-node
  shipcase --target windows,mac-arm64 --include-node
  shipcase ../shop --target linux --bytecode
  shipcase --target windows --include-node --window electron`,
		Args: cobra.MaximumNArgs(1), SilenceUsage: true, SilenceErrors: true, Version: version(),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := folder(args)
			if err != nil {
				return err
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
				{"mac-app", "mac", func() { o.Mac.App = f.Mac.App }},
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
			p := &packer{dir: dir, Config: o, skipBuild: skipBuild, out: cmd.OutOrStdout(), log: cmd.ErrOrStderr()}
			if !yes && canAsk() {
				p.ask = askTerminal
			}
			return p.run(cmd.Context())
		},
	}
	fs := c.Flags()
	fs.SortFlags = false
	fs.StringVar(&f.Framework, "framework", "nextjs", "what the app is made with. Only nextjs for now")
	fs.StringSliceVarP(&f.Targets, "target", "t", nil, "systems to pack for: "+strings.Join(target.Names(), ", ")+". linux and windows mean x64, and mac means both kinds (default this computer)")
	fs.BoolVar(&all, "all-targets", false, "pack for all of them")
	fs.BoolVar(&f.IncludeNode, "include-node", false, "put Node inside, so that the client doesn't need it")
	fs.StringVar(&f.NodeVersion, "node-version", "", "version of Node to include, such as 24 or 24.1.0 (default the one on this computer)")
	fs.BoolVar(&f.Bytecode, "bytecode", false, "compile the server code, so that its source is not shipped. Includes Node. Each system has to be packed on its own kind")
	fs.StringVar(&f.Window, "window", config.NoWindow, "show the app in a window of its own: webview uses the web view of the system, electron brings its own Chromium, and none leaves it to the browser")
	fs.StringVar(&f.Electron.Version, "electron-version", "", "version of Electron for --window electron, such as 45.8.2 (default the newest)")
	fs.BoolVar(&f.Mac.App, "mac-app", true, "if the app has a window, make a .app in a zip for Macs. --mac-app=false makes a plain program")
	fs.StringVar(&f.Name, "name", "", "name of the program (default from package.json)")
	fs.StringVar(&f.Version, "app-version", "", "version of the app (default from package.json)")
	fs.StringVarP(&f.Out, "out", "o", "", "folder for the packed programs (default a new one in shipcase/builds, named after the time)")
	fs.StringVar(&f.EnvFile, "env-file", "", "pack the settings in this .env file as the app's defaults. They are plain text, so no secrets")
	fs.StringVar(&f.BuildCommand, "build-command", "", "how to build the app (default the build script, with the project's package manager)")
	fs.BoolVar(&skipBuild, "skip-build", false, "pack the last build that shipcase made")
	fs.BoolVarP(&yes, "yes", "y", false, "ask nothing, and use the usual choices for what is left out")
	c.MarkFlagsMutuallyExclusive("target", "all-targets")
	c.AddCommand(initCommand())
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

func version() string {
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
