package configure

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/electron"
	"github.com/MayR-Labs/shipcase-go/internal/envfile"
	"github.com/MayR-Labs/shipcase-go/internal/noderuntime"
	"github.com/MayR-Labs/shipcase-go/internal/project"
	"github.com/MayR-Labs/shipcase-go/internal/target"
)

func pathExt(name string) string { return path.Ext(name) }

// options are what the page sends. What it leaves out keeps the usual value.
type options struct{ *config.Config }

func (o *options) UnmarshalJSON(b []byte) error {
	o.Config = config.New()
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(o.Config)
}

type system struct {
	ID    string `json:"id"`
	OS    string `json:"os"`
	Label string `json:"label"`
}

type framework struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Server   bool   `json:"server"`
	Bytecode bool   `json:"bytecode"`
}

// state is all that the page has to know when it opens
func (s *Server) state(_ http.ResponseWriter, r *http.Request) (any, error) {
	revision, err := s.revision()
	if err != nil {
		return nil, err
	}
	c, err := config.Read(s.dir)
	if err != nil {
		return nil, err
	}
	c.Fill()
	targets, err := target.Parse(c.Targets)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", config.File, err)
	}
	if len(targets) == 0 && slices.Contains(target.All, target.Host()) {
		targets = []target.Target{target.Host()} // what shipcase build takes then
	}
	c.Targets = []string{}
	for _, t := range targets {
		c.Targets = append(c.Targets, t.String())
	}
	var systems []system
	for _, t := range target.All {
		systems = append(systems, system{t.String(), t.OS, t.Label()})
	}
	var frameworks []framework
	for _, f := range project.Frameworks {
		frameworks = append(frameworks, framework{f.ID, f.Label, f.Server, f.Bytecode})
	}
	envFiles := []string{}
	if list, err := fs.ReadDir(s.root.FS(), "."); err == nil {
		for _, e := range list {
			if !e.IsDir() && (e.Name() == ".env" || strings.HasPrefix(e.Name(), ".env.")) {
				envFiles = append(envFiles, e.Name())
			}
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	node, _ := noderuntime.Local(ctx)
	return map[string]any{
		"version": s.version, "dir": s.dir, "file": config.File, "build": s.build, "revision": revision, "config": c,
		"host": target.Host().String(), "node": strings.TrimPrefix(node, "v"), "systems": systems, "frameworks": frameworks, "envFiles": envFiles,
	}, nil
}

// revision tells whether the file changed since the page read it
func (s *Server) revision() (string, error) {
	b, err := os.ReadFile(filepath.Join(s.dir, config.File))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), err
}

func (s *Server) revisionNow(http.ResponseWriter, *http.Request) (any, error) {
	v, err := s.revision()
	return map[string]string{"revision": v}, err
}

type app struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Uses     string `json:"uses"`
	Server   bool   `json:"server"`
	Bytecode bool   `json:"bytecode"`
	Build    string `json:"build"`
}

type output struct {
	Label string `json:"label"`
	File  string `json:"file"`
	Gets  string `json:"gets"`
}

type setting struct {
	Name   string `json:"name"`
	Secret bool   `json:"secret"`
}

type checked struct {
	Problems   []config.Problem `json:"problems"`
	App        *app             `json:"app"`
	AppProblem string           `json:"appProblem"`
	Text       string           `json:"text"`    // of the file
	Outputs    []output         `json:"outputs"` // what a build makes
	EnvFile    []setting        `json:"envFile"` // what is in it, without the values
	Secrets    []string         `json:"secrets"` // names in env that look like one
	NoBytecode string           `json:"noBytecode"`
}

