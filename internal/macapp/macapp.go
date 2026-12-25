// Package macapp makes the folder that macOS takes for an app, on any system
package macapp

import (
	"archive/zip"
	"bytes"
	"cmp"
	"crypto/sha1"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"image"
	"image/png"
	"io"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
	"golang.org/x/image/draw"
)

// App says what is in the folder, besides its program
type App struct {
	Program   string // name of the file that runs
	Title     string // what people see
	ID        string // what macOS knows it by, such as com.example.shop
	Version   string
	Hidden    bool // not in the Dock, because it opens another app that is
	Icon      []byte
	Resources map[string][]byte
}

// The rules that Apple's codesign writes, for what a signature covers
//
//go:embed rules.plist
var rules string

const plistHead = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
`

// Files returns what goes in the folder, by path, and what the signature of
// the program has to cover. The program itself goes in ProgramPath.
func (a App) Files() (map[string][]byte, *bundle.Seal) {
	resources := maps.Clone(a.Resources)
	if resources == nil {
		resources = map[string][]byte{}
	}
	if a.Icon != nil {
		resources["icon.icns"] = a.Icon
	}
	seal := &bundle.Seal{ID: a.ID, Info: a.info(), Resources: sealed(resources)}
	out := map[string][]byte{"Contents/Info.plist": seal.Info, "Contents/_CodeSignature/CodeResources": seal.Resources}
	for name, b := range resources {
		out["Contents/Resources/"+name] = b
	}
	return out, seal
}

// ProgramPath is where the program goes
func (a App) ProgramPath() string { return "Contents/MacOS/" + a.Program }

func (a App) info() []byte {
	var b bytes.Buffer
	b.WriteString(plistHead)
	add := func(key, value string) { fmt.Fprintf(&b, "\t<key>%s</key>\n\t%s\n", key, value) }
	str := func(key, value string) { add(key, "<string>"+Escape(value)+"</string>") }
	version, _, _ := strings.Cut(a.Version, "-") // Apple only knows numbers
	version, _, _ = strings.Cut(version, "+")
	version = cmp.Or(version, "0")
	str("CFBundleDevelopmentRegion", "en")
	str("CFBundleDisplayName", a.Title)
	str("CFBundleExecutable", a.Program)
	if a.Icon != nil {
		str("CFBundleIconFile", "icon.icns")
	}
	str("CFBundleIdentifier", a.ID)
	str("CFBundleInfoDictionaryVersion", "6.0")
	str("CFBundleName", a.Title)
	str("CFBundlePackageType", "APPL")
	str("CFBundleShortVersionString", version)
	str("CFBundleVersion", version)
	if a.Hidden {
		add("LSUIElement", "<true/>")
	}
	// The app has no HTTPS on this computer, and may show pages of others
	add("NSAppTransportSecurity", "<dict><key>NSAllowsLocalNetworking</key><true/><key>NSAllowsArbitraryLoadsInWebContent</key><true/></dict>")
	// Without a reason, macOS ends an app that asks for these
	str("NSCameraUsageDescription", a.Title+" wants to use the camera.")
	str("NSMicrophoneUsageDescription", a.Title+" wants to use the microphone.")
	add("NSHighResolutionCapable", "<true/>")
	b.WriteString("</dict>\n</plist>\n")
	return b.Bytes()
}

// Escape makes text fit for a plist
func Escape(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s)) // a buffer never fails
	return b.String()
}

// sealed lists the hashes of the resources
func sealed(resources map[string][]byte) []byte {
	var old, now strings.Builder
	for _, name := range slices.Sorted(maps.Keys(resources)) {
		h1, h2 := sha1.Sum(resources[name]), sha256.Sum256(resources[name])
		at := "<key>Resources/" + Escape(name) + "</key>"
		fmt.Fprintf(&old, "\t\t%s\n\t\t<data>%s</data>\n", at, base64.StdEncoding.EncodeToString(h1[:]))
		fmt.Fprintf(&now, "\t\t%s\n\t\t<dict>\n\t\t\t<key>hash2</key>\n\t\t\t<data>%s</data>\n\t\t</dict>\n", at, base64.StdEncoding.EncodeToString(h2[:]))
	}
	return []byte(plistHead + "\t<key>files</key>\n\t<dict>\n" + old.String() + "\t</dict>\n\t<key>files2</key>\n\t<dict>\n" + now.String() + "\t</dict>\n" + rules)
}

// Icon makes a Mac icon of a PNG picture, in the sizes that it is large enough for
func Icon(file string) ([]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	from, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	var list []byte
	for _, s := range []struct {
		kind string
		size int
	}{{"ic07", 128}, {"ic08", 256}, {"ic09", 512}, {"ic10", 1024}} {
		if s.size > from.Bounds().Dx() {
			break
		}
		to := image.NewNRGBA(image.Rect(0, 0, s.size, s.size))
		draw.CatmullRom.Scale(to, to.Bounds(), from, from.Bounds(), draw.Src, nil)
		var b bytes.Buffer
		if err := png.Encode(&b, to); err != nil {
			return nil, err
		}
		list = binary.BigEndian.AppendUint32(append(list, s.kind...), uint32(8+b.Len()))
		list = append(list, b.Bytes()...)
	}
	return append(binary.BigEndian.AppendUint32([]byte("icns"), uint32(8+len(list))), list...), nil
}

// Zip writes the app as a folder in a zip. The program is a file on disk that
// is signed already.
func (a App) Zip(w io.Writer, folder, program string) error {
	z := zip.NewWriter(w)
	now := time.Now()
	add := func(name string, mode os.FileMode, from io.Reader) error {
		h := &zip.FileHeader{Name: path.Join(folder, name), Method: zip.Store, Modified: now} // it is compressed inside
		h.SetMode(mode)
		to, err := z.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = io.Copy(to, from)
		return err
	}
	list, _ := a.Files()
	for _, name := range slices.Sorted(maps.Keys(list)) {
		if err := add(name, 0o644, bytes.NewReader(list[name])); err != nil {
			return err
		}
	}
	f, err := os.Open(program)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := add(a.ProgramPath(), 0o755, f); err != nil {
		return err
	}
	return z.Close()
}
