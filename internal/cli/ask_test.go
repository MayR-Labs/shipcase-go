package cli

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/MayR-Labs/shipcase-go/internal/config"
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
		"enter on everything":  {config.Config{Set: set()}, keep, result{host, true, true}, ""},
		"everything is chosen": {config.Config{Targets: []string{"linux"}, Set: set("targets", "includeNode", "bytecode", "window")}, func(*questions) error { return errors.New("asked") }, result{[]target.Target{{OS: "linux", Arch: "amd64"}}, false, false}, ""},
		"all, so no bytecode":  {config.Config{Targets: []string{"all"}, Set: set("targets")}, keep, result{target.All, true, false}, ""},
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
	if got := q.command([]string{"../my shop"}); got != "shipcase '../my shop' --all-targets --include-node --bytecode=false" {
		t.Error(got)
	}
	q = &questions{askWindow: true, window: config.Electron}
	if got := q.command(nil); got != "shipcase --window electron" {
		t.Error(got)
	}
	q = &questions{askTargets: true, targets: target.All[:2]}
	if got := q.command([]string{"--include-node"}); got != "shipcase --include-node --target linux-x64,linux-arm64" {
		t.Error(got)
	}
}
