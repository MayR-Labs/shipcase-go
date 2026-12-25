// Package stubs holds the ready-built launcher and window for every target, so that
// packing an app needs no Go. Build them before shipcase itself:
//
//	go generate ./internal/stubs
package stubs

import (
	"bytes"
	"compress/gzip"
	"embed"
	"fmt"
	"io"

	"github.com/MayR-Labs/shipcase-go/internal/target"
)

//go:generate go run ./gen
//go:embed bin
var bin embed.FS

// Launcher returns the launcher for a target
func Launcher(t target.Target) ([]byte, error) { return read("launcher", t) }

// Window returns the program that shows an app in the system's web view
func Window(t target.Target) ([]byte, error) { return read("window", t) }

func read(name string, t target.Target) ([]byte, error) {
	b, err := bin.ReadFile("bin/" + name + "-" + t.String() + ".gz")
	if err != nil {
		return nil, fmt.Errorf("this shipcase was built without the %s for %s. In its source, run go generate ./internal/stubs and build it again", name, t)
	}
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(z)
}
