// Package web embeds the dashboard served by every mode of versatile-actions.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:static
var static embed.FS

// FS returns the built dashboard; `pnpm build` in web/ fills static before go build.
func FS() fs.FS {
	sub, err := fs.Sub(static, "static")
	if err != nil {
		panic(err)
	}
	return sub
}
