package config

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// What people get for a system
const (
	Executable = "executable" // a program that runs where it is
	AppZip     = "app"        // a ready .app, in a zip
	Installer  = "installer"  // a program that makes itself an app when it is run
)

// Outputs are the choices for windows.output and linux.output, and MacOutputs
// those for mac.output
var (
	Outputs    = []string{Executable, Installer}
	MacOutputs = []string{Executable, AppZip, Installer}
)

// SystemOptions are for what computers with Windows or Linux get
type SystemOptions struct {
	Output string `json:"output"`
}

func newSystem() SystemOptions { return SystemOptions{Output: Installer} }

func (s *SystemOptions) check(name string) error {
	if !slices.Contains(Outputs, s.Output) {
		return fmt.Errorf("%s.output can't be %q. Use one of: %s", name, s.Output, strings.Join(Outputs, ", "))
	}
	return nil
}

// MacOptions are for what Macs get
type MacOptions struct {
	Output        string `json:"output"`
	ID            string `json:"id"`
	SignIdentity  string `json:"signIdentity,omitempty"`
	NotaryProfile string `json:"notaryProfile,omitempty"`
}

func newMac() MacOptions { return MacOptions{Output: Installer} }

var macID = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)

func (m *MacOptions) check() error {
	if !slices.Contains(MacOutputs, m.Output) {
		return fmt.Errorf("mac.output can't be %q. Use one of: %s", m.Output, strings.Join(MacOutputs, ", "))
	}
	if m.ID != "" && !macID.MatchString(m.ID) {
		return fmt.Errorf("mac.id should look like com.example.shop, and not %q", m.ID)
	}
	return nil
}

// checkTitle makes sure that a title can be the name of an app on every system
func checkTitle(title string) error {
	if strings.ContainsAny(title, `/:\<>"|?*`) || strings.HasPrefix(title, ".") || strings.HasSuffix(title, ".") || strings.TrimSpace(title) != title || len(title) > 200 || strings.ContainsFunc(title, unicode.IsControl) {
		return fmt.Errorf(`title can't be the name of an app: %q. Leave out / \ : < > " | ? and *, a dot at the start or end, and spaces around it`, title)
	}
	return nil
}
