package launch

import (
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStatic(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{"app/index.html": "home", "app/about.html": "about", "app/docs/index.html": "docs", "app/a.js": "code", "app/404.html": "lost", "secret": "secret"} {
		file := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(file), 0o755)
		os.WriteFile(file, []byte(text), 0o600)
	}
	os.Symlink(filepath.Join(dir, "secret"), filepath.Join(dir, "app", "link")) // may not work on Windows, which is fine
	root, err := os.OpenRoot(filepath.Join(dir, "app"))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, c := range []struct {
		fallback, method, path string
		status                 int
		body                   string
	}{
		{"", "GET", "/", 200, "home"}, {"", "GET", "/about", 200, "about"}, {"", "GET", "/docs/", 200, "docs"}, {"", "GET", "/docs", 200, "docs"},
		{"", "GET", "/a.js", 200, "code"}, {"", "GET", "/nothing", 404, "lost"}, {"", "POST", "/", 405, ""},
		{"index.html", "GET", "/items/3", 200, "home"}, {"index.html", "GET", "/logo.png", 404, "lost"},
		{"", "GET", "/../secret", 404, "lost"}, {"", "GET", "/%2e%2e/secret", 404, "lost"}, {"", "GET", "/link", 404, "lost"},
	} {
		w := httptest.NewRecorder()
		static{root, c.fallback}.ServeHTTP(w, httptest.NewRequest(c.method, "http://localhost"+c.path, nil))
		if w.Code != c.status || !strings.Contains(w.Body.String(), c.body) {
			t.Errorf("%s %s: %d %q", c.method, c.path, w.Code, w.Body)
		}
	}
	mime.AddExtensionType(".js", "text/plain") // as some Windows computers say
	js := httptest.NewRecorder()
	static{root, ""}.ServeHTTP(js, httptest.NewRequest(http.MethodGet, "/a.js", nil))
	if got := js.Header().Get("Content-Type"); got != "text/javascript; charset=utf-8" {
		t.Errorf("a script is %q", got)
	}
	w, r := httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/nothing", nil)
	r.Header.Set("Range", "bytes=0-1")
	if (static{root, ""}).ServeHTTP(w, r); w.Code != 404 || w.Body.String() != "lost" {
		t.Errorf("a part of a missing page: %d %q", w.Code, w.Body)
	}
}
