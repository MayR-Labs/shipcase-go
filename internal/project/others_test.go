package project

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func write(t *testing.T, all map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range all {
		p := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestDetect(t *testing.T) {
	for name, c := range map[string]struct{ deps, chosen, want, fails string }{
		"next":              {`"next":"16","vite":"8"`, "", "nextjs", ""},
		"nuxt":              {`"nuxt":"4"`, "", "nuxt", ""},
		"react":             {`"react":"19","vite":"8"`, "", "vite", ""},
		"chosen by a nick":  {`"react":"19","vite":"8"`, "react", "vite", ""},
		"uses vite inside":  {`"@sveltejs/kit":"2","vite":"8"`, "", "", "SvelteKit"},
		"but static":        {`"astro":"5","vite":"8"`, "vite", "vite", ""},
		"nothing":           {`"express":"5"`, "", "", "--framework"},
		"unknown":           {`"next":"16"`, "nextfoo", "", "nextjs, nuxt, vite"},
		"not installed yet": {`"react-scripts":"5"`, "", "", "Install"},
	} {
		dir := write(t, map[string]string{
			"package.json": `{"dependencies":{` + c.deps + `}}`, "node_modules/next/package.json": `{"version":"16.0.0"}`,
			"node_modules/nuxt/package.json": `{"version":"4.0.0"}`, "node_modules/vite/package.json": `{"version":"8.0.0"}`,
		})
		p, err := Detect(dir, c.chosen)
		if c.fails != "" {
			if err == nil || !strings.Contains(err.Error(), c.fails) {
				t.Errorf("%s: %v", name, err)
			}
		} else if err != nil || p.Framework.ID != c.want {
			t.Errorf("%s: %+v, %v", name, p, err)
		}
	}
}

func TestCollectOthers(t *testing.T) {
	for name, c := range map[string]struct {
		framework *Framework
		files     []string
		options   Options
		want      []string
		server    string
		fallback  string
	}{
		"nuxt": {nuxt, []string{".output/server/index.mjs", ".output/server/index.mjs.map", ".output/public/a.map", ".output/nitro.json", ".output/public/f.txt"},
			Options{}, []string{"app/public/a.map", "app/public/f.txt", "app/server/index.mjs"}, "server/index.mjs", ""},
		"nuxt generate": {nuxt, []string{".output/public/index.html", ".output/public/200.html"}, Options{}, []string{"app/200.html", "app/index.html"}, "", "200.html"},
		"vite":          {vite, []string{"dist/index.html", "dist/a.js", "dist/a.js.map", "src/main.jsx"}, Options{}, []string{"app/a.js", "app/index.html"}, "", "index.html"},
		"react-scripts": {vite, []string{"build/index.html"}, Options{}, []string{"app/index.html"}, "", "index.html"},
		"another dist":  {vite, []string{"dist/index.html", "www/index.html", "www/b.js"}, Options{Dist: "www"}, []string{"app/b.js", "app/index.html"}, "", "index.html"},
		"next export":   {nextjs, []string{"out/index.html", "out/about.html"}, Options{}, []string{"app/about.html", "app/index.html"}, "", ""},
	} {
		all := map[string]string{}
		for _, f := range c.files {
			all[f] = "x"
		}
		o, err := (&Project{Dir: write(t, all), Framework: c.framework}).Collect(c.options)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := o.Files.Names(); !slices.Equal(got, c.want) || o.Server != c.server || (o.Static != nil) != (c.server == "") || o.Static != nil && o.Static.Fallback != c.fallback {
			t.Errorf("%s: %v, server %q, %+v", name, got, o.Server, o.Static)
		}
	}
	left := write(t, map[string]string{"out/index.html": "x", ".next/required-server-files.json": `{"config":{"output":"export"}}`})
	if o, err := (&Project{Dir: left, Framework: nextjs}).Collect(Options{}); err != nil || o.Static == nil {
		t.Errorf("an export that left server files: %+v, %v", o, err)
	}
	if _, err := (&Project{Dir: t.TempDir(), Framework: vite}).Collect(Options{}); err == nil {
		t.Error("an app without a build was fine")
	}
}
