// Package native makes sure that compiled code in an app's packages is for
// the target. Packages such as sharp only install the part for the computer
// that builds the app, so the part for the target comes from npm.
package native

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MayR-Labs/shipcase-go/internal/files"
	"github.com/MayR-Labs/shipcase-go/internal/target"
)

// Adapter changes the packages of an app to suit a target
type Adapter struct {
	Cache  string   // where downloads are kept
	Ignore []string // packages to leave as they are
}

// a package in an app. One without a package.json is just a folder.
type pack struct {
	dir, name, version string
	works              bool            // has compiled code for the target
	has                []target.Target // what its compiled code is for
}

type manifest struct {
	Name                 string            `json:"name"`
	Version              string            `json:"version"`
	Dependencies         map[string]string `json:"dependencies"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
	OS                   []string          `json:"os"`
	CPU                  []string          `json:"cpu"`
	Libc                 []string          `json:"libc"`
	Dist                 struct{ Tarball, Integrity string }
}

// Adapt changes the files so that all compiled code is for the target. It
// returns what it added.
func (a *Adapter) Adapt(ctx context.Context, s files.Set, t target.Target) (added []string, err error) {
	packs, err := scan(s, t)
	if err != nil {
		return nil, err
	}
	var stuck []string
	for _, p := range packs {
		if p.works || slices.Contains(a.Ignore, p.name) {
			continue
		}
		names, err := a.replace(ctx, s, p, t)
		if err != nil {
			return nil, err
		}
		if names == nil {
			stuck = append(stuck, describe(p))
			continue
		}
		for _, n := range names {
			if !slices.Contains(added, n) {
				added = append(added, n)
			}
		}
	}
	if stuck != nil {
		return nil, fmt.Errorf(`this app has compiled code that is not for %s, and npm has no version of it that is:
  %s
Pack on that system instead. GitHub can do that for you: shipcase ci:setup --each-system. If the app never uses it there, add the name to "ignoreNative" in shipcase.json`, t, strings.Join(stuck, "\n  "))
	}
	if added != nil {
		dropDeadLinks(s)
	}
	slices.Sort(added)
	return added, nil
}

func describe(p pack) string {
	var for_ []string
	for _, t := range p.has {
		for_ = append(for_, t.String())
	}
	s := p.name
	if p.version != "" {
		s += " " + p.version
	}
	s += " (for " + strings.Join(for_, ", ") + ")"
	if strings.Contains(p.name, "prisma") || strings.Contains(p.dir, "prisma") {
		s += `. Prisma can make it: add the target to "binaryTargets" in schema.prisma`
	}
	return s
}

// scan finds the packages that have compiled code
func scan(s files.Set, t target.Target) ([]pack, error) {
	found := map[string]*pack{}
	for _, name := range s.Names() {
		f := s[name]
		if f.Link != "" || !mayBeCompiled(name, f.Exec) {
			continue
		}
		head, err := readHead(f)
		if err != nil {
			return nil, err
		}
		is := target.OfBinary(head)
		if is == nil {
			continue
		}
		dir := packageDir(name)
		p := found[dir]
		if p == nil {
			p = &pack{dir: dir, name: strings.TrimPrefix(dir, "app/")}
			if m := readManifest(s, dir); m != nil && strings.Contains(dir, "node_modules/") {
				p.name, p.version = m.Name, m.Version
			}
			found[dir] = p
		}
		for _, one := range is {
			p.works = p.works || one == t
			if !slices.Contains(p.has, one) {
				p.has = append(p.has, one)
			}
		}
	}
	var out []pack
	for _, p := range found {
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b pack) int { return strings.Compare(a.dir, b.dir) })
	return out, nil
}

func mayBeCompiled(name string, exec bool) bool {
	switch path.Ext(name) {
	case ".node", ".dylib", ".so", ".dll", ".exe":
		return true
	}
	return exec || strings.Contains(path.Base(name), ".so.")
}

func readHead(f files.File) ([]byte, error) {
	if f.Path == "" {
		return f.Data, nil
	}
	r, err := os.Open(f.Path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, 4096))
}

// packageDir is the folder of the package that a file is in
func packageDir(name string) string {
	i := strings.LastIndex(name, "node_modules/")
	if i < 0 {
		return path.Dir(name)
	}
	i += len("node_modules/")
	parts := strings.SplitN(name[i:], "/", 3)
	if strings.HasPrefix(name[i:], "@") && len(parts) > 2 {
		return name[:i] + parts[0] + "/" + parts[1]
	}
	return name[:i] + parts[0]
}

func readManifest(s files.Set, dir string) *manifest {
	f, ok := s[dir+"/package.json"]
	if !ok {
		return nil
	}
	b, err := f.Read()
	m := &manifest{}
	if err != nil || json.Unmarshal(b, m) != nil {
		return nil
	}
	return m
}

// replace gets what a package needs on the target. It returns nil if there is
// nothing to be found.
func (a *Adapter) replace(ctx context.Context, s files.Set, p pack, t target.Target) ([]string, error) {
	if p.version == "" {
		return nil, nil
	}
	// Most packages have one more package for each system, and list them all
	var added []string
	for _, name := range s.Names() {
		dir, ok := strings.CutSuffix(name, "/package.json")
		if !ok || packageDir(name) != dir {
			continue
		}
		parent := readManifest(s, dir)
		if parent == nil || parent.OptionalDependencies[p.name] == "" {
			continue
		}
		modules := strings.TrimSuffix(dir, "/"+parent.Name)
		names, err := a.addFor(ctx, s, modules, parent.OptionalDependencies, t)
		if err != nil {
			return nil, err
		}
		added = append(added, names...)
	}
	if added != nil {
		s.Remove(p.dir)
		return added, nil
	}
	// Others have the code for every system in one package, and Next.js only
	// took the file that this computer uses
	dir, _, err := a.fetch(ctx, p.name, p.version)
	if err != nil {
		return nil, nil // such as a package that is not on npm
	}
	all := files.Set{}
	if err := all.AddDir(dir, p.dir); err != nil {
		return nil, err
	}
	for name, f := range all {
		if !mayBeCompiled(name, f.Exec) {
			continue
		}
		head, err := readHead(f)
		if err != nil {
			return nil, err
		}
		if slices.Contains(target.OfBinary(head), t) {
			s[name] = f
			added = []string{p.name + " " + p.version}
		}
	}
	return added, nil
}

// addFor adds the packages in a list that are for the target
func (a *Adapter) addFor(ctx context.Context, s files.Set, modules string, list map[string]string, t target.Target) ([]string, error) {
	var added []string
	for name, version := range list {
		if !named(name, t) {
			continue
		}
		version = strings.TrimLeft(version, "^~=v ")
		dir, m, err := a.fetch(ctx, name, version)
		if err != nil {
			return nil, err
		}
		if !m.suits(t) {
			continue
		}
		at := path.Join(modules, name)
		if _, ok := s[at+"/package.json"]; !ok {
			s.Remove(at) // a link, or the part of it that was there
			if err := s.AddDir(dir, at); err != nil {
				return nil, err
			}
			more, err := a.addFor(ctx, s, modules, m.OptionalDependencies, t)
			if err != nil {
				return nil, err
			}
			added = append(added, more...)
		}
		added = append(added, name+" "+version)
	}
	return added, nil
}

// named tells from its name whether a package may be for the target, so that
// npm is only asked about those
func named(name string, t target.Target) bool {
	name = strings.ToLower(name)
	system := strings.Contains(name, t.NodeOS()) || strings.Contains(name, t.OS)
	arch := strings.Contains(name, t.NodeArch()) || strings.Contains(name, t.Arch) ||
		t.Arch == "amd64" && strings.Contains(name, "x86_64") || strings.Contains(name, "universal")
	return system && arch && !strings.Contains(name, "musl") // Node itself needs glibc
}

func (m *manifest) suits(t target.Target) bool {
	in := func(list []string, v string) bool { return len(list) == 0 || slices.Contains(list, v) }
	return in(m.OS, t.NodeOS()) && in(m.CPU, t.NodeArch()) && in(m.Libc, "glibc")
}

func dropDeadLinks(s files.Set) {
	dirs := map[string]bool{}
	for name := range s {
		for d := path.Dir(name); d != "." && !dirs[d]; d = path.Dir(d) {
			dirs[d] = true
		}
	}
	for name, f := range s {
		if f.Link != "" && !dirs[s.Resolve(path.Join(path.Dir(name), f.Link))] {
			delete(s, name)
		}
	}
}

func (a *Adapter) dir(name, version string) string {
	return filepath.Join(a.Cache, "npm", strings.ReplaceAll(name, "/", "+")+"@"+version)
}
