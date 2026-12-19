//go:build !web_lite

package main

import (
	"net/http"

	"cups-web/frontend"
	"cups-web/internal/server"
)

func documentFrontend() http.Handler {
	return server.NewEmbeddedServer(frontend.FS)
}
