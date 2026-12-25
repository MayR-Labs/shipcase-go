package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/target"
)

func TestFileName(t *testing.T) {
	mac, windows := target.Target{OS: "darwin", Arch: "amd64"}, target.Target{OS: "windows", Arch: "amd64"}
	for got, want := range map[string]string{
		fileName("shop", "0.1.0", mac):               "shop-0_1_0-darwin-x64",
		fileName("shop", "0.1.0", windows):           "shop-0_1_0-windows-x64.exe",
		fileName("mayr.shop", "1.0.0-beta.2+5", mac): "mayr_shop-1_0_0-beta_2+5-darwin-x64",
	} {
		if got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

func TestWriteConfig(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("package.json", `{"name":"@mayr/shop","version":"1.2.3","dependencies":{"next":"16"}}`)
	write("node_modules/next/package.json", `{"version":"16.0.0"}`)
	var log bytes.Buffer
	make := func(replace bool) error {
		p := &packer{dir: dir, Config: config.New(), init: true, log: &log, ask: func(q *questions) error {
			q.targets, q.node, q.window = target.All[:2], true, config.WebView
			return nil
		}}
		return p.writeConfig(replace)
	}
	if err := make(false); err != nil {
		t.Fatal(err)
	}
	c, err := config.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "shop" || c.Version != "" || !slices.Equal(c.Targets, []string{"linux-x64", "linux-arm64"}) || !c.IncludeNode || c.Bytecode || c.Port != 3000 || c.Window != config.WebView {
		t.Errorf("got %+v", c)
	}
	for _, option := range []string{"targets", "includeNode", "bytecode", "window"} { // or shipcase would ask again
		if !c.Set[option] {
			t.Errorf("%s was not kept", option)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(c.Schema))); err != nil || !bytes.Equal(b, config.Schema) {
		t.Errorf("$schema points at %q: %v", c.Schema, err)
	}
	if strings.Contains(log.String(), "without questions") {
		t.Error("it showed a command for packing")
	}
	write(config.File, `{"name":"mine"}`)
	if err := make(false); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Errorf("got %v", err)
	}
	if c, _ := config.Read(dir); c.Name != "mine" {
		t.Error("it replaced the file")
	}
	if err := make(true); err != nil {
		t.Error(err)
	}
	if c, _ := config.Read(dir); c.Name != "shop" {
		t.Error("--force did not replace the file")
	}
}

func TestSettings(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, ".env.client")
	os.WriteFile(file, []byte("PORT=8080\nTITLE=from the file\nCOLOR=red\nAPI_KEY=abc\nDATABASE_URL=file:${SHIPCASE_DATA}/x\n"), 0o600)
	var log bytes.Buffer
	p := &packer{dir: dir, Config: config.New(), log: &log}
	p.EnvFile, p.Env = ".env.client", map[string]string{"TITLE": "from env"}
	env, err := p.settings()
	if err != nil {
		t.Fatal(err)
	}
	if env["TITLE"] != "from env" || env["COLOR"] != "red" || p.Port != 8080 || p.Host != "127.0.0.1" {
		t.Errorf("got %v, port %d, host %s", env, p.Port, p.Host)
	}
	_, warned, _ := strings.Cut(log.String(), "WARNING")
	if !strings.Contains(warned, "API_KEY") || strings.Contains(warned, "DATABASE_URL") || strings.Contains(log.String(), "abc") {
		t.Errorf("said %s", log.String())
	}

	p = &packer{dir: dir, Config: config.New(), log: io.Discard}
	p.EnvFile = "missing"
	if _, err := p.settings(); err == nil {
		t.Error("a missing file was fine")
	}
	p.EnvFile, p.Env = "", map[string]string{"PORT": "http"}
	if _, err := p.settings(); err == nil {
		t.Error("a wrong port was fine")
	}
}
