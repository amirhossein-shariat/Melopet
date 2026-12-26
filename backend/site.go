package main

import (
	"embed"
	"io/fs"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
)

// The public introduction page of the lab (melopetia.ir). It is built into the binary, so the
// deploy stays a single file. /api/... and /_/ are more specific routes and keep working.
//
//go:embed site
var siteFiles embed.FS

func registerSite(se *core.ServeEvent) {
	root, err := fs.Sub(siteFiles, "site")
	if err != nil {
		se.App.Logger().Error("site", "error", err.Error())
		return
	}
	se.Router.GET("/{path...}", apis.Static(root, false))
}
