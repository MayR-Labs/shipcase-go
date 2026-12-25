package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/project"
	"github.com/MayR-Labs/shipcase-go/internal/target"
)

func TestChoose(t *testing.T) {
	host := []target.Target{target.Host()}
	set := func(names ...string) map[string]bool {
		m := map[string]bool{}
		for _, n := range names {
			m[n] = true
		}
		return m
	}
	type result struct {
		targets        []target.Target
		node, bytecode bool
	}
	keep := func(*questions) error { return nil } // presses Enter on everything
	for name, c := range map[string]struct {
		config config.Config
		ask    func(*questions) error
		want   result
		fails  string
	}{
		"nobody to ask":        {config.Config{Set: set()}, nil, result{host, false, false}, ""},
		"enter on everything":  {config.Config{Set: set()}, keep, result{host, true, false}, ""},
		"everything is chosen": {config.Config{Targets: []string{"linux"}, Set: set("targets", "includeNode", "bytecode", "window", "mac.output", "windows.output", "linux.output")}, func(*questions) error { return errors.New("asked") }, result{[]target.Target{{OS: "linux", Arch: "amd64"}}, false, false}, ""},
		"all, so no bytecode":  {config.Config{Targets: []string{"all"}, Set: set("targets")}, func(q *questions) error { q.bytecode = true; return nil }, result{target.All, true, false}, ""},
		"no node, no bytecode": {config.Config{Set: set()}, func(q *questions) error { q.node = false; return nil }, result{host, false, false}, ""},
		"bytecode brings node": {config.Config{Targets: []string{"all"}, Bytecode: true, Set: set("bytecode")}, nil, result{target.All, true, true}, ""},
		"bytecode, not node":   {config.Config{Bytecode: true, Set: set("bytecode", "includeNode")}, nil, result{}, "--include-node"},
		"stopped":              {config.Config{Set: set()}, func(*questions) error { return errors.New("stopped") }, result{}, "stopped"},
	} {
		t.Run(name, func(t *testing.T) {
			var log bytes.Buffer
			p := &packer{Config: &c.config, ask: c.ask, log: &log}
			targets, err := p.choose()
			if c.fails != "" {
				if err == nil || !strings.Contains(err.Error(), c.fails) {
					t.Errorf("got %v", err)
				}
				return
			}
			if err != nil || !slices.Equal(targets, c.want.targets) || p.IncludeNode != c.want.node || p.Bytecode != c.want.bytecode {
				t.Errorf("got %v, node %v, bytecode %v, %v", targets, p.IncludeNode, p.Bytecode, err)
			}
		})
	}
}

func TestCommand(t *testing.T) {
	q := &questions{askTargets: true, askNode: true, askBytecode: true, targets: target.All, node: true}
	if got := q.command([]string{"../my shop"}); got != "shipcase '../my shop' --all-targets --include-node --bytecode=false --yes" {
		t.Error(got)
	}
	q = &questions{askWindow: true, window: config.Electron, askMac: true, mac: config.Executable, targets: target.All}
	if got := q.command(nil); got != "shipcase --window electron --mac-output executable --yes" {
		t.Error(got)
	}
	q = &questions{askTargets: true, targets: target.All[:2]}
	if got := q.command([]string{"--include-node"}); got != "shipcase --include-node --target linux-x64,linux-arm64 --yes" {
		t.Error(got)
	}
}

// What the project's file and the person's answers lead to
func TestDecide(t *testing.T) {
	app := &project.Project{Name: "shop", Framework: project.Frameworks[0]}
	for name, c := range map[string]struct {
		file    string
		picks   []int // the answers to Build with it, and Save
		asked   bool
		targets []string // in the file afterwards
		fails   bool
	}{
		"no file, save":      {"", []int{0}, true, []string{"linux-arm64"}, false},
		"no file, not saved": {"", []int{1}, true, nil, false},
		"use the file":       {full, []int{0}, false, []string{"windows"}, false},
		"choose again, save": {full, []int{1, 0}, true, []string{"linux-arm64"}, false},
		"choose again, not":  {full, []int{1, 1}, true, []string{"windows"}, false},
		"stop":               {full, []int{2}, false, []string{"windows"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if c.file != "" {
				os.WriteFile(filepath.Join(dir, config.File), []byte(c.file), 0o600)
			}
			o, err := config.Read(dir)
			if err != nil {
				t.Fatal(err)
			}
			base, asked, picks := *o, false, c.picks
			o.Out, o.Version = "elsewhere", "9.9.9" // flags, for this time only
			p := &packer{dir: dir, Config: o, base: &base, found: c.file != "", log: io.Discard,
				ask: func(q *questions) error {
					asked = true
					q.targets = []target.Target{{OS: "linux", Arch: "arm64"}}
					return nil
				},
				pick: func(string, ...string) (int, error) {
					n := picks[0]
					picks = picks[1:]
					return n, nil
				},
			}
			_, err = p.decide(app)
			if (err != nil) != c.fails || asked != c.asked || len(picks) != 0 {
				t.Errorf("asked %v, %d answers left, %v", asked, len(picks), err)
			}
			after, err := config.Read(dir)
			if err != nil || !slices.Equal(after.Targets, c.targets) || after.Out != "" || after.Version != "" {
				t.Errorf("the file has %+v, %v", after, err)
			}
			if c.file != "" && after.Env["A"] != "kept" {
				t.Error("a setting was lost")
			}
		})
	}
}

const full = `{"targets":["windows"],"includeNode":true,"bytecode":false,"window":"none","mac":{"output":"app"},"env":{"A":"kept"}}`
