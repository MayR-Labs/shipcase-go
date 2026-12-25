package launch

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
)

func TestMakeApp(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	open := func(version string) (*bundle.Bundle, string) {
		exe := pack(t, version)
		b, err := bundle.Open(exe)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { b.Close() })
		b.Title, b.Install = "Ada & Co", &bundle.Install{ID: "com.example.ada", Icon: []byte("icns")}
		return b, exe
	}
	b, exe := open("1")
	at, err := appPath(b)
	if want := filepath.Join(home, "Applications", "Ada & Co.app"); err != nil || at != want {
		t.Fatalf("it goes in %s, %v", at, err)
	}
	// Somebody else's app with the same name
	other := filepath.Join(at, "Contents", "Info.plist")
	os.MkdirAll(filepath.Dir(other), 0o755)
	os.WriteFile(other, []byte("<string>com.example.other</string>"), 0o600)
	if err := makeApp(b, exe, at); err == nil || !strings.Contains(err.Error(), "another app") {
		t.Errorf("it replaced another app: %v", err)
	}
	if err := deleteApp(b, at); err == nil {
		t.Error("it deleted another app")
	}
	os.RemoveAll(at)

	for _, version := range []string{"1", "2"} { // and an update
		b, exe := open(version)
		if err := makeApp(b, exe, at); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("codesign", "--verify", "--strict", at).CombinedOutput(); err != nil {
			t.Errorf("the signature is wrong: %s", out)
		}
		made, err := bundle.Open(programIn(b, at)) // signing again must leave the app in it
		if err != nil {
			t.Fatal(err)
		}
		if made.ID() != b.ID() || made.Version != version {
			t.Errorf("it has version %s", made.Version)
		}
		made.Close()
	}
	if left, _ := os.ReadDir(filepath.Dir(at)); len(left) != 1 {
		t.Errorf("it left something behind: %v", left)
	}
	if err := deleteApp(b, at); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(at); err == nil {
		t.Error("the app is still there")
	}
}
