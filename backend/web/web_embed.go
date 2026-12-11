//go:build embed_ui

package web

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed dist
var embeddedUI embed.FS

var staticFiles = http.FileServerFS(uiFiles())

func uiFiles() fs.FS {
	files, err := fs.Sub(embeddedUI, "dist")

	if err != nil {
		panic(err)
	}

	return files
}
