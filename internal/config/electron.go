package config

// ElectronOptions change the window when Window is Electron
type ElectronOptions struct {
	Version         string `json:"version,omitempty"`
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
