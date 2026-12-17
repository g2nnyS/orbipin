package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var embedded embed.FS

// Dist returns the embedded dashboard build rooted at dist/.
func Dist() (fs.FS, error) {
	return fs.Sub(embedded, "dist")
}
