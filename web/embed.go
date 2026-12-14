//go:build !dev

// Package web embeds the built dashboard (web/dist) into the Ymir binary.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Assets returns the dashboard files, or nil if they are not embedded.
func Assets() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil
	}
	return sub
}
