package project

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func project(t *testing.T, more map[string]string) *Project {
	t.Helper()
	dir := t.TempDir()
	all := map[string]string{
		"package.json":                                          `{"name":"@acme/My Shop","version":"2.0.0","scripts":{"build":"next build"},"dependencies":{"next":"16"}}`,
		"node_modules/next/package.json":                        `{"version":"16.0.0","engines":{"node":">=20.9.0"}}`,
		".env":                                                  "API_SECRET=very-secret-value\nPLAIN=not-a-secret-name\nDATABASE_URL=file:./dev.db\nREDIS_URL=redis://u:pw@host\n",
		"public/logo.svg":                                       "svg",
		"public/kept.map":                                       "a real map",
		".next/required-server-files.json":                      `{"relativeAppDir":"apps/shop","config":{"output":"standalone"}}`,
		".next/static/chunks/a.js":                              "browser",
		".next/static/chunks/a.js.map":                          "source",
		".next/standalone/apps/shop/server.js":                  "server",
		".next/standalone/apps/shop/.env":                       "API_SECRET=very-secret-value",
		".next/standalone/apps/shop/.env.production":            "x",
		".next/standalone/apps/shop/package.json":               "{}",
		".next/standalone/apps/shop/src/page.tsx":               "source",
		".next/standalone/apps/shop/notes.txt":                  "hello",
		".next/standalone/apps/shop/data/dev.sqlite":            "the developer's data",
		".next/standalone/apps/shop/shipcase/builds/2026/old":   "an old program",
		".next/standalone/apps/shop/.next/server/page.js":       "code very-secret-value",
		".next/standalone/apps/shop/.next/server/page.js.map":   "source",
		".next/standalone/apps/shop/.next/server/page.nft.json": "{}",
		".next/standalone/apps/shop/.next/server/about.html":    "oops very-secret-value file:./dev.db redis://u:pw@host",
		".next/standalone/packages/ui/button.tsx":               "source",
		".next/standalone/node_modules/x/index.js":              "x",
		".next/standalone/node_modules/x/index.d.ts":            "x",
		".next/standalone/node_modules/img/lib/img.node":        "compiled",
		"node_modules/img/lib/img.node":                         "compiled",
		"node_modules/img/lib/vips-42.dll":                      "a library that Next.js missed",
		"node_modules/img/lib/libvips.so.42":                    "another",
		"node_modules/img/lib/notes.txt":                        "not needed",
		"drizzle/0001.sql":                                      "create table",
	}
	for k, v := range more {
		all[k] = v
	}
	for name, text := range all {
		p := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, err := Detect(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCollect(t *testing.T) {
	p := project(t, nil)
	if p.Name != "my-shop" || p.Version != "2.0.0" || p.NodeMin != "20.9.0" {
		t.Errorf("read %+v", p)
	}
	o, err := p.Collect(Options{Include: []string{"drizzle"}, Persist: []string{"data"}, Out: filepath.Join(p.Dir, "shipcase", "builds")})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"app/apps/shop/.next/server/about.html",
		"app/apps/shop/.next/server/page.js",
		"app/apps/shop/.next/static/chunks/a.js",
		"app/apps/shop/drizzle/0001.sql",
		"app/apps/shop/notes.txt",
		"app/apps/shop/package.json",
		"app/apps/shop/public/kept.map",
		"app/apps/shop/public/logo.svg",
		"app/apps/shop/server.js",
		"app/node_modules/img/lib/img.node",
		"app/node_modules/img/lib/libvips.so.42",
		"app/node_modules/img/lib/vips-42.dll",
		"app/node_modules/x/index.js",
	}
	if got := o.Files.Names(); !slices.Equal(got, want) {
		t.Errorf("packed:\n%s", strings.Join(got, "\n"))
	}
	if o.Server != "apps/shop/server.js" || !slices.Equal(o.Extra, []string{"apps/shop/drizzle/0001.sql", "apps/shop/notes.txt"}) {
		t.Errorf("server %s, extra %v", o.Server, o.Extra)
	}
	if !slices.Equal(o.Leaks, []string{"API_SECRET in apps/shop/.next/server/about.html and 1 more", "REDIS_URL in apps/shop/.next/server/about.html"}) {
		t.Errorf("leaks %v", o.Leaks)
	}
}

func TestSecretNames(t *testing.T) {
	for name, want := range map[string]bool{
		"CLERK_SECRET_KEY": true, "DATABASE_URL": true, "SENTRY_DSN": true, "SMTP_PASS": true, "API_KEY": true, "MONGODB_URI": true,
		"APP_URL": false, "KEYBOARD": false, "NODE_ENV": false, "PASSENGER": false,
	} {
		if secret.MatchString(name) != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
}

func TestBuildCommand(t *testing.T) {
	p := project(t, map[string]string{"pnpm-lock.yaml": ""})
	if got := strings.Join(p.buildCommand(), " "); got != "pnpm run build" {
		t.Error(got)
	}
	p.script = false
	if got := strings.Join(p.buildCommand(), " "); got != "npx --no-install next build" {
		t.Error(got)
	}
}
