package project

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"github.com/MayR-Labs/shipcase-go/internal/files"
)

var nextjs = &Framework{
	ID: "nextjs", Label: "Next.js", Server: true, Bytecode: true, packages: []string{"next"}, command: []string{"next", "build"},
	// Next.js then puts the server and what it needs in .next/standalone,
	// without a change to the project's settings
	env: []string{"NEXT_PRIVATE_STANDALONE=1"}, output: ".next/standalone",
}

func init() { nextjs.collect = collectNext }

// collectNext gathers what Next.js built
func collectNext(p *Project, _ Options) (*Output, error) {
	next := filepath.Join(p.Dir, ".next")
	var built struct {
		RelativeAppDir string
		Config         struct{ Output, OutputFileTracingRoot string }
	}
	err := readJSON(filepath.Join(next, "required-server-files.json"), &built)
	if err != nil || built.Config.Output == "export" {
		out := filepath.Join(p.Dir, "out")
		if _, e := os.Stat(filepath.Join(out, "index.html")); e == nil {
			return static(out, "")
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
	return &Output{Files: s, Root: root, Server: path.Join(rel, "server.js")}, nil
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
