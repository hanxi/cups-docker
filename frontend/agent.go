//go:build cups_agent

package frontend

import "embed"

// The hardware agent never serves browser assets.
var FS embed.FS
