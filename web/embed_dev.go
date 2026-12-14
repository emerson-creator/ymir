//go:build dev

package web

import "io/fs"

// In development (go run -tags dev) the dashboard is served by Vite, so
// nothing is embedded and the binary builds without running npm first.
func Assets() fs.FS { return nil }
