// Package config reads shipcase.json, where a project can keep its options
package config

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// File is the name of the file, in the project's folder
const File = "shipcase.json"

// Schema describes the file for editors, as JSON Schema
//
//go:embed schema.json
var Schema []byte

// SchemaFile is where a project keeps its copy, which fits the shipcase that
// made it and works without a connection
const SchemaFile = "shipcase/schema.json"

// What the client sees when the app starts
const (
	NoWindow = "none"     // they open it in a browser
	WebView  = "webview"  // a window with the web view of the system
	Electron = "electron" // a window with a Chromium of its own
)

// Windows are the choices for Window
var Windows = []string{NoWindow, WebView, Electron}

// Config is everything that can be chosen about a packed app. Flags change
// some of it.
type Config struct {
	Schema       string            `json:"$schema,omitempty"`
	Framework    string            `json:"framework,omitempty"`
	Name         string            `json:"name"`
	Title        string            `json:"title"`
	Icon         string            `json:"icon"`
	Version      string            `json:"version,omitempty"`
	Targets      []string          `json:"targets"`
	IncludeNode  bool              `json:"includeNode"`
	NodeVersion  string            `json:"nodeVersion,omitempty"`
	Bytecode     bool              `json:"bytecode"`
	BuildCommand string            `json:"buildCommand,omitempty"`
	Dist         string            `json:"dist,omitempty"`
	Out          string            `json:"out,omitempty"`
	Host         string            `json:"host"`
	Port         int               `json:"port"`
	Open         bool              `json:"open"`
	Window       string            `json:"window"`
	Electron     ElectronOptions   `json:"electron,omitzero"`
	Mac          MacOptions        `json:"mac,omitzero"`
	Windows      SystemOptions     `json:"windows,omitzero"`
	Linux        SystemOptions     `json:"linux,omitzero"`
	EnvFile      string            `json:"envFile"`
	Env          map[string]string `json:"env"`
	Persist      []string          `json:"persist"`
	Include      []string          `json:"include"`
	Exclude      []string          `json:"exclude"`
	IgnoreNative []string          `json:"ignoreNative,omitempty"`

	// Set has the names of the options that were chosen, by the file or a
	// flag. The others can be asked about.
	Set map[string]bool `json:"-"`
}

// New returns the usual options
func New() *Config {
	return &Config{Set: map[string]bool{}, Host: "127.0.0.1", Port: 3000, Window: NoWindow, Electron: newElectron(), Mac: newMac(), Windows: newSystem(), Linux: newSystem()}
}

// Write puts the options in the project's file. Those that few projects need
// are left out if they are empty, and the rest are there to be filled in.
func Write(dir string, c *Config, replace bool) error {
	full := *c
	if full.Window != Electron && full.Electron == newElectron() {
		full.Electron = ElectronOptions{}
	}
	if full.Window == NoWindow && full.Mac == newMac() {
		full.Mac = MacOptions{}
	}
	for _, s := range []*SystemOptions{&full.Windows, &full.Linux} {
		if full.Window == NoWindow && *s == newSystem() {
			*s = SystemOptions{}
		}
	}
	if full.Env == nil {
		full.Env = map[string]string{}
	}
	for _, list := range []*[]string{&full.Targets, &full.Persist, &full.Include, &full.Exclude} {
		if *list == nil {
			*list = []string{}
		}
	}
	b, err := json.MarshalIndent(full, "", "  ")
	if err != nil {
		return err
	}
	how := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if replace {
		how = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(filepath.Join(dir, File), how, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return errors.Join(err, f.Close())
}

// Read returns the project's options, or the usual ones if it has no file
func Read(dir string) (*Config, error) {
	c := New()
	b, err := os.ReadFile(filepath.Join(dir, File))
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(c); err != nil {
		return nil, fmt.Errorf("%s: %s", File, strings.TrimPrefix(err.Error(), "json: "))
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(b, &keys); err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}
	for k := range keys {
		c.Set[k] = true
	}
	for _, section := range []string{"mac", "windows", "linux"} { // some of these can be asked about by themselves
		var inside map[string]json.RawMessage
		if keys[section] != nil && json.Unmarshal(keys[section], &inside) == nil {
			for k := range inside {
				c.Set[section+"."+k] = true
			}
		}
	}
	for _, list := range [][]string{c.Persist, c.Include, c.Exclude} {
		for i, p := range list {
			clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(p)))
			if p == "" || clean == "." || !filepath.IsLocal(filepath.FromSlash(clean)) {
				return nil, fmt.Errorf("%s: %q should be a path inside the project", File, p)
			}
			list[i] = clean
		}
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, fmt.Errorf("%s: %d is not a port", File, c.Port)
	}
	if err := c.Check(); err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}
	return c, nil
}

func checkDist(dir string) error {
	if dir != "" && !filepath.IsLocal(filepath.FromSlash(dir)) {
		return fmt.Errorf("dist should be a folder inside the project, and not %q", dir)
	}
	return nil
}

// Check looks at the choices that a flag can change too
func (c *Config) Check() error {
	if !slices.Contains(Windows, c.Window) {
		return fmt.Errorf("window can't be %q. Use one of: %s", c.Window, strings.Join(Windows, ", "))
	}
	if err := errors.Join(checkTitle(c.Title), checkIcon(c.Icon), checkDist(c.Dist)); err != nil {
		return err
	}
	if err := c.Electron.check(); err != nil {
		return err
	}
	return errors.Join(c.Mac.check(), c.Windows.check("windows"), c.Linux.check("linux"))
}
