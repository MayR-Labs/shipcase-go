package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/project"
	"github.com/MayR-Labs/shipcase-go/internal/target"
)

func TestFacts(t *testing.T) {
	mac, windows := target.Target{OS: "darwin", Arch: "arm64"}, target.Target{OS: "windows", Arch: "amd64"}
	installers := config.Config{Name: "shop", Title: "My Shop", Version: "1.2.0", Host: "127.0.0.1", Port: 3300}
	installers.Mac.Output, installers.Windows.Output = config.Installer, config.Installer
	with := func(change func(*config.Config)) *config.Config {
		c := installers
		change(&c)
		return &c
	}
	for name, c := range map[string]struct {
		p      packer
		built  project.Output
		failed []error
		want   []string
		not    []string
	}{
		"node inside, web view": {
			p: packer{Config: with(func(c *config.Config) {
				c.IncludeNode, c.Window = true, config.WebView
				c.Env = map[string]string{"SHOP_NAME": "a value", "API": "other"}
				c.Persist = []string{"uploads"}
			}), node: "v24.1.0"},
			want: []string{"My Shop 1.2.0\n=============\n", "inside, v24.1.0", "the system's web view", "http://127.0.0.1:3300", "API, SHOP_NAME", "uploads", "shop-mac", "Mac with Apple silicon", macLabels[config.Installer], windowsLabels[config.Installer], "sharp 1.0.0", "a Mac warns",
				"0.0 MB", "2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae"},
			not: []string{"a value", "Not packed", "Look at this"},
		},
		"no node, Electron, signed": {
			p: packer{Config: with(func(c *config.Config) {
				c.Window = config.Electron
				c.Mac.SignIdentity, c.Mac.NotaryProfile = "Developer ID Application: Someone", "shop"
			}), nodeMin: "20.9.0", electron: "45.8.2"},
			built:  project.Output{Leaks: []string{"API_KEY in server.js"}},
			failed: []error{errors.New("linux-x64: no better-sqlite3")},
			want:   []string{"not inside. People need Node.js 20.9.0 or newer", "with Electron 45.8.2", "checked by Apple", "Not packed", "no better-sqlite3", "API_KEY in server.js"},
		},
		"only files for the browser": {
			p:     packer{Config: with(func(c *config.Config) { c.Window = config.NoWindow })},
			built: project.Output{Static: &bundle.Static{}},
			want:  []string{"not needed", "only files for the browser", "none, people use their browser", "Standalone executable"},
			not:   []string{"Applications", "Start menu", "Settings", "Kept in updates"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			c.p.Out = t.TempDir()
			var programs []made
			for _, m := range []made{{mac, "shop-mac", []string{"sharp 1.0.0"}}, {windows, "shop.exe", nil}} {
				m.file = filepath.Join(c.p.Out, m.file)
				if err := os.WriteFile(m.file, []byte("foo"), 0o755); err != nil {
					t.Fatal(err)
				}
				programs = append(programs, m)
			}
			file, err := c.p.facts(&project.Project{Uses: "Next.js 16.1.0"}, &c.built, programs, c.failed, time.Date(2026, 12, 28, 9, 5, 0, 0, time.UTC))
			if err != nil {
				t.Fatal(err)
			}
			if filepath.Base(file) != "shop-1_2_0-build.txt" {
				t.Errorf("it is named %s", filepath.Base(file))
			}
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			got := string(b)
			for _, want := range append(c.want, "28 December 2026, 09:05 UTC", "Next.js 16.1.0") {
				if !strings.Contains(got, want) {
					t.Errorf("no %q in\n%s", want, got)
				}
			}
			for _, not := range append(c.not, "Someone") {
				if strings.Contains(got, not) {
					t.Errorf("%q is in\n%s", not, got)
				}
			}
		})
	}
}
