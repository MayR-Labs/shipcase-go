package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"github.com/MayR-Labs/shipcase-go/internal/bytecode"
	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/electron"
	"github.com/MayR-Labs/shipcase-go/internal/envfile"
	"github.com/MayR-Labs/shipcase-go/internal/files"
	"github.com/MayR-Labs/shipcase-go/internal/macapp"
	"github.com/MayR-Labs/shipcase-go/internal/native"
	"github.com/MayR-Labs/shipcase-go/internal/noderuntime"
	"github.com/MayR-Labs/shipcase-go/internal/project"
	"github.com/MayR-Labs/shipcase-go/internal/semver"
	"github.com/MayR-Labs/shipcase-go/internal/stubs"
	"github.com/MayR-Labs/shipcase-go/internal/support"
	"github.com/MayR-Labs/shipcase-go/internal/target"
)

// packer makes the programs for one app
type packer struct {
	*config.Config
	dir       string
	skipBuild bool
	init      bool           // only choosing, for the project's file
	found     bool           // the project has a file with choices
	base      *config.Config // what is in that file, without the flags
	out, log  io.Writer

	ask                func(*questions) error // nil if nobody can answer
	pick               func(title string, choices ...string) (int, error)
	noNode, noBytecode bool   // the framework has no use for them
	again              string // the command that gives the same answers
	cache              string // folder for downloads
	node               string // version of Node to include
	nodeMin            string
	framework          string
	mac                *macapp.App // nil if Macs get a plain program
}

func (p *packer) say(format string, a ...any) { fmt.Fprintf(p.log, format+"\n", a...) }

type nodeResult struct {
	*noderuntime.Runtime
	err error
}

