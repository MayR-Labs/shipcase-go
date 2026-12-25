// Command gen builds the launcher and the window for every target into ../bin
package main

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/MayR-Labs/shipcase-go/internal/target"
)

func main() {
	tmp, err := os.MkdirTemp("", "shipcase-stubs-")
	check(err)
	defer os.RemoveAll(tmp)
	old, err := filepath.Glob(filepath.Join("bin", "*.gz"))
	check(err)
	for _, name := range old {
		check(os.Remove(name))
	}
	for _, t := range target.All {
		for _, program := range []string{"launcher", "window"} {
			flags := "-s -w"
			if program == "window" && t.OS == "windows" {
				flags += " -H windowsgui" // without a black box behind it
			}
			out := filepath.Join(tmp, program+"-"+t.String())
			cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags="+flags, "-o", out, "github.com/MayR-Labs/shipcase-go/cmd/"+program)
			cmd.Env = append(os.Environ(), "GOOS="+t.OS, "GOARCH="+t.Arch, "CGO_ENABLED=0")
			cmd.Stderr = os.Stderr
			check(cmd.Run())
			b, err := os.ReadFile(out)
			check(err)
			var buf bytes.Buffer
			z, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
			check(err)
			_, err = z.Write(b)
			check(err)
			check(z.Close())
			check(os.WriteFile(filepath.Join("bin", program+"-"+t.String()+".gz"), buf.Bytes(), 0o644))
			fmt.Printf("%-8s %-14s %.1f MB\n", program, t, float64(len(b))/1e6)
		}
	}
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