// look judges the options, as shipcase build would. newIcon is set if the page
// has a picture that is not saved yet.
func (s *Server) look(c *config.Config, newIcon bool) *checked {
	c.Clean()
	out := &checked{Problems: c.Problems(), Outputs: []output{}, EnvFile: []setting{}, Secrets: []string{}}
	wrong := func(option, format string, a ...any) {
		out.Problems = append(out.Problems, config.Problem{Option: option, Message: fmt.Sprintf(format, a...)})
	}
	has := func(option string) bool {
		return slices.ContainsFunc(out.Problems, func(p config.Problem) bool { return p.Option == option })
	}

	name, version := c.Name, c.Version
	p, err := project.Detect(s.dir, c.Framework)
	if err != nil {
		out.AppProblem = err.Error()
	} else {
		out.App = &app{p.Name, p.Version, p.Uses, p.Framework.Server, p.Framework.Bytecode, p.BuildsWith()}
		if name == "" {
			name = p.Name
		}
		if version == "" {
			version = p.Version
		}
	}

	targets, err := target.Parse(c.Targets)
	if err != nil {
		wrong("targets", "%s", err)
	} else if len(targets) == 0 {
		wrong("targets", "Choose at least one system")
	}
	for _, t := range targets {
		o := output{Label: t.Label(), File: t.FileName(name, version), Gets: config.Executable}
		if c.Window != config.NoWindow {
			o.Gets = map[string]string{"darwin": c.Mac.Output, "windows": c.Windows.Output, "linux": c.Linux.Output}[t.OS]
		}
		if o.Gets == config.AppZip {
			o.File += ".zip"
		}
		out.Outputs = append(out.Outputs, o)
	}

	switch {
	case p != nil && !p.Framework.Bytecode:
		out.NoBytecode = "Only the server code of Next.js can be compiled."
	case slices.ContainsFunc(targets, func(t target.Target) bool { return !t.RunsOn(target.Host()) }):
		out.NoBytecode = "Each system has to be packed on its own kind, and this computer can't do it for all that you chose."
	}
	if c.Bytecode && p != nil && !p.Framework.Bytecode {
		wrong("bytecode", "%s", out.NoBytecode)
	} else if c.Bytecode && !c.IncludeNode {
		wrong("bytecode", "Bytecode only works with Node.js inside")
	}

	if c.Host == "" {
		wrong("host", "Say where the app listens, such as 127.0.0.1")
	}
	if c.Icon != "" && !newIcon && !has("icon") {
		if err := electron.CheckIcon(filepath.Join(s.dir, filepath.FromSlash(c.Icon))); errors.Is(err, fs.ErrNotExist) {
			wrong("icon", "%s is not there", c.Icon)
		} else if err != nil {
			wrong("icon", "%s", err)
		}
	}
	for _, name := range c.Include {
		if _, err := os.Stat(filepath.Join(s.dir, filepath.FromSlash(name))); err != nil && !has("include") {
			wrong("include", "%s is not there", name)
		}
	}
	s.lookEnv(c, out, wrong)
	if b, err := config.Text(c); err == nil {
		out.Text = string(b)
	}
	if out.Problems == nil {
		out.Problems = []config.Problem{}
	}
	return out
}

func (s *Server) lookEnv(c *config.Config, out *checked, wrong func(option, format string, a ...any)) {
	env := map[string]string{}
	if c.EnvFile != "" {
		file := filepath.FromSlash(c.EnvFile)
		if !filepath.IsAbs(file) {
			file = filepath.Join(s.dir, file)
		}
		vars, err := envfile.Read(file)
		if errors.Is(err, fs.ErrNotExist) {
			wrong("envFile", "%s is not there", c.EnvFile)
		} else if err != nil {
			wrong("envFile", "%s", err)
		}
		for _, k := range slices.Sorted(maps.Keys(vars)) {
			_, replaced := c.Env[k]
			out.EnvFile = append(out.EnvFile, setting{k, !replaced && project.LooksSecret(k, vars[k])})
		}
		env = vars
	}
	for _, k := range slices.Sorted(maps.Keys(c.Env)) {
		if k == "" || strings.ContainsAny(k, "= \t\n\"'") {
			wrong("env", "%q can't be the name of a setting", k)
		}
		if project.LooksSecret(k, c.Env[k]) {
			out.Secrets = append(out.Secrets, k)
		}
	}
	port, ok := c.Env["PORT"]
	option := "env"
	if !ok {
		port, option = env["PORT"], "envFile"
	}
	if n, err := strconv.Atoi(port); port != "" && (err != nil || n < 1 || n > 65535) {
		wrong(option, "PORT is %q, which is not a port", port)
	}
}

