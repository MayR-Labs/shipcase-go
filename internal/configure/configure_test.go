package configure

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/config"
)

// page is a project and its server
type page struct {
	*testing.T
	*Server
	dir string
}

func newPage(t *testing.T) *page {
	p := &page{T: t, dir: t.TempDir()}
	p.write("package.json", `{"name":"shop","version":"1.2.3","dependencies":{"next":"16"}}`)
	p.write("node_modules/next/package.json", `{"version":"16.0.0"}`)
	p.write(config.File, `{"name":"shop","targets":["linux-x64"],"includeNode":true}`)
	s, err := New(p.dir, "test", "shipcase build")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.root.Close() })
	s.port, p.Server = DefaultPort, s
	return p
}

func (p *page) write(name, text string) {
	p.Helper()
	file := filepath.Join(p.dir, filepath.FromSlash(name))
	os.MkdirAll(filepath.Dir(file), 0o755)
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		p.Fatal(err)
	}
}

func (p *page) request(method, path string, body any) *http.Request {
	b, _ := json.Marshal(body)
	r := httptest.NewRequest(method, "http://localhost:4080"+path, bytes.NewReader(b))
	r.Header.Set(tokenHeader, p.token)
	return r
}

func (p *page) send(r *http.Request) (int, map[string]any) {
	p.Helper()
	w := httptest.NewRecorder()
	p.ServeHTTP(w, r)
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		p.Fatalf("%s %s sent %q", r.Method, r.URL, w.Body)
	}
	return w.Code, out
}

func (p *page) call(method, path string, body any) (int, map[string]any) {
	p.Helper()
	return p.send(p.request(method, path, body))
}

func picture(size int) []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, size, size)))
	return b.Bytes()
}

func problems(answer map[string]any) []string {
	var out []string
	for _, p := range answer["problems"].([]any) {
		out = append(out, p.(map[string]any)["option"].(string))
	}
	return out
}

func TestGuards(t *testing.T) {
	p := newPage(t)
	_, code, _ := strings.Cut(p.Link(), "#code=")
	if status, got := p.call("POST", "/api/session", map[string]string{"code": code}); status != 200 || got["token"] != p.token {
		t.Errorf("the link gave %d, %v", status, got)
	}
	if status, _ := p.call("POST", "/api/session", map[string]string{"code": code}); status != 401 {
		t.Errorf("the link worked twice: %d", status)
	}
	for name, c := range map[string]struct {
		change func(*http.Request)
		want   int
	}{
		"the page":            {func(r *http.Request) { r.Header.Set("Origin", "http://localhost:4080") }, 200},
		"no token":            {func(r *http.Request) { r.Header.Del(tokenHeader) }, 401},
		"another token":       {func(r *http.Request) { r.Header.Set(tokenHeader, "x") }, 401},
		"another host":        {func(r *http.Request) { r.Host = "evil.example" }, 403},
		"another website":     {func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") }, 403},
		"another local port":  {func(r *http.Request) { r.Header.Set("Origin", "http://localhost:3000") }, 403},
		"a cross-site script": {func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, 403},
	} {
		r := p.request("GET", "/api/state", nil)
		c.change(r)
		if status, _ := p.send(r); status != c.want {
			t.Errorf("%s: %d, want %d", name, status, c.want)
		}
	}
	w := httptest.NewRecorder()
	p.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:4080/", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "<title>Shipcase") {
		t.Errorf("the page itself: %d", w.Code)
	}
}

func TestSave(t *testing.T) {
	p := newPage(t)
	_, state := p.call("GET", "/api/state", nil)
	c, revision := state["config"].(map[string]any), state["revision"]
	c["title"] = "My Shop"
	send := map[string]any{"config": c, "revision": revision, "icon": picture(512)}
	status, got := p.call("PUT", "/api/config", send)
	if status != 200 || got["icon"] != "shipcase/icon.png" || !p.Saved() {
		t.Fatalf("%d, %v", status, got)
	}
	read, err := config.Read(p.dir)
	if err != nil || read.Title != "My Shop" || read.Icon != "shipcase/icon.png" || !slices.Equal(read.Targets, []string{"linux-x64"}) {
		t.Errorf("%+v, %v", read, err)
	}

	// The page still has what the file said before
	if status, got := p.call("PUT", "/api/config", send); status != 409 || got["error"] != "changed" {
		t.Errorf("it replaced a newer file: %d, %v", status, got)
	}
	send["revision"] = ""
	c["name"] = "My Shop"
	if status, _ := p.call("PUT", "/api/config", send); status != 422 {
		t.Errorf("it saved a wrong name: %d", status)
	}
	c["name"], c["colour"] = "shop", "red"
	if status, _ := p.call("PUT", "/api/config", send); status != 422 {
		t.Errorf("it saved an option that does not exist: %d", status)
	}
	delete(c, "colour")
	send["icon"] = []byte("not a picture")
	if status, _ := p.call("PUT", "/api/config", send); status != 422 {
		t.Errorf("it saved a wrong picture: %d", status)
	}
}

