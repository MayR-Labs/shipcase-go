package cli

import (
	"cmp"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/files"
	"github.com/MayR-Labs/shipcase-go/internal/macapp"
	"github.com/MayR-Labs/shipcase-go/internal/target"
	"github.com/MayR-Labs/shipcase-go/internal/window"
)

// prepareMac decides whether Macs get an app, and what is in it. Without a
// window they don't: nothing would show that it runs, and nothing could stop it.
func (p *packer) prepareMac(targets []target.Target) error {
	if p.Window == config.NoWindow {
		if p.Set["mac.output"] && p.Mac.Output != config.Executable {
			p.say(`Macs get a plain program and no .app, because "window" is %q.`, p.Window)
		}
		return nil
	}
	if p.Mac.Output == config.Executable || !slices.ContainsFunc(targets, func(t target.Target) bool { return t.OS == "darwin" }) {
		return nil
	}
	a := &macapp.App{
		Program: p.Name, Title: cmp.Or(p.Title, p.Name), Version: p.Version, Hidden: true,
		ID: cmp.Or(p.Mac.ID, "shipcase."+strings.NewReplacer("_", "-").Replace(p.Name)),
	}
	if p.Icon != "" {
		var err error
		if a.Icon, err = macapp.Icon(p.icon()); err != nil {
			return err
		}
	}
	p.mac = a
	return nil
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
