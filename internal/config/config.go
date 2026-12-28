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
	return &Config{Set: map[string]bool{}, Host: "127.0.0.1", Port: 6572, Window: NoWindow, Electron: newElectron(), Mac: newMac(), Windows: newSystem(), Linux: newSystem()}
}

// Text is what the project's file says for these options. Those that few
// projects need are left out if they are empty, and the rest are there to be
// filled in.
func Text(c *Config) ([]byte, error) {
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
	full.Schema = "./" + SchemaFile
	full.Fill()
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false) // or an address in env gets \u0026 for its &
	e.SetIndent("", "  ")
	err := e.Encode(full)
	return b.Bytes(), err
}

// Fill gives the lists that are not there an empty one, so that they are [] and
// not null
func (c *Config) Fill() {
	if c.Env == nil {
		c.Env = map[string]string{}
	}
	for _, list := range []*[]string{&c.Targets, &c.Persist, &c.Include, &c.Exclude} {
		if *list == nil {
			*list = []string{}
		}
	}
}

// Save writes the project's file, and the schema that it points at
func Save(dir string, c *Config, replace bool) error {
	b, err := Text(c)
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
	_, err = f.Write(b)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	schema := filepath.Join(dir, filepath.FromSlash(SchemaFile))
	if old, err := os.ReadFile(schema); err == nil && bytes.Equal(old, Schema) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(schema), 0o755); err != nil {
		return err
	}
	return os.WriteFile(schema, Schema, 0o644)
}

// Read returns the project's options, or the usual ones if it has no file
func Read(dir string) (*Config, error) {
	b, err := os.ReadFile(filepath.Join(dir, File))
	if errors.Is(err, os.ErrNotExist) {
		return New(), nil
	}
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

// Parse reads the text of the project's file
func Parse(b []byte) (*Config, error) {
	c := New()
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
	c.Clean()
	if err := c.Check(); err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}
	return c, nil
}

// Clean writes the paths in one way, such as data for ./data/
func (c *Config) Clean() {
	for _, list := range [][]string{c.Persist, c.Include, c.Exclude} {
		for i, p := range list {
			if p != "" {
				list[i] = filepath.ToSlash(filepath.Clean(filepath.FromSlash(p)))
			}
		}
	}
}
