// Package web holds the page of shipcase configure, already built, so that
// people never need Node for it
package web

//go:generate sh -c "cd ui && npm ci && npm run build"

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Files is the built page: index.html and assets/
func Files() fs.FS {
	sub, _ := fs.Sub(dist, "dist")
	return sub
}
