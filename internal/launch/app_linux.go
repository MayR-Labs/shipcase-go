package launch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"golang.org/x/sys/unix"
)

// On Linux the app is a program in the person's own folder, and an entry in the
// menu of the desktop, as freedesktop.org describes them

func inApp(string) bool { return false } // the menu says what to do, so nobody has to guess

func programIn(_ *bundle.Bundle, at string) string { return at }

func place(*bundle.Bundle, string) string { return "your applications menu" }

func appPath(b *bundle.Bundle) (string, error) {
	home, err := homeDir("", b.Name)
	return filepath.Join(home, "bin", b.Name), err
}

// menu returns the entry in the menu, and its icon
func menu(b *bundle.Bundle) (entry, icon string, err error) {
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", "", err
		}
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "applications", b.Install.ID+".desktop"), filepath.Join(data, "icons", "hicolor", "256x256", "apps", b.Install.ID+".png"), nil
}

func makeApp(b *bundle.Bundle, exe, at string) error {
	if _, err := os.Stat(at); err == nil && !isOurs(at, b.Name) {
		return fmt.Errorf("%s is another program, so it was left alone", at)
	}
	entry, icon, err := menu(b)
	if err != nil {
		return err
	}
	if err := copyProgram(exe, at); err != nil {
		return err
	}
	if err := errors.Join(os.MkdirAll(filepath.Dir(entry), 0o755), os.MkdirAll(filepath.Dir(icon), 0o755)); err != nil {
		return err
	}
	if b.Install.Icon != nil {
		if err := os.WriteFile(icon, b.Install.Icon, 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(entry, []byte(desktopEntry(b, at)), 0o644)
}

func desktopEntry(b *bundle.Bundle, at string) string {
	text := strings.NewReplacer(`\`, `\\`, "\n", " ").Replace
	// A program in quotes, where a few signs need a \ and that needs another
	program := `"` + strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`).Replace(at) + `"`
	icon := ""
	if b.Install.Icon != nil {
		icon = "Icon=" + b.Install.ID + "\n"
	}
	return "[Desktop Entry]\nType=Application\nName=" + text(title(b)) + "\nExec=" + program + " run --log\n" + icon + "Terminal=false\nCategories=Utility;\n"
}

func openApp(_ *bundle.Bundle, at string) error {
	cmd := exec.Command(at, "run", "--log")
	cmd.SysProcAttr = &unix.SysProcAttr{Setsid: true} // it goes on without this terminal
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func deleteApp(b *bundle.Bundle, at string) error {
	entry, icon, err := menu(b)
	if err != nil {
		return err
	}
	if !isOurs(at, b.Name) {
		return fmt.Errorf("%s is another program, so it was left alone", at)
	}
	os.Remove(icon) // there may be none
	if err := os.Remove(entry); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Remove(at)
}
