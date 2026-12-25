package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestRead(t *testing.T) {
	dir := t.TempDir()
	if c, err := Read(dir); err != nil || c.Port != 3000 || c.Host != "127.0.0.1" {
		t.Fatalf("without a file: %+v, %v", c, err)
	}
	for text, wrong := range map[string]string{
		`{"port":8080,"persist":["./data/"]}`: "",
		`{"persit":[]}`:                       "persit",
		`{"persist":["../data"]}`:             "inside the project",
		`{"persist":["."]}`:                   "inside the project",
		`{"port":0}`:                          "not a port",
		`{"window":"chrome"}`:                 "none, webview, electron",
	} {
		os.WriteFile(filepath.Join(dir, File), []byte(text), 0o600)
		c, err := Read(dir)
		if wrong == "" && (err != nil || c.Port != 8080 || c.Persist[0] != "data" || !c.Set["port"] || c.Set["targets"]) {
			t.Errorf("%s: %+v, %v", text, c, err)
		}
		if wrong != "" && (err == nil || !strings.Contains(err.Error(), wrong)) {
			t.Errorf("%s: %v", text, err)
		}
	}
}

type property struct {
	Enum       []string
	Default    any
	Properties map[string]property
}

// The schema has to say the same as the code
func TestSchema(t *testing.T) {
	var schema property
	if err := json.Unmarshal(Schema, &schema); err != nil {
		t.Fatal(err)
	}
	same(t, "", schema, reflect.ValueOf(*New()))
	if got := schema.Properties["mac"].Properties["output"].Enum; !slices.Equal(got, MacOutputs) {
		t.Errorf("the schema has %v for mac.output", got)
	}
	for _, system := range []string{"windows", "linux"} {
		if got := schema.Properties[system].Properties["output"].Enum; !slices.Equal(got, Outputs) {
			t.Errorf("the schema has %v for %s.output", got, system)
		}
	}
	if !slices.Equal(schema.Properties["window"].Enum, Windows) {
		t.Errorf("the schema has %v for window", schema.Properties["window"].Enum)
	}
}

func same(t *testing.T, in string, schema property, usual reflect.Value) {
	known := map[string]bool{}
	for i := range usual.NumField() {
		name, _, _ := strings.Cut(usual.Type().Field(i).Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		known[name] = true
		p, ok := schema.Properties[name]
		if !ok {
			t.Errorf("%s%s is not in the schema", in, name)
			continue
		}
		if usual.Field(i).Kind() == reflect.Struct {
			same(t, name+".", p, usual.Field(i))
		}
		if p.Default == nil {
			continue
		}
		if n, ok := p.Default.(float64); ok {
			p.Default = int(n)
		}
		if p.Default != usual.Field(i).Interface() {
			t.Errorf("%s%s is %v, and the schema says %v", in, name, usual.Field(i), p.Default)
		}
	}
	for name := range schema.Properties {
		if !known[name] {
			t.Errorf("%s%s is only in the schema", in, name)
		}
	}
}

func TestElectron(t *testing.T) {
	dir := t.TempDir()
	read := func(text string) (*Config, error) {
		os.WriteFile(filepath.Join(dir, File), []byte(text), 0o600)
		return Read(dir)
	}
	c, err := read(`{"window":"electron","electron":{"width":900,"menu":false}}`)
	if err != nil {
		t.Fatal(err)
	}
	want := newElectron()
	want.Width, want.Menu = 900, false
	if c.Electron != want {
		t.Errorf("what is left out should stay as usual: %+v", c.Electron)
	}
	for text, wrong := range map[string]string{
		`{"width":10}`:                 "electron.width",
		`{"width":500,"minWidth":600}`: "smaller",
		`{"backgroundColor":"red"}`:    "#1a2b3c",
		`{"nodeIntegration":true}`:     "nodeIntegration",
	} {
		if _, err := read(`{"electron":` + text + `}`); err == nil || !strings.Contains(err.Error(), wrong) {
			t.Errorf("%s: %v", text, err)
		}
	}
	for text, wrong := range map[string]string{
		`{"title":"a/b"}`:            "title",
		`{"title":".hidden"}`:        "title",
		`{"title":"what?"}`:          "title",
		`{"mac":{"id":"shop"}}`:      "com.example.shop",
		`{"mac":{"output":"dmg"}}`:   "mac.output",
		`{"icon":"/tmp/icon.png"}`:   "inside the project",
		`{"linux":{"output":"app"}}`: "linux.output",
		`{"icon":"icon.ico"}`:        "PNG",
	} {
		if _, err := read(text); err == nil || !strings.Contains(err.Error(), wrong) {
			t.Errorf("%s: %v", text, err)
		}
	}
	if c, err := read(`{"title":"Ada & Çö 2.0","mac":{"id":"com.example.shop"}}`); err != nil || c.Mac.Output != Installer || !c.Set["mac.id"] || c.Set["mac.output"] {
		t.Errorf("%+v, %v", c, err)
	}
	// A new file only has the section if it is of use
	for window, has := range map[string]bool{Electron: true, WebView: false} {
		c := New()
		c.Window = window
		if err := Write(dir, c, true); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(filepath.Join(dir, File))
		if strings.Contains(string(b), `"electron": {`) != has {
			t.Errorf("%s: %s", window, b)
		}
		if c, err := Read(dir); err != nil || c.Electron != newElectron() {
			t.Errorf("%s: %+v, %v", window, c, err)
		}
	}
}
