package cli

import (
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/project"
	"github.com/MayR-Labs/shipcase-go/internal/target"
)

func TestChoose(t *testing.T) {
	host := []target.Target{target.Host()}
	next := &project.Framework{ID: "next", Server: true, Bytecode: true}
	type result struct {
		targets        []target.Target
		node, bytecode bool
	}
	for name, c := range map[string]struct {
		config config.Config
		made   *project.Framework
		want   result
		fails  string
	}{
		"nothing chosen":       {config.Config{}, next, result{host, false, false}, ""},
		"what the file says":   {config.Config{Targets: []string{"linux"}, IncludeNode: true}, next, result{[]target.Target{{OS: "linux", Arch: "amd64"}}, true, false}, ""},
		"bytecode brings node": {config.Config{Targets: []string{"all"}, Bytecode: true}, next, result{target.All, true, true}, ""},
		"bytecode, not node":   {config.Config{Bytecode: true, Set: map[string]bool{"includeNode": true}}, next, result{}, "includeNode"},
		"bytecode, not Next":   {config.Config{Bytecode: true}, &project.Framework{ID: "nuxt", Server: true}, result{}, "Next.js"},
		"browser only":         {config.Config{IncludeNode: true}, &project.Framework{ID: "react"}, result{host, false, false}, ""},
		"no such system":       {config.Config{Targets: []string{"amiga"}}, next, result{}, "amiga"},
	} {
		t.Run(name, func(t *testing.T) {
			p := &packer{Config: &c.config, log: io.Discard}
			targets, err := p.choose(&project.Project{Name: "shop", Framework: c.made})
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
