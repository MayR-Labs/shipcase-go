// Package target names the systems an app can be packed for.
package target

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"slices"
	"strings"
)

// Target is a system and processor, named the way Go names them
type Target struct{ OS, Arch string }

var All = []Target{
	{"linux", "amd64"}, {"linux", "arm64"},
	{"darwin", "amd64"}, {"darwin", "arm64"},
	{"windows", "amd64"},
}

var (
	osNames   = map[string]string{"linux": "linux", "darwin": "darwin", "mac": "darwin", "macos": "darwin", "windows": "windows", "win": "windows"}
	archNames = map[string]string{"x64": "amd64", "amd64": "amd64", "x86_64": "amd64", "arm64": "arm64", "aarch64": "arm64"}
)

// Host is the system shipcase is running on
func Host() Target { return Target{runtime.GOOS, runtime.GOARCH} }

// Parse reads names such as linux, mac-arm64 or windows-x64. A name without a
// processor means x64, except mac, which means both kinds of Mac. The name all
// means every target.
func Parse(names []string) ([]Target, error) {
	var out []Target
	for _, name := range names {
		if strings.EqualFold(strings.TrimSpace(name), "all") {
			return slices.Clone(All), nil
		}
		system, arch, hasArch := strings.Cut(strings.ToLower(strings.TrimSpace(name)), "-")
		o, ok := osNames[system]
		archs := []string{"amd64"}
		if o == "darwin" {
			archs = []string{"arm64", "amd64"}
		}
		if hasArch {
			archs = []string{archNames[arch]}
		}
		for _, a := range archs {
			t := Target{o, a}
			if !ok || !slices.Contains(All, t) {
				return nil, fmt.Errorf("%q is not a target. Use one of: %s", name, strings.Join(Names(), ", "))
			}
			if !slices.Contains(out, t) {
				out = append(out, t)
			}
		}
	}
	return out, nil
}

// Names lists every full target name
func Names() []string {
	var out []string
	for _, t := range All {
		out = append(out, t.String())
	}
	return out
}

func (t Target) String() string { return t.OS + "-" + t.NodeArch() }

// Label is the name for people
func (t Target) Label() string {
	return map[Target]string{
		{"linux", "amd64"}: "Linux", {"linux", "arm64"}: "Linux on ARM",
		{"darwin", "amd64"}: "Mac with Intel", {"darwin", "arm64"}: "Mac with Apple silicon",
		{"windows", "amd64"}: "Windows",
	}[t]
}

// RunsOn tells whether a computer of another kind can run programs for t.
// Macs with Apple silicon also run those for Intel.
func (t Target) RunsOn(host Target) bool {
	return t == host || t.OS == "darwin" && host == Target{"darwin", "arm64"}
}

// NodeArch is what Node calls the processor
func (t Target) NodeArch() string {
	if t.Arch == "amd64" {
		return "x64"
	}
	return t.Arch
}

// NodeOS is what Node calls the system
func (t Target) NodeOS() string {
	if t.OS == "windows" {
		return "win32"
	}
	return t.OS
}

// Ext is what the names of programs end with
func (t Target) Ext() string {
	if t.OS == "windows" {
		return ".exe"
	}
	return ""
}

// FileName names a packed program. It has no dots except in .exe, because
// macOS takes what follows the last one for a file type, and then can't open
// shop-1.2.3-darwin-x64.
func (t Target) FileName(name, version string) string {
	return strings.ReplaceAll(name+"-"+version, ".", "_") + "-" + t.String() + t.Ext()
}

// OfBinary tells which targets a compiled file is for, from its first bytes.
// It returns nothing for files that are not programs or libraries.
func OfBinary(head []byte) []Target {
	le, be := binary.LittleEndian, binary.BigEndian
	if len(head) < 64 {
		return nil
	}
	mac := func(cpu uint32) string {
		return map[uint32]string{0x01000007: "amd64", 0x0100000c: "arm64"}[cpu]
	}
	switch {
	case string(head[:4]) == "\x7fELF":
		arch := map[uint16]string{62: "amd64", 183: "arm64"}[le.Uint16(head[18:])]
		return []Target{{"linux", arch}}
	case le.Uint32(head) == 0xfeedfacf:
		return []Target{{"darwin", mac(le.Uint32(head[4:]))}}
	case be.Uint32(head) == 0xcafebabe && be.Uint32(head[4:]) < 16: // several in one file. Java classes start the same way
		var out []Target
		for i := range int(be.Uint32(head[4:])) {
			if at := 8 + i*20; at+4 <= len(head) {
				out = append(out, Target{"darwin", mac(be.Uint32(head[at:]))})
			}
		}
		return out
	case string(head[:2]) == "MZ":
		at := int(le.Uint32(head[60:]))
		if at < 0 || at+6 > len(head) || string(head[at:at+4]) != "PE\x00\x00" {
			return nil
		}
		arch := map[uint16]string{0x8664: "amd64", 0xaa64: "arm64"}[le.Uint16(head[at+4:])]
		return []Target{{"windows", arch}}
	}
	return nil
}
