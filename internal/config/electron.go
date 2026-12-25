package config

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// ElectronOptions change the window when Window is Electron
type ElectronOptions struct {
	Version         string `json:"version,omitempty"`
	Title           string `json:"title"`
	Icon            string `json:"icon"`
	Width           int    `json:"width"`
	Height          int    `json:"height"`
	MinWidth        int    `json:"minWidth"`
	MinHeight       int    `json:"minHeight"`
	Resizable       bool   `json:"resizable"`
	Maximized       bool   `json:"maximized"`
	Fullscreen      bool   `json:"fullscreen"`
	Kiosk           bool   `json:"kiosk"`
	AlwaysOnTop     bool   `json:"alwaysOnTop"`
	Frame           bool   `json:"frame"`
	Menu            bool   `json:"menu"`
	BackgroundColor string `json:"backgroundColor"`
	DevTools        bool   `json:"devTools"`
}

func newElectron() ElectronOptions {
	return ElectronOptions{Width: 1280, Height: 800, Resizable: true, Frame: true, Menu: true}
}

var color = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (e *ElectronOptions) check() error {
	for _, n := range []struct {
		name       string
		value, min int
	}{{"width", e.Width, 100}, {"height", e.Height, 100}, {"minWidth", e.MinWidth, 0}, {"minHeight", e.MinHeight, 0}} {
		if n.value < n.min || n.value > 10000 {
			return fmt.Errorf("electron.%s can't be %d. Use a number of pixels from %d to 10000", n.name, n.value, n.min)
		}
	}
	if e.MinWidth > e.Width || e.MinHeight > e.Height {
		return fmt.Errorf("electron: the window is %d by %d, which is smaller than its minWidth or minHeight", e.Width, e.Height)
	}
	if e.BackgroundColor != "" && !color.MatchString(e.BackgroundColor) {
		return fmt.Errorf("electron.backgroundColor should look like #1a2b3c, and not %q", e.BackgroundColor)
	}
	return checkIcon("electron.icon", e.Icon)
}

func checkIcon(setting, icon string) error {
	if icon != "" && (!filepath.IsLocal(filepath.FromSlash(icon)) || !strings.EqualFold(filepath.Ext(icon), ".png")) {
		return fmt.Errorf("%s should be a PNG file inside the project, and not %q", setting, icon)
	}
	return nil
}
