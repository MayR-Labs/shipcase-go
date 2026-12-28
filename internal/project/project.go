// Package project builds a web app and collects the files it needs to run. Each
// framework says how in a file of its own.
package project

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"github.com/MayR-Labs/shipcase-go/internal/envfile"
	"github.com/MayR-Labs/shipcase-go/internal/files"
)

// Framework is something that apps are made with
type Framework struct {
	ID, Label string
	Server    bool // needs Node when it runs
	Bytecode  bool // its server code can be compiled

	packages []string // the project depends on one of these
	command  []string // builds the app, if the project has no script for it
	env      []string // set during the build
	output   string   // folder that the build makes, which is cleared first
	collect  func(*Project, Options) (*Output, error)
}

// Frameworks are all that can be packed. The first that fits is used, and Vite
// is last because others use it too.
var Frameworks = []*Framework{nextjs, nuxt, vite}

// These have a server or a build of their own. Most use Vite, and packing them as
// if they were only that would give an app that doesn't work.
var notYet = map[string]string{
	"@sveltejs/kit": "SvelteKit", "astro": "Astro", "@remix-run/dev": "Remix", "@react-router/dev": "React Router as a framework",
	"@tanstack/react-start": "TanStack Start", "@solidjs/start": "SolidStart", "@angular/core": "Angular", "gatsby": "Gatsby",
}

// Names lists the frameworks
func Names() []string {
	var out []string
	for _, f := range Frameworks {
		out = append(out, f.ID)
	}
	return out
}

func find(id string) *Framework {
	if name, ok := map[string]string{"next": "nextjs", "react": "vite"}[id]; ok {
		id = name
	}
	for _, f := range Frameworks {
		if id == f.ID {
			return f
		}
	}
	return nil
}

// Project is a web app on disk
type Project struct {
	Dir       string
	Name      string // from package.json, made safe for a file name
	Version   string
	Framework *Framework
	Uses      string // the framework and its version, for people
	NodeMin   string // oldest Node that this version runs on
	script    bool   // whether package.json has a build script
}

var unsafe = regexp.MustCompile(`[^a-z0-9._-]+`)

// SafeName turns a package name into one for files and folders
func SafeName(s string) string {
	s = strings.ToLower(s)
	return strings.Trim(unsafe.ReplaceAllString(s[strings.LastIndex(s, "/")+1:], "-"), "-._")
}

// Detect reads the project in dir. framework is empty to find out which it is.
func Detect(dir, framework string) (*Project, error) {
	var pkg struct {
		Name, Version                 string
		Scripts                       map[string]string
		Dependencies, DevDependencies map[string]string
	}
	if err := readJSON(filepath.Join(dir, "package.json"), &pkg); err != nil {
		return nil, fmt.Errorf("%s is not a web project: %w", dir, err)
	}
	uses := func(name string) bool { return pkg.Dependencies[name] != "" || pkg.DevDependencies[name] != "" }
	p := &Project{Dir: dir, Name: SafeName(pkg.Name), Version: pkg.Version, script: pkg.Scripts["build"] != ""}
	if framework != "" {
		if p.Framework = find(framework); p.Framework == nil {
			return nil, fmt.Errorf("%q can't be packed yet. Use one of: %s", framework, strings.Join(Names(), ", "))
		}
	}
	for _, f := range Frameworks {
		if p.Framework == nil && slices.ContainsFunc(f.packages, uses) {
			if f == vite {
				for name, label := range notYet {
					if uses(name) {
						return nil, fmt.Errorf("this app is made with %s, which can't be packed yet. If its build makes only static files, use --framework vite", label)
					}
				}
			}
			p.Framework = f
		}
	}
	if p.Framework == nil {
		return nil, fmt.Errorf("no framework was found in %s. Choose one with --framework: %s", filepath.Join(dir, "package.json"), strings.Join(Names(), ", "))
	}
	var found struct {
		Version string
		Engines struct{ Node string }
	}
	for _, name := range p.Framework.packages {
		if (uses(name) || framework != "") && installed(dir, name, &found) {
			break
		}
	}
	if found.Version == "" {
		return nil, fmt.Errorf("%s is not installed in %s. Install the project's packages first", p.Framework.Label, dir)
	}
	p.Uses = p.Framework.Label + " " + found.Version
	if p.Framework == vite {
		p.Uses = viteLabel(uses) + " " + p.Uses
	}
	if p.Name == "" {
		p.Name = SafeName(filepath.Base(dir))
	}
	if p.Version == "" {
		p.Version = "0.0.0"
	}
	if p.Framework.Server {
		p.NodeMin = regexp.MustCompile(`\d+(\.\d+)*`).FindString(found.Engines.Node)
	}
	return p, nil
}

