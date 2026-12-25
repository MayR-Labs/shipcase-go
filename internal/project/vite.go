package project

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
)

// vite is for apps that run in the browser only, made with React, Vue or others.
// Create React App works the same way.
var vite = &Framework{ID: "vite", Label: "Vite", packages: []string{"vite", "react-scripts"}, command: []string{"vite", "build"}}

func init() { vite.collect = collectVite }

func viteLabel(uses func(string) bool) string {
	for _, x := range [][2]string{{"react", "React with"}, {"vue", "Vue with"}, {"svelte", "Svelte with"}, {"solid-js", "Solid with"}, {"preact", "Preact with"}} {
		if uses(x[0]) {
			return x[1]
		}
	}
	return "a browser app with"
}

func collectVite(p *Project, o Options) (*Output, error) {
	for _, name := range []string{cmp.Or(o.Dist, "dist"), "build"} {
		dir := filepath.Join(p.Dir, filepath.FromSlash(name))
		if _, err := os.Stat(filepath.Join(dir, "index.html")); err == nil {
			return static(dir, "index.html") // pages are made in the browser
		}
		if o.Dist != "" {
			break
		}
	}
	return nil, fmt.Errorf("there is no index.html in %s. If the project builds in another folder, set \"dist\" to it", cmp.Or(o.Dist, "dist"))
}
