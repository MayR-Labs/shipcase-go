package window

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinks(t *testing.T) {
	const app = "http://localhost:3000"
	for link, want := range map[string]bool{
		"http://localhost:3000/receipt": false, "http://localhost:4000/": true, "https://example.com": true,
		"about:blank": false, "blob:http://localhost:3000/x": false, "": false, "mailto:a@b.c": false,
	} {
		if elsewhere(app, link) != want {
			t.Errorf("%q: %v", link, !want)
		}
	}
	if !forSystem("MAILTO:a@b.c") || forSystem("https://example.com") {
		t.Error("wrong about mailto")
	}
}

func TestFreeName(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bill.pdf"), nil, 0o600)
	for name, want := range map[string]string{"bill.pdf": "bill 2.pdf", "a.txt": "a.txt", "../../x": "x", `..\y`: "y", "": "download", "..": "download"} {
		if got := freeName(dir, name); got != filepath.Join(dir, want) {
			t.Errorf("%q: %s", name, got)
		}
	}
}