// A picture that shipcase did not put there is not replaced
func TestSaveIcon(t *testing.T) {
	p := newPage(t)
	p.write("shipcase/icon.png", "someone's")
	if name, err := p.saveIcon(picture(256)); err != nil || name != "shipcase/icon-2.png" {
		t.Errorf("%s, %v", name, err)
	}
	if b, _ := os.ReadFile(filepath.Join(p.dir, "shipcase/icon.png")); string(b) != "someone's" {
		t.Error("it replaced a file that is not its own")
	}
	p.write(config.File, `{"icon":"shipcase/icon-2.png"}`)
	if name, err := p.saveIcon(picture(300)); err != nil || name != "shipcase/icon-2.png" {
		t.Errorf("a new icon went to %s, %v", name, err)
	}
}

func TestCheck(t *testing.T) {
	p := newPage(t)
	p.write(".env.client", "THEME=dark\nSTRIPE_SECRET_KEY=sk_live_do_not_show\n")
	check := func(options map[string]any) map[string]any {
		t.Helper()
		status, got := p.call("POST", "/api/check", map[string]any{"config": options})
		if status != 200 {
			t.Fatalf("%d, %v", status, got)
		}
		return got
	}
	got := check(map[string]any{"targets": []string{"darwin-arm64", "windows-x64"}, "window": "webview", "mac": map[string]string{"output": "app"}, "envFile": ".env.client"})
	if found := problems(got); len(found) != 0 {
		t.Errorf("problems with %v", found)
	}
	text, _ := json.Marshal(got)
	if strings.Contains(string(text), "sk_live") {
		t.Error("the page got the value of a secret")
	}
	if want := `"envFile":[{"name":"STRIPE_SECRET_KEY","secret":true},{"name":"THEME","secret":false}]`; !strings.Contains(string(text), want) {
		t.Errorf("no %s in %s", want, text)
	}
	for _, file := range []string{"shop-1_2_3-darwin-arm64.zip", "shop-1_2_3-windows-x64.exe"} {
		if !strings.Contains(string(text), file) {
			t.Errorf("no %s in %s", file, text)
		}
	}
	found := problems(check(map[string]any{"targets": []string{}, "icon": "none.png", "envFile": ".env.none", "include": []string{"none"}, "env": map[string]string{"PORT": "http", "A B": ""}, "bytecode": true, "host": ""}))
	for _, want := range []string{"targets", "icon", "envFile", "include", "env", "bytecode", "host"} {
		if !slices.Contains(found, want) {
			t.Errorf("nothing wrong with %s? %v", want, found)
		}
	}
}

// Nothing outside the project can be seen
func TestFiles(t *testing.T) {
	p := newPage(t)
	other := t.TempDir()
	os.WriteFile(filepath.Join(other, "private.png"), picture(16), 0o600)
	p.write("public/logo.png", string(picture(16)))
	links := os.Symlink(other, filepath.Join(p.dir, "away")) == nil
	_, got := p.call("GET", "/api/files?dir=.", nil)
	text, _ := json.Marshal(got)
	if s := string(text); !strings.Contains(s, "public") || strings.Contains(s, "away") || strings.Contains(s, "node_modules") {
		t.Errorf("listed %s", s)
	}
	for _, dir := range []string{"..", "/", "away", "public/../.."} {
		if status, got := p.call("GET", "/api/files?dir="+dir, nil); status != 422 {
			t.Errorf("%s was listed: %v", dir, got)
		}
	}
	for path, want := range map[string]int{"public/logo.png": 200, "../private.png": 404, "package.json": 404, "away/private.png": 404} {
		w := httptest.NewRecorder()
		p.ServeHTTP(w, p.request("GET", "/api/picture?path="+path, nil))
		if w.Code != want && !(path == "away/private.png" && (w.Code >= 400 || !links)) {
			t.Errorf("%s: %d, want %d", path, w.Code, want)
		}
	}
}

func TestServe(t *testing.T) {
	p := newPage(t)
	if err := p.Listen(0); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- p.Serve(context.Background()) }()
	link, _, _ := strings.Cut(p.Link(), "#")
	r, _ := http.NewRequest("POST", link+"api/finish", nil)
	r.Header.Set(tokenHeader, p.token)
	answer, err := http.DefaultClient.Do(r)
	if err != nil || answer.StatusCode != 200 {
		t.Fatal(answer, err)
	}
	answer.Body.Close()
	select {
	case err := <-done:
		if err != nil || p.Saved() {
			t.Errorf("saved %v, %v", p.Saved(), err)
		}
	case <-time.After(10 * time.Second):
		t.Error("Finish did not stop it")
	}
}
