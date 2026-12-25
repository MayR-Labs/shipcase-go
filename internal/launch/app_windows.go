package launch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// On Windows the app is a program in the person's own folder, a shortcut in the
// Start menu, and an entry in the list of installed apps. None of it needs an
// administrator.

func inApp(string) bool { return false } // the shortcut says what to do, so nobody has to guess

func programIn(_ *bundle.Bundle, at string) string { return at }

func place(*bundle.Bundle, string) string { return "the Start menu" }

func appPath(b *bundle.Bundle) (string, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	return filepath.Join(dir, "Programs", b.Name, b.Name+".exe"), err
}

func shortcut(b *bundle.Bundle) (string, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Programs, 0)
	return filepath.Join(dir, title(b)+".lnk"), err
}

func listEntry(b *bundle.Bundle) string {
	return `Software\Microsoft\Windows\CurrentVersion\Uninstall\` + b.Install.ID
}

// PowerShell makes the shortcut. The values come from the environment, so none of
// them can be taken for a command.
const makeShortcut = `$ErrorActionPreference = 'Stop'
$s = (New-Object -ComObject WScript.Shell).CreateShortcut($env:SHIPCASE_LINK)
$s.TargetPath = $env:SHIPCASE_TARGET
$s.Arguments = 'run --log'
$s.WorkingDirectory = Split-Path $env:SHIPCASE_TARGET
$s.WindowStyle = 7
if ($env:SHIPCASE_ICON) { $s.IconLocation = $env:SHIPCASE_ICON }
$s.Save()`

func makeApp(b *bundle.Bundle, exe, at string) error {
	link, err := shortcut(b)
	if err != nil {
		return err
	}
	if _, err := os.Stat(at); err == nil && !isOurs(at, b.Name) {
		return fmt.Errorf("%s is another program, so it was left alone", at)
	}
	if k, err := registry.OpenKey(registry.CURRENT_USER, listEntry(b), registry.QUERY_VALUE); err == nil {
		k.Close()
	} else if _, err := os.Stat(link); err == nil {
		return fmt.Errorf("the Start menu has another app at %s. Move it away first", link)
	}
	if err := copyProgram(exe, at); err != nil {
		return err
	}
	icon := ""
	if b.Install.Icon != nil {
		icon = filepath.Join(filepath.Dir(at), "icon.ico")
		if err := os.WriteFile(icon, b.Install.Icon, 0o644); err != nil {
			return err
		}
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, listEntry(b), registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	shown := icon
	if shown == "" {
		shown = at
	}
	for name, value := range map[string]string{
		"DisplayName": title(b), "DisplayVersion": b.Version, "DisplayIcon": shown, "InstallLocation": filepath.Dir(at),
		"UninstallString": `"` + at + `" app --remove`,
	} {
		if err := k.SetStringValue(name, value); err != nil {
			return err
		}
	}
	if err := errors.Join(k.SetDWordValue("NoModify", 1), k.SetDWordValue("NoRepair", 1)); err != nil {
		return err
	}
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", makeShortcut)
	cmd.Env = append(os.Environ(), "SHIPCASE_LINK="+link, "SHIPCASE_TARGET="+at, "SHIPCASE_ICON="+icon)
	noConsole(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("the shortcut in the Start menu could not be made: %w\n%s", err, out)
	}
	return nil
}

func openApp(b *bundle.Bundle, _ string) error {
	link, err := shortcut(b)
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(link)
	if err != nil {
		return err
	}
	if err := windows.ShellExecute(0, nil, file, nil, nil, windows.SW_SHOWMINNOACTIVE); err != nil {
		return fmt.Errorf("%s could not be opened: %w", link, err)
	}
	return nil
}

// removeSoon tries again for a few seconds, because Windows keeps a program's
// file and folder in use until a moment after the program has ended
func removeSoon(name string) error {
	for tries := 0; ; tries++ {
		err := os.Remove(name)
		inUse := errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION)
		if !inUse || tries == 25 {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func deleteApp(b *bundle.Bundle, at string) error {
	if !isOurs(at, b.Name) {
		return fmt.Errorf("%s is another program, so it was left alone", at)
	}
	link, err := shortcut(b)
	if err != nil {
		return err
	}
	if err := os.Remove(link); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, listEntry(b)); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	dir := filepath.Dir(at)
	os.Remove(filepath.Join(dir, "icon.ico")) // there may be none
	if exe, err := os.Executable(); err != nil || !strings.EqualFold(exe, at) {
		return errors.Join(removeSoon(at), removeSoon(dir))
	}
	// Windows doesn't let a program delete itself, so another one does it after
	cmd := exec.Command("cmd")
	noConsole(cmd)
	cmd.Dir = os.TempDir()
	cmd.Env = append(os.Environ(), "SHIPCASE_AT="+at, "SHIPCASE_DIR="+dir)
	cmd.SysProcAttr.CmdLine = `cmd /d /v:on /c "ping -n 3 127.0.0.1 >nul & del /q "!SHIPCASE_AT!" & rmdir "!SHIPCASE_DIR!""`
	return cmd.Start()
}