// installed reads the package.json of a package. A monorepo can have it further up.
func installed(dir, name string, into any) bool {
	for d := dir; ; d = filepath.Dir(d) {
		if readJSON(filepath.Join(d, "node_modules", filepath.FromSlash(name), "package.json"), into) == nil {
			return true
		}
		if d == filepath.Dir(d) {
			return false
		}
	}
}

func readJSON(file string, into any) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, into)
}

// buildCommand is how the project builds itself
func (p *Project) buildCommand() []string {
	if !p.script {
		return append([]string{"npx", "--no-install"}, p.Framework.command...)
	}
	name, _ := p.Manager()
	return []string{name, "run", "build"}
}

// Manager is the project's package manager, and the folder that has its lock
// file. In a monorepo that is further up. Without one it is npm, and no folder.
func (p *Project) Manager() (name, dir string) {
	for d := p.Dir; ; d = filepath.Dir(d) {
		for _, l := range [][2]string{{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"}, {"package-lock.json", "npm"}} {
			if _, err := os.Stat(filepath.Join(d, l[0])); err == nil {
				return l[1], d
			}
		}
		if d == filepath.Dir(d) {
			return "npm", ""
		}
	}
}

// BuildsWith is the command that builds the project if no other is chosen
func (p *Project) BuildsWith() string { return strings.Join(p.buildCommand(), " ") }

// Build runs the project's build, or the command given
func (p *Project) Build(ctx context.Context, command string, out io.Writer) error {
	args := p.buildCommand()
	if command != "" {
		args = []string{"sh", "-c", command}
		if runtime.GOOS == "windows" {
			args = []string{"cmd", "/c", command}
		}
	}
	// An earlier build must not be packed if this one makes no server
	if p.Framework.output != "" {
		if err := os.RemoveAll(filepath.Join(p.Dir, filepath.FromSlash(p.Framework.output))); err != nil {
			return err
		}
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = p.Dir, out, out
	cmd.Env = append(os.Environ(), p.Framework.env...)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("the build failed (%s): %w", strings.Join(args, " "), err)
	}
	return nil
}

// Options change what is packed
type Options struct {
	Include, Exclude, Persist []string
	Dist                      string // folder of a static build, if it is not the usual one
	Out                       string // where packed apps go, which is never packed itself
}

// Output is a built app, ready to be packed
type Output struct {
	Files  files.Set
	Root   string         // the app's folder in Files, where it runs
	Server string         // the script to run, from bundle.AppDir. Empty if there is none
	Static *bundle.Static // set if there is no server, only files for the browser
	Extra  []string       // files from the project that the framework decided to add
	Leaks  []string       // secrets of the project that were found in Files, and where
}

// Collect gathers everything the built app needs
func (p *Project) Collect(o Options) (*Output, error) {
	out, err := p.Framework.collect(p, o)
	if err != nil {
		return nil, err
	}
	s := out.Files
	for _, name := range o.Include {
		if err := add(s, filepath.Join(p.Dir, filepath.FromSlash(name)), path.Join(out.Root, name)); err != nil {
			return nil, err
		}
	}
	drop := append(slices.Clone(o.Exclude), o.Persist...)
	if packed, err := filepath.Rel(p.Dir, o.Out); err == nil && filepath.IsLocal(packed) && packed != "." {
		drop = append(drop, filepath.ToSlash(packed))
	}
	for _, name := range drop {
		s.Remove(path.Join(out.Root, name))
	}
	start := path.Join(bundle.AppDir, out.Server)
	if out.Static != nil {
		start = path.Join(out.Root, "index.html")
	}
	if _, ok := s[start]; !ok {
		return nil, fmt.Errorf("%s can't be left out", path.Base(start))
	}
	if out.Leaks, err = p.leaks(s); err != nil {
		return nil, err
	}
	if p.Framework == nextjs && out.Static == nil {
		out.Extra = extra(s, out.Root)
	}
	return out, nil
}

// static collects a folder with only files for the browser
func static(dir, fallback string) (*Output, error) {
	s := files.Set{}
	if err := s.AddDir(dir, bundle.AppDir); err != nil {
		return nil, err
	}
	for name := range s {
		if path.Ext(name) == ".map" || path.Base(name) == ".DS_Store" {
			delete(s, name)
		}
	}
	if _, ok := s[path.Join(bundle.AppDir, fallback)]; !ok {
		fallback = ""
	}
	return &Output{Files: s, Root: bundle.AppDir, Static: &bundle.Static{Fallback: fallback}}, nil
}

func add(s files.Set, from, to string) error {
	info, err := os.Stat(from)
	if err != nil {
		return fmt.Errorf("include: %w", err)
	}
	if info.IsDir() {
		return s.AddDir(from, to)
	}
	s[to] = files.File{Path: from, Exec: info.Mode()&0o100 != 0}
	return nil
}

var secret = regexp.MustCompile(`(?i)secret|token|password|passwd|private|credential|(^|_)(key|dsn|auth|salt|pwd|pass)(_|$)|(database|db|redis|mongo\w*|postgres\w*|mysql|smtp)_(url|uri)`)

// Frameworks put settings with these names in the browser on purpose
var public = regexp.MustCompile(`^(NEXT_PUBLIC|NUXT_PUBLIC|VITE|REACT_APP)_`)

// LooksSecret tells whether a setting seems to be one that nobody else should see
func LooksSecret(name, value string) bool {
	// An address is only a secret if it has a password in it
	address := strings.Contains(value, "://") || strings.HasPrefix(value, "file:")
	return value != "" && secret.MatchString(name) && !public.MatchString(name) && (!address || strings.Contains(value, "@"))
}

// leaks looks for the values of the project's secrets in what is packed. A
// page that was built with one would carry it to every client.
func (p *Project) leaks(s files.Set) ([]string, error) {
	values := map[string]string{}
	for _, name := range []string{".env", ".env.production", ".env.local", ".env.production.local"} {
		env, err := envfile.Read(filepath.Join(p.Dir, name))
		if err != nil {
			continue // Next.js could read it, so a mistake here is not worth stopping for
		}
		for k, v := range env {
			if len(v) >= 8 && LooksSecret(k, v) {
				values[k] = v
			}
		}
	}
	if len(values) == 0 {
		return nil, nil
	}
	where := map[string][]string{}
	for _, name := range s.Names() {
		if s[name].Link != "" || strings.Contains(name, "/node_modules/") {
			continue
		}
		b, err := s[name].Read()
		if err != nil {
			return nil, err
		}
		for k, v := range values {
			if bytes.Contains(b, []byte(v)) {
				where[k] = append(where[k], strings.TrimPrefix(name, bundle.AppDir+"/"))
			}
		}
	}
	var out []string
	for k, names := range where {
		line := k + " in " + names[0]
		if len(names) > 1 {
			line += fmt.Sprintf(" and %d more", len(names)-1)
		}
		out = append(out, line)
	}
	slices.Sort(out)
	return out, nil
}
