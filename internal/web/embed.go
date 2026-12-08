// Package web embeds and serves the single-page frontend.
package web

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed assets/*
var assetsFS embed.FS

// Handler serves the embedded SPA (index.html at "/").
func Handler() http.Handler {
	sub, err := fs.Sub(assetsFS, "assets")
	if err != nil {
		panic("web: " + err.Error())
	}
	return http.FileServer(http.FS(sub))
}
