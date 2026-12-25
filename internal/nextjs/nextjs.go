// Package nextjs builds a Next.js app and collects the files it needs to run
package nextjs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

// Project is a Next.js app on disk
type Project struct {
	Dir     string
	Name    string // from package.json, made safe for a file name
	Version string
	Next    string // version of Next.js
	NodeMin string // oldest Node that this Next.js runs on
	script  bool   // whether package.json has a build script
}

var unsafe = regexp.MustCompile(`[^a-z0-9._-]+`)

// SafeName turns a package name into one for files and folders
func SafeName(s string) string {
	s = strings.ToLower(s)
	return strings.Trim(unsafe.ReplaceAllString(s[strings.LastIndex(s, "/")+1:], "-"), "-._")
}

// Detect reads the project in dir
func Detect(dir string) (*Project, error) {
	var pkg struct {
		Name, Version string
		Scripts       map[string]string
	}
	if err := readJSON(filepath.Join(dir, "package.json"), &pkg); err != nil {
		return nil, fmt.Errorf("%s is not a Node project: %w", dir, err)
	}
	var next struct {
		Version string
		Engines struct{ Node string }
	}
	found := false
	for d := dir; !found; d = filepath.Dir(d) { // a monorepo can have it further up
		found = readJSON(filepath.Join(d, "node_modules", "next", "package.json"), &next) == nil
		if d == filepath.Dir(d) {
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("Next.js is not installed in %s. Install the project's packages first", dir)
	}
	p := &Project{Dir: dir, Name: SafeName(pkg.Name), Version: pkg.Version, Next: next.Version, script: pkg.Scripts["build"] != ""}
	if p.Name == "" {
		p.Name = SafeName(filepath.Base(dir))
	}
	if p.Version == "" {
		p.Version = "0.0.0"
	}
	p.NodeMin = regexp.MustCompile(`\d+(\.\d+)*`).FindString(next.Engines.Node)
	return p, nil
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
		return []string{"npx", "--no-install", "next", "build"}
	}
	for d := p.Dir; ; d = filepath.Dir(d) {
		for _, l := range [][2]string{{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"}, {"package-lock.json", "npm"}} {
			if _, err := os.Stat(filepath.Join(d, l[0])); err == nil {
				return []string{l[1], "run", "build"}
			}
		}
		if d == filepath.Dir(d) {
			return []string{"npm", "run", "build"}
		}
	}
}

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
	if err := os.RemoveAll(filepath.Join(p.Dir, ".next", "standalone")); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = p.Dir, out, out
	// Next.js then puts the server and what it needs in .next/standalone,
	// without a change to the project's settings
	cmd.Env = append(os.Environ(), "NEXT_PRIVATE_STANDALONE=1")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("the build failed (%s): %w", strings.Join(args, " "), err)
	}
	return nil
}

// Options change what is packed
type Options struct {
	Include, Exclude, Persist []string
	Out                       string // where packed apps go, which is never packed itself
}

// Output is a built app, ready to be packed
type Output struct {
	Files  files.Set
	Root   string   // the app's folder in Files
	Server string   // the script to run, from bundle.AppDir
	Extra  []string // files from the project that Next.js decided to add
	Leaks  []string // secrets of the project that were found in Files, and where
}

// Collect gathers everything the built app needs
func (p *Project) Collect(o Options) (*Output, error) {
	next := filepath.Join(p.Dir, ".next")
	var built struct {
		RelativeAppDir string
		Config         struct{ Output, OutputFileTracingRoot string }
	}
	if err := readJSON(filepath.Join(next, "required-server-files.json"), &built); err != nil {
		if _, e := os.Stat(filepath.Join(p.Dir, "out", "index.html")); e == nil {
			return nil, errors.New(`this app is exported as static files (output: "export"), so there is no server to pack`)
		}
		return nil, errors.New("there is no build in .next. If the project sets distDir, it has to be .next for shipcase")
	}
	alone := filepath.Join(next, "standalone")
	rel := filepath.ToSlash(built.RelativeAppDir)
	if _, err := os.Stat(filepath.Join(alone, filepath.FromSlash(rel), "server.js")); err != nil {
		return nil, fmt.Errorf(`Next.js made no standalone server (output is %q). Build without --skip-build, and check that the project's config doesn't set another output`, built.Config.Output)
	}
	root := path.Join(bundle.AppDir, rel)
	s := files.Set{}
	if err := s.AddDir(alone, bundle.AppDir); err != nil {
		return nil, err
	}
	from := built.Config.OutputFileTracingRoot
	if from == "" {
		from = p.Dir
	}
	if err := addLibraries(s, from); err != nil {
		return nil, err
	}
	// Next.js leaves these two out because a CDN could serve them
	for from, to := range map[string]string{filepath.Join(next, "static"): ".next/static", filepath.Join(p.Dir, "public"): "public"} {
		if _, err := os.Stat(from); err == nil {
			if err := s.AddDir(from, path.Join(root, to)); err != nil {
				return nil, err
			}
		}
	}
	prune(s, root)
	for _, name := range o.Include {
		if err := add(s, filepath.Join(p.Dir, filepath.FromSlash(name)), path.Join(root, name)); err != nil {
			return nil, err
		}
	}
	drop := append(slices.Clone(o.Exclude), o.Persist...)
	if out, err := filepath.Rel(p.Dir, o.Out); err == nil && filepath.IsLocal(out) && out != "." {
		drop = append(drop, filepath.ToSlash(out))
	}
	for _, name := range drop {
		s.Remove(path.Join(root, name))
	}
	server := path.Join(root, "server.js")
	if _, ok := s[server]; !ok {
		return nil, errors.New("server.js can't be left out")
	}
	leaks, err := p.leaks(s)
	if err != nil {
		return nil, err
	}
	return &Output{Files: s, Root: root, Server: path.Join(rel, "server.js"), Extra: extra(s, root), Leaks: leaks}, nil
}

