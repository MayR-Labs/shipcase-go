package launch

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"github.com/MayR-Labs/shipcase-go/internal/macapp"
)

func inApp(exe string) bool { return strings.HasSuffix(filepath.Dir(exe), ".app/Contents/MacOS") }

func programIn(b *bundle.Bundle, at string) string {
	return filepath.Join(at, "Contents", "MacOS", b.Name)
}

func place(_ *bundle.Bundle, at string) string { return filepath.Dir(at) }

// appPath is where the app is, or will be: the Applications folder of the
// person, which needs no password. They may have moved it to everyone's.
func appPath(b *bundle.Bundle) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	name := title(b) + ".app"
	mine, all := filepath.Join(home, "Applications", name), filepath.Join("/Applications", name)
	if !isOurApp(b, mine) && isOurApp(b, all) {
		return all, nil
	}
	return mine, nil
}

// isOurApp tells the app from another one with the same name
func isOurApp(b *bundle.Bundle, at string) bool {
	info, err := os.ReadFile(filepath.Join(at, "Contents", "Info.plist"))
	return err == nil && bytes.Contains(info, []byte("<string>"+macapp.Escape(b.Install.ID)+"</string>"))
}

// makeApp puts the app together beside its place and then swaps it in, so
// there is never half an app
func makeApp(b *bundle.Bundle, exe, at string) error {
	_, err := os.Lstat(at)
	had := err == nil
	if had && !isOurApp(b, at) {
		return fmt.Errorf("there is another app at %s. Move it away first", at)
	}
	parent := filepath.Dir(at)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	work, err := os.MkdirTemp(parent, ".shipcase-")
	if err != nil {
		return fmt.Errorf("the app can't be put in %s: %w", parent, err)
	}
	defer os.RemoveAll(work)
	made := filepath.Join(work, filepath.Base(at))
	a := macapp.App{Program: b.Name, Title: title(b), ID: b.Install.ID, Version: b.Version, Hidden: true, Icon: b.Install.Icon}
	list, _ := a.Files()
	for name, data := range list {
		file := filepath.Join(made, filepath.FromSlash(name))
		if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, data, 0o644)); err != nil {
			return err
		}
	}
	if err := copyProgram(exe, programIn(b, made)); err != nil {
		return err
	}
	// A signature without a name on it. It is free, every Mac can make it, and
	// Apple's own processors run nothing without one.
	if out, err := exec.Command("/usr/bin/codesign", "--force", "--sign", "-", "--identifier", b.Install.ID, made).CombinedOutput(); err != nil {
		return fmt.Errorf("the app could not be signed: %w\n%s", err, bytes.TrimSpace(out))
	}
	old := filepath.Join(work, "old")
	if had {
		if err := os.Rename(at, old); err != nil {
			return err
		}
	}
	if err := os.Rename(made, at); err != nil {
		if had {
			os.Rename(old, at)
		}
		return err
	}
	return nil
}

func openApp(_ *bundle.Bundle, at string) error {
	if out, err := exec.Command("/usr/bin/open", at).CombinedOutput(); err != nil {
		return fmt.Errorf("%s could not be opened: %w\n%s", at, err, bytes.TrimSpace(out))
	}
	return nil
}

func deleteApp(b *bundle.Bundle, at string) error {
	if !isOurApp(b, at) {
		return fmt.Errorf("%s is another app, so it was left alone", at)
	}
	return os.RemoveAll(at)
}
