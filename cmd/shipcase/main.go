// Command shipcase packs a Next.js app into one program for each system.
// Build it from a clone:
//
//	go generate ./internal/stubs && go install ./cmd/shipcase
package main

import (
	"os"

	"github.com/MayR-Labs/shipcase-go/internal/cli"
)

func main() { os.Exit(cli.Run()) }
