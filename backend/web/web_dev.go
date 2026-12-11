//go:build !embed_ui

package web

import "net/http"

var staticFiles = http.NotFoundHandler()
