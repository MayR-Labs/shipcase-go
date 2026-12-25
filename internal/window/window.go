// Package window shows a page in a window with the system's own web view:
// WebKit on a Mac, WebKitGTK on Linux and WebView2 on Windows. It loads them
// while it runs, so it needs no C compiler, and can be built for any system.
package window

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// How the launcher talks to the program with the window. Electron's script
// reads the same variables.
const (
	URL  = "SHIPCASE_WINDOW_URL"
	Name = "SHIPCASE_WINDOW_NAME"
	Data = "SHIPCASE_WINDOW_DATA" // folder for cookies and the like

	OpensFile = "opens" // in the window's folder on a Mac, with the ID of the app that opens it

	NoneCode = 3 // the exit code when there is no web view
)

// ErrNone means that this computer has no web view, or no screen
var ErrNone = errors.New("this computer has no web view that the app can use")

// Options say what to show
type Options struct{ URL, Name, Data string }

const width, height = 1280, 800

// elsewhere tells whether a link that opens a new window leaves the app, and
// so belongs in the person's own browser
func elsewhere(app, link string) bool {
	a, err1 := url.Parse(app)
	l, err2 := url.Parse(link)
	if err1 != nil || err2 != nil {
		return false
	}
	return (l.Scheme == "http" || l.Scheme == "https") && (l.Scheme != a.Scheme || l.Host != a.Host)
}

// forSystem tells whether a link is for another program, such as mailto:
func forSystem(link string) bool {
	scheme, _, _ := strings.Cut(strings.ToLower(link), ":")
	return scheme == "mailto" || scheme == "tel" || scheme == "sms"
}

// saveAs is where a download goes: the person's Downloads folder, under a
// name that is not taken
func saveAs(name string) string {
	home, _ := os.UserHomeDir()
	return freeName(filepath.Join(home, "Downloads"), name)
}

func freeName(dir, name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "." || name == ".." || name == "/" {
		name = "download"
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	at := filepath.Join(dir, name)
	for i := 2; ; i++ {
		if _, err := os.Lstat(at); err != nil {
			return at
		}
		at = filepath.Join(dir, base+" "+strconv.Itoa(i)+ext)
	}
}
