package files

import (
	"bytes"
	"os"
	"path"
	"path/filepath"
	"testing"
)

func TestAddDir(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	write := func(p string) {
		os.MkdirAll(filepath.Dir(p), 0o700)
		if err := os.WriteFile(p, []byte(p), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "store/a/index.js"))
	write(filepath.Join(root, "store/b/index.js"))
	write(filepath.Join(other, "c/index.js"))
	for at, to := range map[string]string{
		"modules/a": "../store/a", "store/a/b": "../b", "file.js": "store/a/index.js",
		"modules/c": filepath.Join(other, "c"), "gone": "nowhere",
	} {
		os.MkdirAll(filepath.Dir(filepath.Join(root, at)), 0o700)
		if err := os.Symlink(to, filepath.Join(root, at)); err != nil {
			t.Skip("this system does not allow links:", err)
		}
	}
	s := Set{}
	if err := s.AddDir(root, "app"); err != nil {
		t.Fatal(err)
	}
	if s["app/modules/a"].Link != "../store/a" || s["app/file.js"].Path == "" || s["app/modules/c/index.js"].Path == "" || len(s) != 6 {
		t.Errorf("got %v", s)
	}
	if got := s.Resolve("app/modules/a/b/index.js"); got != "app/store/b/index.js" {
		t.Errorf("resolved to %s", got)
	}
	var one, two bytes.Buffer
	if err := s.Pack(&one); err != nil {
		t.Fatal(err)
	}
	s.Pack(&two)
	if !bytes.Equal(one.Bytes(), two.Bytes()) {
		t.Error("packing twice gave different files")
	}
	s.Remove("app/store")
	if len(s) != 3 {
		t.Errorf("after removing: %v", s)
	}
}

func TestShorten(t *testing.T) {
	s := Set{
		"app/node_modules/next": {Link: ".pnpm/next@16.4.6_react@19.3.0/node_modules/next"},
		"app/node_modules/.pnpm/next@16.4.6_react@19.3.0/node_modules/next/a": {},
		"app/node_modules/.pnpm/next@16.4.6_react@19.3.0/node_modules/react":  {Link: "../../react@19.3.0-long-name/node_modules/react"},
		"app/node_modules/.pnpm/react@19.3.0-long-name/node_modules/react/b":  {},
		"app/node_modules/.pnpm/node_modules/react":                           {Link: "../react@19.3.0-long-name/node_modules/react"},
	}
	n := len(s)
	s.Shorten()
	for _, name := range []string{"app/node_modules/next/a", "app/node_modules/.pnpm/node_modules/react/b"} {
		if _, ok := s[s.Resolve(name)]; !ok {
			t.Errorf("%s leads to %s, which is not there: %v", name, s.Resolve(name), s.Names())
		}
	}
	next := path.Dir(path.Dir(s.Resolve("app/node_modules/next/a")))
	if _, ok := s[s.Resolve(next+"/react/b")]; !ok || len(s) != n {
		t.Errorf("a package can't find the one it needs: %v", s.Names())
	}
	for name := range s {
		if len(name) > 60 {
			t.Errorf("%s is still long", name)
		}
	}
}
