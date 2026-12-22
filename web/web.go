// Package web embeds the dashboard served by every mode of mitoshi.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:static
var static embed.FS

//go:embed none
var none embed.FS

// HasDashboard tells whether `pnpm build` in web/ filled static before this binary was built.
func HasDashboard() bool {
	_, err := fs.Stat(static, "static/index.html")
	return err == nil
}

// FS returns the built dashboard, or a page that says how to get it when the binary was built without one.
func FS() fs.FS {
	if HasDashboard() {
		return under(static, "static")
	}
	return under(none, "none")
}

func under(files embed.FS, dir string) fs.FS {
	sub, err := fs.Sub(files, dir)
	if err != nil {
		panic(err)
	}
	return sub
}