func (s *Server) check(w http.ResponseWriter, r *http.Request) (any, error) {
	q, err := read[struct {
		Config  options
		NewIcon bool
	}](w, r)
	if err != nil || q.Config.Config == nil {
		return nil, cmpErr(err)
	}
	return s.look(q.Config.Config, q.NewIcon), nil
}

func cmpErr(err error) error {
	if err == nil {
		err = errors.New("the page sent no options")
	}
	return err
}

type conflict struct{ error }

// save writes the project's file, and the picture if there is a new one
func (s *Server) save(w http.ResponseWriter, r *http.Request) (any, error) {
	q, err := read[struct {
		Config   options
		Revision string // what the page read, or empty to replace whatever is there
		Icon     []byte
	}](w, r)
	if err != nil || q.Config.Config == nil {
		return nil, cmpErr(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now, err := s.revision()
	if err != nil {
		return nil, err
	}
	if q.Revision != "" && q.Revision != now {
		return nil, conflict{fmt.Errorf("%s was changed by something else", config.File)}
	}
	c := q.Config.Config
	if q.Icon != nil {
		if err := electron.CheckPicture(bytes.NewReader(q.Icon), "the new one"); err != nil {
			return nil, err
		}
	}
	if found := s.look(c, q.Icon != nil).Problems; len(found) > 0 {
		return nil, found[0]
	}
	if q.Icon != nil {
		if c.Icon, err = s.saveIcon(q.Icon); err != nil {
			return nil, err
		}
	}
	if err := config.Save(s.dir, c, true); err != nil {
		return nil, err
	}
	s.saved = true
	if now, err = s.revision(); err != nil {
		return nil, err
	}
	return map[string]string{"revision": now, "icon": c.Icon}, nil
}

// saveIcon keeps the picture with the other files of shipcase. It only replaces
// one that the project uses as its icon now.
func (s *Server) saveIcon(b []byte) (string, error) {
	old := ""
	if c, err := config.Read(s.dir); err == nil {
		old = path.Clean(filepath.ToSlash(c.Icon))
	}
	folder := path.Dir(config.SchemaFile)
	if err := s.root.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	for n := 1; ; n++ {
		name := path.Join(folder, "icon.png")
		if n > 1 {
			name = path.Join(folder, fmt.Sprintf("icon-%d.png", n))
		}
		if have, err := s.root.ReadFile(name); err == nil && name != old && !bytes.Equal(have, b) {
			continue
		}
		return name, s.root.WriteFile(name, b, 0o644)
	}
}

type entry struct {
	Name   string `json:"name"`
	Folder bool   `json:"folder"`
}

// files lists a folder of the project, for choosing one of them
func (s *Server) files(_ http.ResponseWriter, r *http.Request) (any, error) {
	dir := path.Clean(r.URL.Query().Get("dir"))
	list, err := fs.ReadDir(s.root.FS(), dir)
	if err != nil {
		return nil, fmt.Errorf("%s can't be opened", dir)
	}
	out := []entry{}
	for _, e := range list {
		if name := e.Name(); name != ".git" && name != "node_modules" && name != ".DS_Store" {
			folder := e.IsDir()
			if e.Type()&fs.ModeSymlink != 0 {
				info, err := s.root.Stat(path.Join(dir, name))
				if err != nil {
					continue // it leaves the project
				}
				folder = info.IsDir()
			}
			out = append(out, entry{name, folder})
		}
	}
	slices.SortStableFunc(out, func(a, b entry) int {
		if a.Folder != b.Folder {
			return map[bool]int{true: -1, false: 1}[a.Folder]
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return map[string]any{"dir": dir, "entries": out}, nil
}
