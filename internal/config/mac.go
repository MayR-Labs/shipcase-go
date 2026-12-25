package config

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// MacOptions are for the .app that Macs get when the app has a window
type MacOptions struct {
	App   bool   `json:"app"`
	Title string `json:"title"`
	Icon  string `json:"icon"`
	ID    string `json:"id"`
}

var macID = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)

func (m *MacOptions) check() error {
	if m.ID != "" && !macID.MatchString(m.ID) {
		return fmt.Errorf("mac.id should look like com.example.shop, and not %q", m.ID)
	}
	if err := checkIcon("mac.icon", m.Icon); err != nil {
		return err
	}
	return CheckTitle("mac.title", m.Title)
}

// CheckTitle makes sure that a title can be the name of an app in the Finder
func CheckTitle(setting, title string) error {
	if strings.ContainsAny(title, "/:\\") || strings.HasPrefix(title, ".") || strings.TrimSpace(title) != title || len(title) > 200 || strings.ContainsFunc(title, unicode.IsControl) {
		return fmt.Errorf("%s can't be the name of a Mac app: %q. Leave out / : and \\, a dot at the start, and spaces around it", setting, title)
	}
	return nil
}
