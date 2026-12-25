package project

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"github.com/MayR-Labs/shipcase-go/internal/files"
)

var nuxt = &Framework{
	ID: "nuxt", Label: "Nuxt", Server: true, packages: []string{"nuxt"}, command: []string{"nuxt", "build"},
	// A project may be set up for a host such as Vercel, which gives another server
	env: []string{"NITRO_PRESET=node-server"}, output: ".output",
}

func init() { nuxt.collect = collectNuxt }

// collectNuxt gathers what Nuxt built. Its server has all the packages it needs.
func collectNuxt(p *Project, _ Options) (*Output, error) {
	built := filepath.Join(p.Dir, ".output")
	if _, err := os.Stat(filepath.Join(built, "server", "index.mjs")); err != nil {
		if _, e := os.Stat(filepath.Join(built, "public", "index.html")); e == nil {
			return static(filepath.Join(built, "public"), "200.html") // nuxt generate
		}
		return nil, errors.New("there is no build in .output. Build without --skip-build, and check that the project's config doesn't set another folder")
	}
	s := files.Set{}
	for _, name := range []string{"server", "public"} { // the server looks for public beside itself
		if _, err := os.Stat(filepath.Join(built, name)); err != nil {
			continue
		}
		if err := s.AddDir(filepath.Join(built, name), path.Join(bundle.AppDir, name)); err != nil {
			return nil, err
		}
	}
	for name := range s {
		if path.Base(name) == ".DS_Store" || strings.HasPrefix(name, bundle.AppDir+"/server/") && path.Ext(name) == ".map" {
			delete(s, name)
		}
	}
	return &Output{Files: s, Root: bundle.AppDir, Server: "server/index.mjs"}, nil
}
