package electron

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/files"
	"github.com/MayR-Labs/shipcase-go/internal/target"
)

func TestElectron(t *testing.T) {
	var mac bytes.Buffer
	z := zip.NewWriter(&mac)
	for _, f := range []struct {
		name, text string
		mode       fs.FileMode
	}{
		{"LICENSE", "a licence", 0o644},
		{"Electron.app/Contents/MacOS/Electron", "a program", 0o755},
		{"Electron.app/Contents/Info.plist", "<key>CFBundleName</key>\n\t<string>Electron</string><key>CFBundleExecutable</key><string>Electron</string><key>CFBundleIdentifier</key>\n<string>com.github.Electron</string>", 0o644},
		{"Electron.app/Contents/Resources/electron.icns", "their icon", 0o644},
		{"Electron.app/Contents/Resources/default_app.asar", "a welcome page", 0o644},
		{"Electron.app/Contents/Frameworks/X.framework/Versions/A/X", "a library", 0o755},
		{"Electron.app/Contents/Frameworks/X.framework/X", "Versions/A/X", 0o777 | fs.ModeSymlink},
	} {
		h := &zip.FileHeader{Name: f.name}
		h.SetMode(f.mode)
		w, _ := z.CreateHeader(h)
		w.Write([]byte(f.text))
	}
	z.Close()
	pages := map[string]string{
		"/electron/latest":                           `{"version":"45.8.2"}`,
		"/v45.8.2/electron-v45.8.2-darwin-arm64.zip": mac.String(),
		"/v45.8.2/SHASUMS256.txt":                    fmt.Sprintf("%x *electron-v45.8.2-darwin-arm64.zip\n", sha256.Sum256(mac.Bytes())),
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
	oldDist, oldRegistry := dist, registry
	dist, registry = s.URL, s.URL
	defer func() { dist, registry = oldDist, oldRegistry }()

	version, err := Resolve(t.Context(), "")
	if err != nil || version != "45.8.2" {
		t.Fatalf("resolved to %s, %v", version, err)
	}
	if _, err := Resolve(t.Context(), "45"); err == nil {
		t.Error("45 is not a full version")
	}
	arm, cache := target.Target{OS: "darwin", Arch: "arm64"}, t.TempDir()
	var got files.Set
	for range 2 {
		if got, err = Get(t.Context(), cache, version, arm); err != nil {
			t.Fatal(err)
		}
	}
	if asked != 3 {
		t.Errorf("asked %d times, so downloads are not kept", asked)
	}
	if _, err := Get(t.Context(), cache, version, target.Target{OS: "linux", Arch: "amd64"}); err == nil || !strings.Contains(err.Error(), "has no") {
		t.Errorf("a missing download gave %v", err)
	}

	set := files.Set{}
	o := config.ElectronOptions{Title: "Ada & $1 Shop", Width: 900}
	program, err := Add(set, got, "window", App{Name: "shop", Icon: "icon.png", ID: "com.example.shop.window", Opens: "com.example.shop", Mac: []byte("icns")}, o, arm)
	if err != nil {
		t.Fatal(err)
	}
	if program != "window/shop.app/Contents/MacOS/Electron" || !set[program].Exec {
		t.Errorf("runs %s, %+v", program, set[program])
	}
	if l := set["window/shop.app/Contents/Frameworks/X.framework/X"].Link; l != "Versions/A/X" {
		t.Errorf("the link is %q", l)
	}
	plist := string(set["window/shop.app/Contents/Info.plist"].Data)
	if !strings.Contains(plist, "<string>Ada &amp; $1 Shop</string><key>CFBundleExecutable</key><string>Electron</string><key>CFBundleIdentifier</key>\n<string>com.example.shop.window</string>") {
		t.Errorf("Info.plist is %s", plist)
	}
	if b := string(set["window/shop.app/Contents/Resources/app/options.json"].Data); !strings.Contains(b, `"width":900`) {
		t.Errorf("the options are %s", b)
	}
	if b := string(set["window/shop.app/Contents/Resources/electron.icns"].Data); b != "icns" {
		t.Errorf("the icon is %q", b)
	}
	for name, want := range map[string]bool{"window/shop.app/Contents/Resources/default_app.asar": false, "window/shop.app/Contents/Resources/app/main.cjs": true, "window/LICENSE": true, "window/shop.app/Contents/Resources/app/icon.png": true} {
		if _, ok := set[name]; ok != want {
			t.Errorf("%s: %v", name, ok)
		}
	}
}

func TestCheckIcon(t *testing.T) {
	file := filepath.Join(t.TempDir(), "icon.png")
	if CheckIcon("electron.icon", file) == nil {
		t.Error("a missing icon was fine")
	}
	for _, c := range []struct {
		w, h int
		fine bool
	}{{512, 512, true}, {64, 64, false}, {512, 256, false}} {
		var b bytes.Buffer
		png.Encode(&b, image.NewGray(image.Rect(0, 0, c.w, c.h)))
		os.WriteFile(file, b.Bytes(), 0o600)
		if err := CheckIcon("electron.icon", file); (err == nil) != c.fine {
			t.Errorf("%d by %d: %v", c.w, c.h, err)
		}
	}
	os.WriteFile(file, []byte("not a picture"), 0o600)
	if CheckIcon("electron.icon", file) == nil {
		t.Error("text was fine as an icon")
	}
}
