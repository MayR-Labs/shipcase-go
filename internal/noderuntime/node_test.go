package noderuntime

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/MayR-Labs/shipcase-go/internal/target"
)

func TestGet(t *testing.T) {
	var tgz, zipped bytes.Buffer
	g := gzip.NewWriter(&tgz)
	w := tar.NewWriter(g)
	for name, text := range map[string]string{"bin/node": "a node", "LICENSE": "a licence", "README.md": "no"} {
		w.WriteHeader(&tar.Header{Name: "node-v24.1.0-linux-x64/" + name, Size: int64(len(text)), Mode: 0o644})
		w.Write([]byte(text))
	}
	w.Close()
	g.Close()
	z := zip.NewWriter(&zipped)
	for name, text := range map[string]string{"node.exe": "a node", "LICENSE": "a licence"} {
		f, _ := z.Create("node-v24.1.0-win-x64/" + name)
		f.Write([]byte(text))
	}
	z.Close()
	pages := map[string]string{
		"/index.json":                             `[{"version":"v25.0.0"},{"version":"v24.1.0"},{"version":"v24.0.9"},{"version":"v2.1.0"}]`,
		"/v24.1.0/node-v24.1.0-linux-x64.tar.gz":  tgz.String(),
		"/v24.1.0/node-v24.1.0-win-x64.zip":       zipped.String(),
		"/v24.1.0/node-v24.1.0-darwin-x64.tar.gz": "broken",
		"/v24.1.0/SHASUMS256.txt": fmt.Sprintf("%x  node-v24.1.0-linux-x64.tar.gz\n%x  node-v24.1.0-win-x64.zip\n%x  node-v24.1.0-darwin-x64.tar.gz\n",
			sha256.Sum256(tgz.Bytes()), sha256.Sum256(zipped.Bytes()), sha256.Sum256([]byte("whole"))),
	}
	asked := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if p, ok := pages[r.URL.Path]; ok {
			fmt.Fprint(w, p)
			return
		}
		http.NotFound(w, r)
	}))
	defer s.Close()
	old := dist
	dist = s.URL
	defer func() { dist = old }()

	version, err := Resolve(t.Context(), "24")
	if err != nil || version != "v24.1.0" {
		t.Fatalf("resolved to %s, %v", version, err)
	}
	if v, err := Resolve(t.Context(), "2"); err != nil || v != "v2.1.0" {
		t.Errorf("resolved 2 to %s, %v", v, err)
	}
	cache := t.TempDir()
	for _, sys := range []target.Target{{OS: "linux", Arch: "amd64"}, {OS: "windows", Arch: "amd64"}} {
		for range 2 {
			r, err := Get(t.Context(), cache, version, sys)
			if err != nil {
				t.Fatal(err)
			}
			node, _ := os.ReadFile(r.Node)
			license, _ := os.ReadFile(r.License)
			if string(node) != "a node" || string(license) != "a licence" {
				t.Errorf("%s: got %q and %q", sys, node, license)
			}
		}
	}
	if asked != 6 {
		t.Errorf("asked %d times, so downloads are not kept", asked)
	}
	if _, err := Get(t.Context(), cache, version, target.Target{OS: "darwin", Arch: "amd64"}); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Errorf("a broken download gave %v", err)
	}
}
