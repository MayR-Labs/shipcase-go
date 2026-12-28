// Package electron gets Electron, which is Chromium in a window of its own,
// and makes it show a packed app
package electron

import (
	"archive/zip"
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/fetch"
	"github.com/MayR-Labs/shipcase-go/internal/files"
	"github.com/MayR-Labs/shipcase-go/internal/macapp"
	"github.com/MayR-Labs/shipcase-go/internal/target"
)

var (
	dist     = "https://github.com/electron/electron/releases/download"
	registry = "https://registry.npmjs.org"
)

//go:embed main.cjs
var script []byte

var exact = regexp.MustCompile(`^\d+\.\d+\.\d+[\w.-]*$`)

// Resolve checks a version, or finds the newest one if it is empty
func Resolve(ctx context.Context, want string) (string, error) {
	if want = strings.TrimPrefix(want, "v"); want != "" {
		if !exact.MatchString(want) {
			return "", fmt.Errorf("the version of Electron has to be a full one, such as 45.8.2, and not %q", want)
		}
		return want, nil
	}
	body, err := fetch.Open(ctx, registry+"/electron/latest")
	if err != nil {
		return "", fmt.Errorf("the newest Electron could not be found: %w", err)
	}
	defer body.Close()
	var latest struct{ Version string }
	if err := json.NewDecoder(body).Decode(&latest); err != nil {
		return "", err
	}
	if !exact.MatchString(latest.Version) {
		return "", fmt.Errorf("npm gave a strange version of Electron: %q", latest.Version)
	}
	return latest.Version, nil
}

// entry is a file of Electron. The computer that packs may not know links and
// programs, as on Windows, so they are kept in a list.
type entry struct {
	Name string
	Link string `json:",omitempty"`
	Exec bool   `json:",omitempty"`
}

// Get downloads Electron for a target, or finds the copy from before
func Get(ctx context.Context, cache, version string, t target.Target) (files.Set, error) {
	dir := filepath.Join(cache, "electron", version, t.String())
	if _, err := os.Stat(dir); err == nil {
		return read(dir)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), ".download-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	name := fmt.Sprintf("electron-v%s-%s-%s.zip", version, t.NodeOS(), t.NodeArch())
	from := dist + "/v" + version + "/"
	want, err := fetch.Checksum(ctx, from+"SHASUMS256.txt", name)
	if err != nil {
		return nil, fmt.Errorf("Electron %s could not be found: %w", version, err)
	}
	if want == "" {
		return nil, fmt.Errorf("Electron %s has no %s", version, name)
	}
	archive, out := filepath.Join(tmp, "archive"), filepath.Join(tmp, "out")
	if err := fetch.File(ctx, from+name, archive, want); err != nil {
		return nil, err
	}
	if err := unzip(archive, out); err != nil {
		return nil, fmt.Errorf("Electron %s for %s: %w", version, t, err)
	}
	if err := os.Rename(out, dir); err != nil {
		if _, e := os.Stat(dir); e != nil { // another shipcase may have been faster
			return nil, err
		}
	}
	return read(dir)
}

func unzip(archive, dir string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	var list []entry
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !filepath.IsLocal(filepath.FromSlash(f.Name)) {
			return fmt.Errorf("%q is outside the archive", f.Name)
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		e := entry{Name: f.Name, Exec: f.Mode()&0o100 != 0}
		if f.Mode()&fs.ModeSymlink != 0 {
			to, err := io.ReadAll(io.LimitReader(r, 4096))
			if err != nil {
				return err
			}
			e.Link, e.Exec = string(to), false
		} else if err := save(filepath.Join(dir, "files", filepath.FromSlash(f.Name)), r); err != nil {
			return err
		}
		r.Close()
		list = append(list, e)
	}
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "list.json"), b, 0o644)
}

func save(to string, from io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := io.Copy(f, from); err != nil {
		return err
	}
	return f.Close()
}

