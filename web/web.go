// Package web embeds the dashboard served by every mode of mitoshi.
package web

import (
	"embed"
	"io/fs"
	"log"
	"sync"
)

//go:embed all:static
var static embed.FS

var warnOnce sync.Once

// FS returns the built dashboard; `pnpm build` in web/ fills static before go build, and a build without it logs one loud warning.
func FS() fs.FS {
	sub, err := fs.Sub(static, "static")
	if err != nil {
		panic(err)
	}
	warnOnce.Do(func() {
		if _, err := fs.Stat(sub, "index.html"); err != nil {
			log.Print("mitoshi: this binary has no dashboard (web/static/index.html is missing); run `pnpm build` in web/ before `go build`, or use a release")
		}
	})
	return sub
}
