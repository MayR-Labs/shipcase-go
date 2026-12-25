// Command launcher is the front of every packed app. It does nothing by
// itself: shipcase adds an app behind it.
package main

import (
	"os"

	"github.com/MayR-Labs/shipcase-go/internal/launch"
)

func main() { os.Exit(launch.Main()) }
