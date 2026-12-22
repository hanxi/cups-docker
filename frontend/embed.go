//go:build !cups_agent

package frontend

import "embed"

// The native converter also needs this face in Go-only builds.
//
//go:embed dist/** dist/docconvert/NotoSansSC.ttf*
var FS embed.FS