func (p *packer) run(ctx context.Context) error {
	began := time.Now()
	app, err := project.Detect(p.dir, p.Framework)
	if err != nil {
		return err
	}
	targets, err := p.decide(app)
	if err != nil {
		return err
	}
	env, err := p.settings()
	if err != nil {
		return err
	}
	p.Env = env
	if err := p.checkSigning(ctx, targets); err != nil {
		return err
	}
	launchers := map[target.Target][]byte{}
	for _, t := range targets {
		if launchers[t], err = stubs.Launcher(t); err != nil {
			return err
		}
	}
	if p.Name == "" {
		p.Name = app.Name
	} else if p.Name != project.SafeName(p.Name) {
		return fmt.Errorf("the name %q can only have small letters, numbers, dots and dashes", p.Name)
	}
	if p.Version == "" {
		p.Version = app.Version
	}
	if strings.ContainsAny(p.Version, "/\\: ") {
		return fmt.Errorf("the version %q can't be part of a file name", p.Version)
	}
	// Packed programs must not end up in the next one, so Collect is told
	// about the whole folder
	outs := filepath.Join(p.dir, "shipcase", "builds")
	if p.Out == "" {
		p.Out = filepath.Join(outs, began.Format("2006-01-02_150405"))
	} else {
		if !filepath.IsAbs(p.Out) {
			p.Out = filepath.Join(p.dir, p.Out)
		}
		outs = p.Out
	}
	p.nodeMin, p.framework = app.NodeMin, app.Framework.ID
	if p.Icon != "" { // find out now, not after a long build
		if err := electron.CheckIcon(p.icon()); err != nil {
			return err
		}
	}
	if err := p.prepareMac(targets); err != nil {
		return err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	p.cache = filepath.Join(cache, "shipcase")

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	runtimes, err := p.fetchNode(ctx, targets)
	if err != nil {
		return err
	}
	windows, err := p.fetchElectron(ctx, targets)
	if err != nil {
		return err
	}
	if p.Window != config.NoWindow && !p.IncludeNode {
		p.say("Node is not inside, so people have to install it before the app opens. --include-node puts it in.")
	}
	nodes := map[target.Target]*noderuntime.Runtime{}
	wait := func(t target.Target) error {
		if runtimes[t] == nil || nodes[t] != nil {
			return nil
		}
		r := <-runtimes[t]
		nodes[t] = r.Runtime
		return r.err
	}
	if p.Bytecode { // find out now, not after a long build
		for _, t := range targets {
			if err := wait(t); err != nil {
				return err
			}
			if !bytecode.CanRun(ctx, nodes[t].Node) {
				return fmt.Errorf("bytecode for %s has to be made on that kind of system. Run shipcase there, such as in GitHub Actions, or leave out --bytecode", t)
			}
		}
	}
	if !p.skipBuild {
		p.say("Building %s", p.Name)
		if err := app.Build(ctx, p.BuildCommand, p.log); err != nil {
			return err
		}
	}
	built, err := app.Collect(project.Options{Dist: p.Dist, Include: p.Include, Exclude: p.Exclude, Persist: p.Persist, Out: outs})
	if err != nil {
		return err
	}
	p.report(built)
	if built.Static != nil {
		runtimes, p.node, p.nodeMin = nil, "", "" // the program serves the files itself
	}
	if err := os.MkdirAll(p.Out, 0o755); err != nil {
		return err
	}
	defer os.Remove(p.Out) // which only works if nothing was packed
	if outs != p.Out {     // our own folder, so git can be told to leave it out
		if err := os.WriteFile(filepath.Join(outs, ".gitignore"), []byte("*\n"), 0o644); err != nil {
			return err
		}
	}
	var failed []error
	for _, t := range targets {
		err := wait(t)
		var file string
		if err == nil {
			file, err = p.pack(ctx, t, launchers[t], built, nodes[t], windows[t])
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil { // the others can still be packed
			failed = append(failed, fmt.Errorf("%s: %w", t, err))
			continue
		}
		fmt.Fprintln(p.out, file)
	}
	if failed != nil {
		return fmt.Errorf("packed %d of %d\n%w", len(targets)-len(failed), len(targets), errors.Join(failed...))
	}
	p.say("Done in %s", time.Since(began).Round(time.Second))
	return nil
}

// fetchNode starts getting Node for every target while the app builds
func (p *packer) fetchNode(ctx context.Context, targets []target.Target) (map[target.Target]chan nodeResult, error) {
	if !p.IncludeNode {
		return nil, nil
	}
	var err error
	if p.NodeVersion == "" {
		p.node, err = noderuntime.Local(ctx)
	} else {
		p.node, err = noderuntime.Resolve(ctx, p.NodeVersion)
	}
	if err != nil {
		return nil, err
	}
	if semver.Older(p.node, p.nodeMin) {
		return nil, fmt.Errorf("this app needs Node %s or newer, not %s", p.nodeMin, p.node)
	}
	out := map[target.Target]chan nodeResult{}
	for _, t := range targets {
		c := make(chan nodeResult, 1)
		out[t] = c
		go func() {
			r, err := noderuntime.Get(ctx, p.cache, p.node, t)
			c <- nodeResult{r, err}
		}()
	}
	return out, nil
}

// settings puts together the app's default settings: those in envFile, then
// those in env, which win
func (p *packer) settings() (map[string]string, error) {
	env := map[string]string{}
	if p.EnvFile != "" {
		file := p.EnvFile
		if !filepath.IsAbs(file) {
			file = filepath.Join(p.dir, file)
		}
		vars, err := envfile.Read(file)
		if err != nil {
			return nil, fmt.Errorf("envFile: %w", err)
		}
		var secrets []string
		for k, v := range vars {
			if _, ok := p.Env[k]; !ok && project.LooksSecret(k, v) {
				secrets = append(secrets, k)
			}
		}
		slices.Sort(secrets)
		p.say("Settings from %s: %s", p.EnvFile, strings.Join(slices.Sorted(maps.Keys(vars)), ", "))
		if secrets != nil {
			p.say("WARNING: these look like secrets. They are packed as plain text, so a client can read them: %s", strings.Join(secrets, ", "))
		}
		env = vars
	}
	maps.Copy(env, p.Env)
	// The launcher lets these two win over host and port, so its help has to
	// show them, and a mistake is better found here than by the client
	if v := env["HOST"]; v != "" {
		p.Host = v
	}
	if v := env["PORT"]; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 65535 {
			return nil, fmt.Errorf("PORT: %q is not a port. Use a number from 1 to 65535", v)
		}
		p.Port = n
	}
	return env, nil
}

// fileName names a packed program. It has no dots except in .exe, because
// macOS takes what follows the last one for a file type, and then can't open
// shop-1.2.3-darwin-x64.
func fileName(name, version string, t target.Target) string {
	return strings.ReplaceAll(name+"-"+version, ".", "_") + "-" + t.String() + t.Ext()
}

// fetchElectron starts getting Electron for every target while the app builds
func (p *packer) fetchElectron(ctx context.Context, targets []target.Target) (map[target.Target]func() (files.Set, error), error) {
	out := map[target.Target]func() (files.Set, error){}
	if p.Window != config.Electron {
		if p.Set["electron"] {
			p.say(`The settings in "electron" are not used, because "window" is %q.`, p.Window)
		}
		return out, nil
	}
	version, err := electron.Resolve(ctx, p.Electron.Version)
	if err != nil {
		return nil, err
	}
	p.say("Using Electron %s", version)
	for _, t := range targets {
		get := sync.OnceValues(func() (files.Set, error) { return electron.Get(ctx, p.cache, version, t) })
		go get()
		out[t] = get
	}
	return out, nil
}

func (p *packer) icon() string { return filepath.Join(p.dir, filepath.FromSlash(p.Icon)) }

// addWindow adds the program that shows the app, and returns where it is
func (p *packer) addWindow(set files.Set, t target.Target, electronFor func() (files.Set, error)) (string, error) {
	switch p.Window {
	case config.WebView:
		b, err := stubs.Window(t)
		if err != nil {
			return "", err
		}
		if p.forMac(t) {
			return p.addMacWindow(set, b)
		}
		at := path.Join(bundle.WindowDir, p.Name+t.Ext()) // the name that the Dock and the task list show
		set[at] = files.File{Data: b, Exec: true}
		return at, nil
	case config.Electron:
		got, err := electronFor()
		if err != nil {
			return "", err
		}
		a := electron.App{Name: p.Name, Title: p.Title}
		if p.Icon != "" {
			a.Icon = p.icon()
		}
		if p.forMac(t) {
			a.ID, a.Opens, a.Mac = p.mac.ID+".window", p.mac.ID, p.mac.Icon
		}
		return electron.Add(set, got, bundle.WindowDir, a, p.Electron, t)
	}
	return "", nil
}

// report tells what a person should look at before shipping
func (p *packer) report(o *project.Output) {
	if len(o.Extra) > 0 {
		p.say("\nThese files of the project are packed too, because the app may read them:")
		for i, name := range o.Extra {
			if i == 15 {
				p.say("  and %d more", len(o.Extra)-i)
				break
			}
			p.say("  %s", name)
		}
		p.say("If any should not be shipped, add it to \"exclude\" in %s", config.File)
	}
	if len(o.Leaks) > 0 {
		p.say("\nWARNING: secrets from this project's .env files are in the app, where a client can find them:")
		for _, l := range o.Leaks {
			p.say("  %s", l)
		}
	}
}

// pack writes the program for one target
func (p *packer) pack(ctx context.Context, t target.Target, launcher []byte, built *project.Output, node *noderuntime.Runtime, electronFor func() (files.Set, error)) (string, error) {
	set := maps.Clone(built.Files)
	added, err := (&native.Adapter{Cache: p.cache, Ignore: p.IgnoreNative}).Adapt(ctx, set, t)
	if err != nil {
		return "", err
	}
	if added != nil {
		p.say("Added for %s: %s", t, strings.Join(added, ", "))
	}
	if p.Bytecode {
		tmp, err := os.MkdirTemp("", "shipcase-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(tmp)
		n, err := bytecode.Compile(ctx, set, built.Root, node.Node, tmp)
		if err != nil {
			return "", err
		}
		p.say("Compiled %d server files for %s", n, t)
	}
	if built.Static == nil {
		set[bundle.Bootstrap] = files.File{Data: support.Bootstrap}
	}
	if node != nil {
		set[path.Join(bundle.NodeDir, "node"+t.Ext())] = files.File{Path: node.Node, Exec: true}
		set[path.Join(bundle.NodeDir, "LICENSE")] = files.File{Path: node.License}
	}
	set.Shorten()
	window, err := p.addWindow(set, t, electronFor)
	if err != nil {
		return "", err
	}
	if t.OS == "windows" {
		for name := range set {
			if len(name) > 180 {
				p.say("Windows may not find this file, because its path is long: %s", name)
			}
			if strings.ContainsAny(name, `<>:"|?*\`) {
				return "", fmt.Errorf("Windows can't have a file named %s", name)
			}
		}
	}
	payload, err := os.CreateTemp("", "shipcase-")
	if err != nil {
		return "", err
	}
	defer os.Remove(payload.Name())
	defer payload.Close()
	if err := set.Pack(payload); err != nil {
		return "", err
	}
	if _, err := payload.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	m := &bundle.Manifest{
		Name: p.Name, Title: p.Title, Version: p.Version, Target: t.String(), Framework: p.framework, Shipcase: version(),
		Server: built.Server, Dir: strings.TrimPrefix(strings.TrimPrefix(built.Root, bundle.AppDir), "/"), Static: built.Static, Bytecode: p.Bytecode, Node: p.node, NodeMin: p.nodeMin, Host: p.Host, Port: p.Port, Open: p.Open, Window: window,
		Env: p.Env, Persist: p.Persist,
	}
	file := filepath.Join(p.Out, fileName(p.Name, p.Version, t))
	part := file + ".part"
	defer os.Remove(part)
	var seal *bundle.Seal
	zipped := p.forMac(t) && p.Mac.Output == config.AppZip
	if m.Install, err = p.installer(t); err != nil {
		return "", err
	}
	if zipped {
		_, seal = p.mac.Files()
	}
	if err := bundle.Write(part, launcher, m, payload, seal); err != nil {
		return "", err
	}
	if t.OS == "darwin" {
		if part, err = p.finishMac(ctx, part, zipped); err != nil {
			return "", err
		}
		defer os.Remove(part)
	}
	if zipped {
		file += ".zip"
	}
	info, err := os.Stat(part)
	if err != nil {
		return "", err
	}
	p.say("Packed for %s, %d MB", t, info.Size()/1_000_000)
	return file, os.Rename(part, file)
}
