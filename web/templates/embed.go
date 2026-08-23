// Package templates embeds the Web UI HTML templates.
package templates

import "embed"

// FS contains the HTML templates used by internal/web.
//
//go:embed *.html
var FS embed.FS
