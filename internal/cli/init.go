package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/configure"
	"github.com/MayR-Labs/shipcase-go/internal/project"
	"github.com/MayR-Labs/shipcase-go/internal/target"
	"github.com/spf13/cobra"
)

func initCommand() *cobra.Command {
	var yes, force bool
	var framework string
	c := &cobra.Command{
		Use: "init [folder]", Short: "Set up shipcase in a project, and configure it", Args: cobra.MaximumNArgs(1),
		Long: `Makes ` + config.File + `, where the project keeps its options, and a folder named
shipcase with what belongs to it. Then it opens shipcase configure.`,
		Example: "  shipcase init\n  shipcase init ../shop\n  shipcase init --yes",
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := folder(args)
			if err != nil {
				return err
			}
			log := cmd.ErrOrStderr()
			made, err := setUp(dir, framework, force, log)
			if err != nil {
				return err
			}
			if !made {
				fmt.Fprintf(log, "Shipcase is already set up in this project. To change its options, run:\n  %s\n", command("configure", args))
				return nil
			}
			if yes || !canAsk() {
				fmt.Fprintf(log, "To choose what to build, run:\n  %s\nThen build it:\n  %s\n", command("configure", args), command("build", args))
				return nil
			}
			fmt.Fprintln(log)
			return runConfigure(cmd.Context(), dir, configure.DefaultPort, true, command("build", args), log)
		},
	}
	c.Flags().StringVar(&framework, "framework", "", "what the app is made with: "+strings.Join(project.Names(), ", ")+" (default what is in package.json)")
	c.Flags().BoolVarP(&yes, "yes", "y", false, "only make the files, with the usual choices")
	c.Flags().BoolVar(&force, "force", false, "start over, if the project is set up already")
	return c
}

func configureCommand() *cobra.Command {
	var port int
	var noBrowser bool
	c := &cobra.Command{
		Use: "configure [folder]", Short: "Choose the options of " + config.File + " on a page in your browser", Args: cobra.MaximumNArgs(1),
		Long: `Opens a page in your browser with every option of the project: its name and
icon, the systems to build for, the window, settings, files and more. It saves
them in ` + config.File + `.

The page is on this computer only, and stops when you are done.`,
		Example: "  shipcase configure\n  shipcase configure ../shop\n  shipcase configure --no-browser",
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := folder(args)
			if err != nil {
				return err
			}
			if !exists(filepath.Join(dir, config.File)) {
				return notSetUp(args)
			}
			return runConfigure(cmd.Context(), dir, port, !noBrowser && os.Getenv("CI") == "", command("build", args), cmd.ErrOrStderr())
		},
	}
	c.Flags().IntVar(&port, "port", configure.DefaultPort, "port of the page. The next free one is used if it is taken")
	c.Flags().BoolVar(&noBrowser, "no-browser", false, "only show the address")
	return c
}

func notSetUp(args []string) error {
	return fmt.Errorf("there is no %s here yet. Set the project up first:\n  %s", config.File, command("init", args))
}

// command is what to type for a command on the same folder
func command(name string, args []string) string {
	out := "shipcase " + name
	for _, a := range args {
		if strings.ContainsAny(a, " \t\"'$&|;()<>*?`\\") {
			a = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
		out += " " + a
	}
	return out
}

// setUp makes the project's files, and tells whether it did. The version is not
// in them, because it would win over the one in package.json for ever after.
func setUp(dir, framework string, replace bool, log io.Writer) (bool, error) {
	file := filepath.Join(dir, config.File)
	if _, err := os.Lstat(file); err == nil && !replace {
		return false, nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	app, err := project.Detect(dir, framework)
	if err != nil {
		return false, err
	}
	fmt.Fprintf(log, "Found %s, made with %s.\n", app.Name, app.Uses)
	c := config.New()
	c.Name, c.IncludeNode = app.Name, app.Framework.Server
	if framework != "" {
		c.Framework = app.Framework.ID
	}
	if slices.Contains(target.All, target.Host()) {
		c.Targets = []string{target.Host().String()}
	}
	if err := config.Save(dir, c, replace); err != nil {
		return false, err
	}
	if err := ignoreBuilds(filepath.Join(dir, buildsDir)); err != nil {
		return false, err
	}
	fmt.Fprintf(log, "Made %s, and %s for the help that editors give.\n", config.File, config.SchemaFile)
	return true, nil
}

// buildsDir is where packed programs go, if the project has no other place
var buildsDir = filepath.Join("shipcase", "builds")

// ignoreBuilds makes that folder, and tells git to leave it out
func ignoreBuilds(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*\n"), 0o644)
}

// runConfigure shows the page until the person is done with it
func runConfigure(ctx context.Context, dir string, port int, browser bool, build string, log io.Writer) error {
	s, err := configure.New(dir, version(), build)
	if err != nil {
		return err
	}
	if err := s.Listen(port); err != nil {
		return err
	}
	link := s.Link()
	fmt.Fprintf(log, "Configure %s in your browser:\n  %s\nWhen you are done, choose Finish there or press Ctrl+C here.\n", cmp.Or(filepath.Base(dir), "the app"), link)
	if browser {
		go openBrowser(s.Link()) // a link of its own, because each works once
	}
	if err := s.Serve(ctx); err != nil {
		return err
	}
	if s.Saved() {
		fmt.Fprintf(log, "\nSaved in %s. To build the app, run:\n  %s\n", config.File, build)
	} else {
		fmt.Fprintf(log, "\nNothing was changed. To build the app, run:\n  %s\n", build)
	}
	return nil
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
