package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/project"
	"github.com/MayR-Labs/shipcase-go/internal/target"
)

// made is a program that a build made
type made struct {
	target.Target
	file  string
	added []string // packages with compiled code that were fetched for this system
}

// facts writes a text file next to the programs that tells what is in them, so
// that nobody has to guess later
func (p *packer) facts(app *project.Project, built *project.Output, programs []made, failed []error, at time.Time) (string, error) {
	var b strings.Builder
	section := func(title string) { fmt.Fprintf(&b, "\n%s\n%s\n", title, strings.Repeat("-", len(title))) }
	fact := func(name, value string) {
		if value != "" {
			fmt.Fprintf(&b, "%-15s %s\n", name, value)
		}
	}
	yes := map[bool]string{true: "yes", false: "no"}

	title := p.Title
	if title == "" {
		title = p.Name
	}
	title += " " + p.Version
	fmt.Fprintf(&b, "%s\n%s\n", title, strings.Repeat("=", utf8.RuneCountInString(title)))
	fact("Built", at.Format("2 January 2006, 15:04 MST"))
	fact("Built on", (target.Target{OS: runtime.GOOS, Arch: runtime.GOARCH}).String())
	fact("Built with", "Shipcase "+version())
	fact("Made with", app.Uses)

	section("What is inside")
	fact("Node.js", p.nodeFact(built))
	fact("Server", map[bool]string{true: "yes, the app's own", false: "no, only files for the browser"}[built.Static == nil])
	fact("Bytecode", yes[p.Bytecode])
	fact("Window", p.windowFact())
	fact("Icon", map[bool]string{true: p.Icon, false: "a plain one"}[p.Icon != ""])

	section("When it runs")
	fact("Address", fmt.Sprintf("http://%s:%d", p.Host, p.Port))
	fact("Settings", strings.Join(slices.Sorted(maps.Keys(p.Env)), ", ")) // names only, because values can be private
	fact("Kept in updates", strings.Join(p.Persist, ", "))

	section("Programs")
	for i, m := range programs {
		if i > 0 {
			b.WriteByte('\n')
		}
		size, sum, err := digest(m.file)
		if err != nil {
			return "", err
		}
		fmt.Fprintln(&b, filepath.Base(m.file))
		fact("  System", m.Label())
		fact("  People get", p.gets(m.Target))
		if m.OS == "darwin" {
			fact("  Signed", p.signedFact())
		}
		fact("  Added", strings.Join(m.added, ", "))
		fact("  Size", fmt.Sprintf("%.1f MB", float64(size)/1_000_000))
		fact("  SHA-256", sum)
	}

	if len(failed) > 0 {
		section("Not packed")
		for _, err := range failed {
			fmt.Fprintln(&b, err)
		}
	}
	if len(built.Leaks) > 0 {
		section("Look at this before you ship")
		fmt.Fprintln(&b, "Secrets from the project's .env files are in the app, where a client can find them:")
		for _, l := range built.Leaks {
			fmt.Fprintln(&b, "  "+l)
		}
	}

	file := filepath.Join(p.Out, strings.ReplaceAll(p.Name+"-"+p.Version, ".", "_")+"-build.txt")
	return file, os.WriteFile(file, []byte(b.String()), 0o644)
}

// nodeFact tells where Node comes from when the app runs
func (p *packer) nodeFact(built *project.Output) string {
	switch {
	case built.Static != nil:
		return "not needed"
	case p.node != "":
		return "inside, " + p.node
	case p.nodeMin != "":
		return "not inside. People need Node.js " + strings.TrimPrefix(p.nodeMin, "v") + " or newer"
	}
	return "not inside. People need Node.js"
}

func (p *packer) windowFact() string {
	if p.Window == config.Electron && p.electron != "" {
		return windowLabels[p.Window] + " " + p.electron
	}
	return windowLabels[p.Window]
}

// gets is what the program for a system is to the people who get it
func (p *packer) gets(t target.Target) string {
	if p.Window == config.NoWindow {
		return "Standalone executable"
	}
	switch t.OS {
	case "darwin":
		return macLabels[p.Mac.Output]
	case "windows":
		return windowsLabels[p.Windows.Output]
	}
	return linuxLabels[p.Linux.Output]
}

func (p *packer) signedFact() string {
	switch {
	case p.Mac.SignIdentity == "" || p.Mac.SignIdentity == "-":
		return "no, so a Mac warns about it after a download"
	case p.Mac.NotaryProfile == "":
		return "yes, but not checked by Apple"
	}
	return "yes, and checked by Apple"
}

// digest is the size and the SHA-256 of a file
func digest(file string) (int64, string, error) {
	f, err := os.Open(file)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return n, hex.EncodeToString(h.Sum(nil)), err
}
