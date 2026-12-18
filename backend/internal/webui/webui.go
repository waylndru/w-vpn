// Package webui embeds the built web UI (web/ is built into dist/ by the
// Docker build).
package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var files embed.FS

func FS() fs.FS {
	sub, _ := fs.Sub(files, "dist")
	return sub
}
