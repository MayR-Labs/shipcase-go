package bundle

import (
	"bytes"
	"errors"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

const program = `package main

import "fmt"

func main() { fmt.Println("hello") }
`

func build(t *testing.T, goos, arch string) []byte {
	t.Helper()
	dir := t.TempDir()
	src, out := filepath.Join(dir, "main.go"), filepath.Join(dir, "out")
	if err := os.WriteFile(src, []byte(program), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "build", "-ldflags=-s -w", "-o", out, src)
	cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+arch, "CGO_ENABLED=0")
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, msg)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestWriteAndOpen(t *testing.T) {
	r := rand.NewChaCha8([32]byte{})
	for _, sys := range [][2]string{{"linux", "amd64"}, {"windows", "amd64"}, {"darwin", "amd64"}, {"darwin", "arm64"}} {
		t.Run(sys[0]+"-"+sys[1], func(t *testing.T) {
			launcher := build(t, sys[0], sys[1])
			for _, size := range []int{0, 1, 4095, 3_000_001} {
				payload := make([]byte, size)
				r.Read(payload)
				path := filepath.Join(t.TempDir(), "app.exe") // Windows only runs it with that name
				m := &Manifest{Name: "shop", Port: 3000, Env: map[string]string{"A": "ü"}}
				if err := Write(path, launcher, m, bytes.NewReader(payload), nil); err != nil {
					t.Fatal(err)
				}
				b, err := Open(path)
				if err != nil {
					t.Fatal(err)
				}
				got, err := io.ReadAll(b.Payload())
				b.Close()
				if err != nil || !bytes.Equal(got, payload) || b.Name != "shop" || b.Env["A"] != "ü" {
					t.Fatalf("read back %d bytes of %d, %+v, %v", len(got), size, b.Manifest, err)
				}
				if runtime.GOOS == "darwin" && sys[0] == "darwin" {
					if msg, err := exec.Command("codesign", "--verify", "--strict", "-vvvv", path).CombinedOutput(); err != nil {
						t.Errorf("macOS refuses the signature: %s", msg)
					}
				}
				if sys == [2]string{runtime.GOOS, runtime.GOARCH} {
					if out, err := exec.Command(path).CombinedOutput(); string(out) != "hello\n" {
						t.Errorf("the packed program printed %q, %v", out, err)
					}
				}
			}
		})
	}
}

func TestNoApp(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(exe); !errors.Is(err, ErrNone) {
		t.Errorf("got %v", err)
	}
}
