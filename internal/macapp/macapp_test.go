package macapp

import (
	"archive/zip"
	"bytes"
	"github.com/MayR-Labs/shipcase-go/internal/icons"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
)

func picture(t *testing.T, size int) string {
	t.Helper()
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, size, size)))
	file := filepath.Join(t.TempDir(), "icon.png")
	if err := os.WriteFile(file, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestApp(t *testing.T) {
	icon, err := icons.For("darwin", picture(t, 600))
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"ic07", "ic08", "ic09"} {
		if !bytes.Contains(icon, []byte(kind)) {
			t.Errorf("the icon has no %s", kind)
		}
	}
	if bytes.Contains(icon, []byte("ic10")) {
		t.Error("the icon was made larger than the picture")
	}

	for _, arch := range []string{"amd64", "arm64"} {
		dir := t.TempDir()
		stub := filepath.Join(dir, "stub")
		os.WriteFile(stub+".go", []byte("package main\nfunc main() { print(\"hello\") }"), 0o600)
		cmd := exec.Command("go", "build", "-o", stub, stub+".go")
		cmd.Env = append(os.Environ(), "GOOS=darwin", "GOARCH="+arch, "CGO_ENABLED=0")
		if msg, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, msg)
		}
		launcher, err := os.ReadFile(stub)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range []App{
			{Program: "shop", Title: "Ada & Çö", ID: "com.example.shop", Version: "1.2.3-beta+4", Hidden: true, Icon: icon, Resources: map[string][]byte{"a&b.txt": []byte("x")}},
			{Program: "shop", Title: "Plain", ID: "com.example.plain"},
		} {
			_, seal := a.Files()
			program := filepath.Join(dir, "packed")
			payload := bytes.Repeat([]byte("payload"), 10_001)
			if err := bundle.Write(program, launcher, &bundle.Manifest{Name: "shop"}, bytes.NewReader(payload), seal); err != nil {
				t.Fatal(err)
			}
			var b bytes.Buffer
			if err := a.Zip(&b, a.Title+".app", program); err != nil {
				t.Fatal(err)
			}
			z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
			if err != nil {
				t.Fatal(err)
			}
			out := t.TempDir()
			for _, f := range z.File {
				at := filepath.Join(out, filepath.FromSlash(f.Name))
				os.MkdirAll(filepath.Dir(at), 0o755)
				r, _ := f.Open()
				data, err := io.ReadAll(r)
				if err != nil {
					t.Fatal(err)
				}
				os.WriteFile(at, data, f.Mode())
			}
			folder := filepath.Join(out, a.Title+".app")
			opened, err := bundle.Open(filepath.Join(folder, "Contents", "MacOS", "shop"))
			if err != nil {
				t.Fatal(err)
			}
			got, _ := io.ReadAll(opened.Payload())
			opened.Close()
			if !bytes.Equal(got, payload) {
				t.Error("the app in the folder is not the one that was packed")
			}
			if a.Version != "" {
				info, _ := os.ReadFile(filepath.Join(folder, "Contents", "Info.plist"))
				for _, want := range []string{"<string>Ada &amp; Çö</string>", "<string>1.2.3</string>", "LSUIElement"} {
					if !strings.Contains(string(info), want) {
						t.Errorf("no %s in %s", want, info)
					}
				}
			}
			// The window is signed as bytes
			signed, err := bundle.SignMac(launcher, seal)
			if err != nil {
				t.Fatal(err)
			}
			if runtime.GOOS != "darwin" {
				continue
			}
			check := func(fine bool) {
				t.Helper()
				if msg, err := exec.Command("codesign", "--verify", "--strict", "-vvvv", folder).CombinedOutput(); (err == nil) != fine {
					t.Errorf("%s, %s: macOS says: %s", arch, a.Title, msg)
				}
			}
			check(true)
			os.WriteFile(filepath.Join(folder, "Contents", "MacOS", "shop"), signed, 0o755)
			check(true)
			info := filepath.Join(folder, "Contents", "Info.plist")
			was, _ := os.ReadFile(info)
			os.WriteFile(info, append(was, '\n'), 0o644)
			check(false) // so the signature does cover the folder
		}
	}
}