// addLibraries adds the libraries beside compiled code. Next.js follows what
// JavaScript asks for, so it misses those that the system loads, such as the
// DLLs of sharp on Windows. from is the folder that Next.js copied from.
func addLibraries(s files.Set, from string) error {
	for _, name := range s.Names() {
		if path.Ext(name) != ".node" || s[name].Link != "" {
			continue
		}
		in := strings.TrimPrefix(path.Dir(name), bundle.AppDir+"/")
		beside, err := os.ReadDir(filepath.Join(from, filepath.FromSlash(in)))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, e := range beside {
			at := path.Join(path.Dir(name), e.Name())
			_, have := s[at]
			library := slices.Contains([]string{".dll", ".so", ".dylib"}, strings.ToLower(path.Ext(e.Name()))) || strings.Contains(e.Name(), ".so.")
			if library && !have && e.Type().IsRegular() {
				s[at] = files.File{Path: filepath.Join(from, filepath.FromSlash(in), e.Name())}
			}
		}
	}
	return nil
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

var (
	sources = []string{".ts", ".tsx", ".mts", ".cts", ".jsx"}
	builds  = []string{".next/cache/", ".next/dev/", ".next/standalone/", ".next/types/", ".next/trace"}
)

// prune takes out what must not or need not be shipped: settings with
// secrets, source code, source maps and leftovers of the build
func prune(s files.Set, root string) {
	for name := range s {
		in, isApp := strings.CutPrefix(name, root+"/")
		base, ext := path.Base(name), path.Ext(name)
		pkg := strings.Contains(name, "/node_modules/")
		built := isApp && strings.HasPrefix(in, ".next/")
		public := isApp && strings.HasPrefix(in, "public/")
		drop := base == ".DS_Store" || strings.Contains(name, "/.git/")
		switch {
		case public:
		case ext == ".map":
			drop = true
		case pkg:
			drop = drop || strings.HasSuffix(name, ".d.ts") || strings.HasSuffix(name, ".d.mts") || strings.HasSuffix(name, ".d.cts")
		case built:
			drop = drop || strings.HasSuffix(name, ".nft.json") || slices.ContainsFunc(builds, func(b string) bool { return strings.HasPrefix(in, b) })
		default:
			drop = drop || base == ".env" || strings.HasPrefix(base, ".env.") || slices.Contains(sources, ext)
		}
		if drop {
			delete(s, name)
		}
	}
}

// extra lists files that are neither packages nor built by Next.js. It adds
// them when code reads files in a way it can't follow, and may add too much.
func extra(s files.Set, root string) []string {
	var out []string
	for _, name := range s.Names() {
		in, isApp := strings.CutPrefix(name, root+"/")
		if strings.Contains(name, "/node_modules/") || isApp && (strings.HasPrefix(in, ".next/") || strings.HasPrefix(in, "public/") || in == "server.js" || in == "package.json") {
			continue
		}
		out = append(out, strings.TrimPrefix(name, bundle.AppDir+"/"))
	}
	return out
}

var secret = regexp.MustCompile(`(?i)secret|token|password|passwd|private|credential|(^|_)(key|dsn|auth|salt|pwd|pass)(_|$)|(database|db|redis|mongo\w*|postgres\w*|mysql|smtp)_(url|uri)`)

// LooksSecret tells whether a setting seems to be one that nobody else should see
func LooksSecret(name, value string) bool {
	// An address is only a secret if it has a password in it
	address := strings.Contains(value, "://") || strings.HasPrefix(value, "file:")
	return value != "" && secret.MatchString(name) && !strings.HasPrefix(name, "NEXT_PUBLIC_") && (!address || strings.Contains(value, "@"))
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
