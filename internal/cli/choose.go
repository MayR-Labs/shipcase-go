package cli

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/project"
	"github.com/MayR-Labs/shipcase-go/internal/target"
	"golang.org/x/term"
)

// canAsk tells whether a person is at the other end
func canAsk() bool {
	return os.Getenv("CI") == "" && term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
}

// choose settles the systems, Node and bytecode, from the project's file and
// the flags
func (p *packer) choose(app *project.Project) ([]target.Target, error) {
	if !app.Framework.Server {
		if p.IncludeNode {
			p.say("It runs in the browser only, so Node.js is left out.")
		}
		p.IncludeNode = false
	}
	targets, err := target.Parse(p.Targets)
	if err != nil {
		return nil, err
	}
	if p.Bytecode && !app.Framework.Bytecode {
		return nil, errors.New("only the server code of Next.js can be compiled to bytecode")
	}
	if p.Bytecode && !p.IncludeNode {
		if p.Set["includeNode"] {
			return nil, errors.New("bytecode only works with the exact Node it was made with, so it needs includeNode, or --include-node")
		}
		p.IncludeNode = true
	}
	if len(targets) == 0 && slices.Contains(target.All, target.Host()) {
		targets = []target.Target{target.Host()}
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("choose a system with shipcase configure, or with --target. The choices are %s", strings.Join(target.Names(), ", "))
	}
	return targets, nil
}

// summary shows what is about to be packed
func (p *packer) summary(targets []target.Target) string {
	yes := map[bool]string{true: "yes", false: "no"}
	var names []string
	for _, t := range targets {
		names = append(names, t.Label())
	}
	lines := []string{
		"  Systems       " + strings.Join(names, ", "),
		"  Node inside   " + yes[p.IncludeNode],
		"  Bytecode      " + yes[p.Bytecode],
		"  Window        " + windowLabels[p.Window],
	}
	for _, s := range []struct{ os, title, label string }{
		{"darwin", "On a Mac    ", macLabels[p.Mac.Output]}, {"windows", "On Windows  ", windowsLabels[p.Windows.Output]}, {"linux", "On Linux    ", linuxLabels[p.Linux.Output]},
	} {
		if p.Window != config.NoWindow && slices.ContainsFunc(targets, func(t target.Target) bool { return t.OS == s.os }) {
			lines = append(lines, "  "+s.title+"  "+s.label)
		}
	}
	return strings.Join(lines, "\n")
}

var windowLabels = map[string]string{
	config.NoWindow: "none, people use their browser",
	config.WebView:  "its own, with the system's web view",
	config.Electron: "its own, with Electron",
}

var macLabels = map[string]string{
	config.Installer:  "Native macOS application (.app), made on their Mac by one program",
	config.AppZip:     "Native macOS application (.app), ready made in a zip",
	config.Executable: "Standalone executable",
}

var windowsLabels = map[string]string{
	config.Installer:  "An app in the Start menu, added by one program",
	config.Executable: "Standalone executable (.exe)",
}

var linuxLabels = map[string]string{
	config.Installer:  "An app in the applications menu, added by one program",
	config.Executable: "Standalone executable",
}
