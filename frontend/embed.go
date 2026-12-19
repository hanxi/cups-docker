//go:build !web_lite

package frontend

import "embed"

//go:embed dist/**
var FS embed.FS