func read(dir string) (files.Set, error) {
	b, err := os.ReadFile(filepath.Join(dir, "list.json"))
	if err != nil {
		return nil, err
	}
	var list []entry
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, err
	}
	s := files.Set{}
	for _, e := range list {
		if e.Link != "" {
			s[e.Name] = files.File{Link: e.Link}
			continue
		}
		s[e.Name] = files.File{Path: filepath.Join(dir, "files", filepath.FromSlash(e.Name)), Exec: e.Exec}
	}
	return s, nil
}

// CheckIcon makes sure that a picture can be the icon
func CheckIcon(file string) error {
	f, err := os.Open(file)
	if err != nil {
		return fmt.Errorf("icon: %w", err)
	}
	defer f.Close()
	return CheckPicture(f, file)
}

// CheckPicture does that for a picture that is not a file yet
func CheckPicture(r io.Reader, name string) error {
	size, err := png.DecodeConfig(r)
	if err != nil {
		return fmt.Errorf("icon: %s is not a PNG picture", name)
	}
	if size.Width != size.Height || size.Width < 256 {
		return fmt.Errorf("the icon is %d by %d pixels. It should be square, and at least 256 by 256", size.Width, size.Height)
	}
	return nil
}

// App is what Electron has to know about the app. Title is empty if nobody chose
// one, and Icon is a file on disk. The last three are for Macs, and Mac has an
// icon in their own format.
type App struct {
	Name, Title, Icon string
	ID, Opens         string
	Mac               []byte
}

var plistID = regexp.MustCompile(`(<key>CFBundleIdentifier</key>\s*<string>)com\.github\.Electron(</string>)`)

// The name of the app, which the Dock and the menu of a Mac show
var plistName = regexp.MustCompile(`(<key>CFBundle(?:Display)?Name</key>\s*<string>)Electron(</string>)`)

// Add puts Electron and the script that shows the app in a folder of the set.
// It returns the program to run.
func Add(set, electron files.Set, dir string, a App, o config.ElectronOptions, t target.Target) (string, error) {
	program, resources, inside := "electron"+t.Ext(), "resources", ""
	if t.OS == "darwin" {
		inside = "Electron.app/"
		program, resources = inside+"Contents/MacOS/Electron", inside+"Contents/Resources"
	}
	if _, ok := electron[program]; !ok {
		return "", fmt.Errorf("this Electron has no %s", program)
	}
	at := func(file string) string {
		if inside != "" { // the folder of a Mac app is its name in the Finder
			if in, ok := strings.CutPrefix(file, inside); ok {
				file = a.Name + ".app/" + in
			}
		}
		return path.Join(dir, file)
	}
	for file, f := range electron {
		if file == resources+"/default_app.asar" {
			continue
		}
		if file == "Electron.app/Contents/Info.plist" {
			b, err := f.Read()
			if err != nil {
				return "", err
			}
			b = fill(b, plistName, cmp.Or(a.Title, a.Name))
			if a.ID != "" {
				b = fill(b, plistID, a.ID)
			}
			f = files.File{Data: b}
		}
		if file == resources+"/electron.icns" && a.Mac != nil {
			f = files.File{Data: a.Mac}
		}
		set[at(file)] = f
	}
	about, err := json.Marshal(map[string]string{"main": "main.cjs", "opens": a.Opens})
	if err != nil {
		return "", err
	}
	options, err := json.Marshal(struct {
		config.ElectronOptions
		Title string `json:"title"`
		Icon  bool   `json:"icon"`
	}{o, a.Title, a.Icon != ""})
	if err != nil {
		return "", err
	}
	set[at(resources+"/app/options.json")] = files.File{Data: options}
	if a.Icon != "" {
		set[at(resources+"/app/icon.png")] = files.File{Path: a.Icon}
	}
	set[at(resources+"/app/main.cjs")] = files.File{Data: script}
	set[at(resources+"/app/package.json")] = files.File{Data: about}
	return at(program), nil
}

// fill puts text between the two parts that a pattern finds
func fill(plist []byte, at *regexp.Regexp, text string) []byte {
	return at.ReplaceAllFunc(plist, func(found []byte) []byte {
		part := at.FindSubmatch(found)
		return slices.Concat(part[1], []byte(macapp.Escape(text)), part[2])
	})
}
