// Package support holds the scripts that run inside a packed app
package support

import _ "embed"

//go:embed bootstrap.cjs
var Bootstrap []byte
