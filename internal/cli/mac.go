package cli

import (
	"cmp"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/electron"
	"github.com/MayR-Labs/shipcase-go/internal/files"
	"github.com/MayR-Labs/shipcase-go/internal/macapp"
	"github.com/MayR-Labs/shipcase-go/internal/target"
	"github.com/MayR-Labs/shipcase-go/internal/window"
)

// prepareMac decides whether Macs get a .app, and what is in it. Without a
// window they don't: nothing would show that it runs, and nothing could stop it.
func (p *packer) prepareMac(targets []target.Target) error {
	if p.Window == config.NoWindow {
		if p.Set["mac"] && p.Mac.App {
			p.say(`Macs get a plain program and no .app, because "window" is %q.`, p.Window)
		}
		return nil
	}
	if !p.Mac.App || !slices.ContainsFunc(targets, func(t target.Target) bool { return t.OS == "darwin" }) {
		return nil
	}
	setting, title := "mac.title", p.Mac.Title
	if title == "" {
		setting, title = "electron.title", p.usedElectron().Title
	}
	if err := config.CheckTitle(setting, title); err != nil {
		return err
	}
	a := &macapp.App{
		Program: p.Name, Title: cmp.Or(title, p.Name), Version: p.Version, Hidden: true,
		ID: cmp.Or(p.Mac.ID, "shipcase."+strings.ReplaceAll(p.Name, "_", "-")),
	}
	setting, icon := "mac.icon", p.Mac.Icon
	if icon == "" {
		setting, icon = "electron.icon", p.usedElectron().Icon
	}
	if icon != "" {
		file := filepath.Join(p.dir, filepath.FromSlash(icon))
		if err := electron.CheckIcon(setting, file); err != nil {
			return err
		}
		var err error
		if a.Icon, err = macapp.Icon(file); err != nil {
			return err
		}
	}
	p.mac = a
	return nil
}

// usedElectron is the electron section, which says nothing for a web view
func (p *packer) usedElectron() config.ElectronOptions {
	if p.Window != config.Electron {
		return config.ElectronOptions{}
	}
	return p.Electron
}

func (p *packer) forMac(t target.Target) bool { return p.mac != nil && t.OS == "darwin" }

// addMacWindow puts the window in a .app too, inside the packed files. That
// one is in the Dock while the app runs, so it has the name and the icon.
func (p *packer) addMacWindow(set files.Set, program []byte) (string, error) {
	a := *p.mac
	a.Hidden, a.ID = false, p.mac.ID+".window"
	a.Resources = map[string][]byte{window.OpensFile: []byte(p.mac.ID)}
	list, seal := a.Files()
	signed, err := bundle.SignMac(program, seal)
	if err != nil {
		return "", err
	}
	folder := path.Join(bundle.WindowDir, p.Name+".app")
	for name, b := range list {
		set[path.Join(folder, name)] = files.File{Data: b}
	}
	at := path.Join(folder, a.ProgramPath())
	set[at] = files.File{Data: signed, Exec: true}
	return at, nil
}

func (p *packer) zipMac(file, program string) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := p.mac.Zip(f, p.mac.Title+".app", program); err != nil {
		return err
	}
	return f.Close()
}
