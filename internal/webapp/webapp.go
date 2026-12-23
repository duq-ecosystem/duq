// Package webapp embeds and serves the built Mini App static files.
package webapp

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed all:dist
var files embed.FS

// Handler returns an HTTP handler serving the embedded Mini App files.
func Handler() (http.Handler, error) {
	sub, err := fs.Sub(files, "dist")
	if err != nil {
		return nil, err
	}
	return http.FileServerFS(sub), nil
}
