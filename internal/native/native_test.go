package native

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/MayR-Labs/shipcase-go/internal/files"
	"github.com/MayR-Labs/shipcase-go/internal/target"
)

var (
	elf = "\x7fELF" + strings.Repeat("\x00", 14) + "\x3e\x00" + strings.Repeat("\x00", 60)
	mac = "\xcf\xfa\xed\xfe\x07\x00\x00\x01" + strings.Repeat("\x00", 60)
)

// npm is a small registry
func npm(t *testing.T, packages map[string]map[string]string) {
	t.Helper()
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/")
		id, isTar := strings.CutSuffix(id, ".tgz")
		content, ok := packages[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		var b bytes.Buffer
		g := gzip.NewWriter(&b)
		a := tar.NewWriter(g)
		names := []string{}
		for name := range content {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			a.WriteHeader(&tar.Header{Name: "package/" + name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(content[name]))})
			a.Write([]byte(content[name]))
		}
		a.Close()
		g.Close()
		if isTar {
			w.Write(b.Bytes())
			return
		}
		sum := sha512.Sum512(b.Bytes())
		m := map[string]any{}
		json.Unmarshal([]byte(content["package.json"]), &m)
		m["dist"] = map[string]string{"tarball": s.URL + "/" + (&url.URL{Path: id}).EscapedPath() + ".tgz", "integrity": "sha512-" + base64.StdEncoding.EncodeToString(sum[:])}
		json.NewEncoder(w).Encode(m)
	}))
	old := registry
	registry = s.URL
	t.Cleanup(func() { registry = old; s.Close() })
}

func app() files.Set {
	text := func(s string) files.File { return files.File{Data: []byte(s)} }
	return files.Set{
		"app/server.js":          text(""),
		"app/node_modules/sharp": {Link: ".pnpm/sharp@1.0.0/node_modules/sharp"},
		"app/node_modules/.pnpm/sharp@1.0.0/node_modules/sharp/package.json": text(`{"name":"sharp","version":"1.0.0","optionalDependencies":{
			"@img/sharp-darwin-x64":"1.0.0","@img/sharp-linux-x64":"1.0.0","@img/sharp-linuxmusl-x64":"1.0.0","@img/sharp-linux-arm64":"1.0.0"}}`),
		"app/node_modules/.pnpm/sharp@1.0.0/node_modules/@img/sharp-darwin-x64":                                {Link: "../../../@img+sharp-darwin-x64@1.0.0/node_modules/@img/sharp-darwin-x64"},
		"app/node_modules/.pnpm/@img+sharp-darwin-x64@1.0.0/node_modules/@img/sharp-darwin-x64/package.json":   text(`{"name":"@img/sharp-darwin-x64","version":"1.0.0"}`),
		"app/node_modules/.pnpm/@img+sharp-darwin-x64@1.0.0/node_modules/@img/sharp-darwin-x64/lib/sharp.node": text(mac),

		"app/node_modules/hash/package.json":                text(`{"name":"hash","version":"2.0.0"}`),
		"app/node_modules/hash/prebuilds/darwin-x64/h.node": text(mac),
	}
}

func TestAdapt(t *testing.T) {
	npm(t, map[string]map[string]string{
		"@img/sharp-linux-x64/1.0.0": {"package.json": `{"name":"@img/sharp-linux-x64","version":"1.0.0","os":["linux"],"cpu":["x64"],"optionalDependencies":{"@img/vips-linux-x64":"3.0.0","@img/vips-linux-arm64":"3.0.0"}}`, "lib/sharp.node": elf},
		"@img/vips-linux-x64/3.0.0":  {"package.json": `{"name":"@img/vips-linux-x64","version":"3.0.0"}`, "lib/vips.so.42": elf},
		"hash/2.0.0":                 {"package.json": `{"name":"hash","version":"2.0.0"}`, "prebuilds/linux-x64/h.node": elf, "prebuilds/darwin-x64/h.node": mac, "src/h.c": "c"},
	})
	a := &Adapter{Cache: t.TempDir()}
	s := app()
	before := len(s)
	if added, err := a.Adapt(t.Context(), s, target.Target{OS: "darwin", Arch: "amd64"}); err != nil || added != nil || len(s) != before {
		t.Fatalf("changed an app that was right: %v, %v", added, err)
	}
	for range 2 { // the second time from the cache
		s = app()
		added, err := a.Adapt(t.Context(), s, target.Target{OS: "linux", Arch: "amd64"})
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"@img/sharp-linux-x64 1.0.0", "@img/vips-linux-x64 3.0.0", "hash 2.0.0"}; !slices.Equal(added, want) {
			t.Errorf("added %q", added)
		}
		in := "app/node_modules/.pnpm/sharp@1.0.0/node_modules/"
		want := []string{
			in + "@img/sharp-linux-x64/lib/sharp.node", in + "@img/sharp-linux-x64/package.json",
			in + "@img/vips-linux-x64/lib/vips.so.42", in + "@img/vips-linux-x64/package.json",
			in + "sharp/package.json",
			"app/node_modules/hash/package.json", "app/node_modules/hash/prebuilds/darwin-x64/h.node", "app/node_modules/hash/prebuilds/linux-x64/h.node",
			"app/node_modules/sharp", "app/server.js",
		}
		if got := s.Names(); !slices.Equal(got, want) {
			t.Errorf("files:\n%s", strings.Join(got, "\n"))
		}
	}
}

func TestStuck(t *testing.T) {
	npm(t, map[string]map[string]string{"sqlite/1.0.0": {"package.json": `{"name":"sqlite","version":"1.0.0"}`, "src/s.c": "c"}})
	s := files.Set{
		"app/node_modules/sqlite/package.json":                {Data: []byte(`{"name":"sqlite","version":"1.0.0"}`)},
		"app/node_modules/sqlite/build/Release/s.node":        {Data: []byte(mac)},
		"app/src/generated/prisma/libquery-darwin.dylib.node": {Data: []byte(mac)},
	}
	linux := target.Target{OS: "linux", Arch: "amd64"}
	a := &Adapter{Cache: t.TempDir()}
	_, err := a.Adapt(t.Context(), s, linux)
	if msg := fmt.Sprint(err); !strings.Contains(msg, "sqlite 1.0.0 (for darwin-x64)") || !strings.Contains(msg, "binaryTargets") {
		t.Errorf("got %v", err)
	}
	a.Ignore = []string{"sqlite", "src/generated/prisma"}
	if _, err := a.Adapt(t.Context(), s, linux); err != nil {
		t.Error(err)
	}
}
