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

func TestSetUp(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("package.json", `{"name":"@mayr/shop","version":"1.2.3","dependencies":{"next":"16"}}`)
	write("node_modules/next/package.json", `{"version":"16.0.0"}`)
	if made, err := setUp(dir, "", false, io.Discard); err != nil || !made {
		t.Fatal(made, err)
	}
	c, err := config.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "shop" || c.Version != "" || c.Framework != "" || !c.IncludeNode || c.Port != 3000 || c.Window != config.NoWindow {
		t.Errorf("got %+v", c)
	}
	if slices.Contains(target.All, target.Host()) && !slices.Equal(c.Targets, []string{target.Host().String()}) {
		t.Errorf("it builds for %v", c.Targets)
	}
	for _, name := range []string{config.SchemaFile, "shipcase/builds/.gitignore"} {
		if !exists(filepath.Join(dir, filepath.FromSlash(name))) {
			t.Errorf("%s was not made", name)
		}
	}

	write(config.File, `{"name":"mine"}`)
	if made, err := setUp(dir, "", false, io.Discard); err != nil || made {
		t.Error(made, err)
	}
	if c, _ := config.Read(dir); c.Name != "mine" {
		t.Error("it replaced the file")
	}
	if made, err := setUp(dir, "next", true, io.Discard); err != nil || !made {
		t.Error(made, err)
	}
	if c, _ := config.Read(dir); c.Name != "shop" || c.Framework == "" {
		t.Errorf("--force made %+v", c)
	}
}

// What the commands say to a project in each state
func TestCommands(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) (string, error) {
		var log bytes.Buffer
		c := root()
		c.SetArgs(append(args, dir))
		c.SetOut(&log)
		c.SetErr(&log)
		err := c.Execute()
		return log.String(), err
	}
	os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"shop","dependencies":{"next":"16"}}`), 0o600)
	os.MkdirAll(filepath.Join(dir, "node_modules/next"), 0o755)
	os.WriteFile(filepath.Join(dir, "node_modules/next/package.json"), []byte(`{"version":"16.0.0"}`), 0o600)
	for _, name := range []string{"build", "configure"} {
		if _, err := run(name); err == nil || !strings.Contains(err.Error(), "shipcase init") {
			t.Errorf("%s without a file: %v", name, err)
		}
	}
	if said, err := run("init", "--yes"); err != nil || !strings.Contains(said, "shipcase configure") || !strings.Contains(said, "shipcase build") {
		t.Errorf("init said %s, %v", said, err)
	}
	before, _ := os.ReadFile(filepath.Join(dir, config.File))
	if said, err := run("init"); err != nil || !strings.Contains(said, "already set up") || !strings.Contains(said, "shipcase configure") {
		t.Errorf("a second init said %s, %v", said, err)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, config.File)); !bytes.Equal(before, after) {
		t.Error("a second init changed the file")
	}
}

func TestCommand(t *testing.T) {
	if got := command("build", []string{"../my shop"}); got != "shipcase build '../my shop'" {
		t.Error(got)
	}
	if got := command("configure", nil); got != "shipcase configure" {
		t.Error(got)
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
