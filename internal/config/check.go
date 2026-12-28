package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Problem is something that is wrong with an option
type Problem struct {
	Option  string `json:"option"` // such as mac.id
	Message string `json:"message"`
}

func (p Problem) Error() string { return p.Message }

// Check looks at the choices that need nothing but themselves to be judged. A
// flag can change them too.
func (c *Config) Check() error {
	var all []error
	for _, p := range c.Problems() {
		all = append(all, p)
	}
	return errors.Join(all...)
}

var (
	safeName        = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]*[a-z0-9])?$`)
	color           = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	macID           = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)
	nodeVersion     = regexp.MustCompile(`^v?\d+(\.\d+){0,2}$`)
	electronVersion = regexp.MustCompile(`^v?\d+\.\d+\.\d+[\w.-]*$`)
)

// Problems lists all that is wrong, for Check and for the page of shipcase
// configure, which shows each next to its option
func (c *Config) Problems() []Problem {
	var out []Problem
	add := func(wrong bool, option, format string, a ...any) {
		if wrong {
			out = append(out, Problem{option, fmt.Sprintf(format, a...)})
		}
	}
	oneOf := func(option, value string, choices []string) {
		add(!slices.Contains(choices, value), option, "%s can't be %q. Use one of: %s", option, value, strings.Join(choices, ", "))
	}
	outside := func(p string) bool { return !filepath.IsLocal(filepath.FromSlash(p)) }

	add(c.Name != "" && !safeName.MatchString(c.Name), "name", "the name %q can only have small letters, numbers, dots, dashes and underscores, and starts and ends with a letter or number", c.Name)
	t := c.Title
	add(strings.ContainsAny(t, `/:\<>"|?*`) || strings.HasPrefix(t, ".") || strings.HasSuffix(t, ".") || strings.TrimSpace(t) != t || len(t) > 200 || strings.ContainsFunc(t, unicode.IsControl),
		"title", `the title %q can't be the name of an app. Leave out / \ : < > " | ? and *, a dot at the start or end, and spaces around it`, t)
	add(c.Icon != "" && (outside(c.Icon) || !strings.EqualFold(filepath.Ext(c.Icon), ".png")), "icon", "icon should be a PNG file inside the project, and not %q", c.Icon)
	add(strings.ContainsAny(c.Version, "/\\: "), "version", "the version %q can't be part of a file name", c.Version)
	add(c.NodeVersion != "" && !nodeVersion.MatchString(c.NodeVersion), "nodeVersion", "nodeVersion should look like 24 or 24.1.0, and not %q", c.NodeVersion)
	add(c.Dist != "" && outside(c.Dist), "dist", "dist should be a folder inside the project, and not %q", c.Dist)
	add(c.Port < 1 || c.Port > 65535, "port", "%d is not a port. Use a number from 1 to 65535", c.Port)
	for _, l := range []struct {
		option string
		paths  []string
	}{{"persist", c.Persist}, {"include", c.Include}, {"exclude", c.Exclude}} {
		for _, p := range l.paths {
			add(p == "" || p == "." || outside(p), l.option, "%q should be a path inside the project", p)
		}
	}
	oneOf("window", c.Window, Windows)

	e := &c.Electron
	add(e.Version != "" && !electronVersion.MatchString(e.Version), "electron.version", "electron.version should look like 45.8.2, and not %q", e.Version)
	for _, n := range []struct {
		name       string
		value, min int
	}{{"width", e.Width, 100}, {"height", e.Height, 100}, {"minWidth", e.MinWidth, 0}, {"minHeight", e.MinHeight, 0}} {
		add(n.value < n.min || n.value > 10000, "electron."+n.name, "electron.%s can't be %d. Use a number of pixels from %d to 10000", n.name, n.value, n.min)
	}
	small := "electron: the window is %d by %d, which is smaller than its minWidth or minHeight"
	if e.MinWidth > e.Width {
		add(true, "electron.minWidth", small, e.Width, e.Height)
	} else {
		add(e.MinHeight > e.Height, "electron.minHeight", small, e.Width, e.Height)
	}
	add(e.BackgroundColor != "" && !color.MatchString(e.BackgroundColor), "electron.backgroundColor", "electron.backgroundColor should look like #1a2b3c, and not %q", e.BackgroundColor)

	oneOf("mac.output", c.Mac.Output, MacOutputs)
	add(c.Mac.ID != "" && !macID.MatchString(c.Mac.ID), "mac.id", "mac.id should look like com.example.shop, and not %q", c.Mac.ID)
	add(c.Mac.NotaryProfile != "" && c.Mac.SignIdentity == "", "mac.notaryProfile", "mac.notaryProfile needs mac.signIdentity too, because Apple only checks signed apps")
	oneOf("windows.output", c.Windows.Output, Outputs)
	oneOf("linux.output", c.Linux.Output, Outputs)
	return out
}
