//go:build !darwin

package launch

import (
	"context"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
)

func inMacApp(string) bool                                     { return false }
func runMacApp(context.Context, *bundle.Bundle, options) error { return nil }
