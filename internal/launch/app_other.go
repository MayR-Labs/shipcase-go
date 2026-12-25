//go:build !darwin

package launch

import (
	"errors"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
)

var errNoApp = errors.New("this system has no such apps")

func inApp(string) bool                            { return false }
func programIn(*bundle.Bundle, string) string      { return "" }
func appPath(*bundle.Bundle) (string, error)       { return "", errNoApp }
func makeApp(*bundle.Bundle, string, string) error { return errNoApp }
func openApp(*bundle.Bundle, string) error         { return errNoApp }
func deleteApp(*bundle.Bundle, string) error       { return errNoApp }
