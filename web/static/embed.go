// Package static embeds the Web UI's local CSS and JavaScript assets.
package static

import "embed"

// FS contains the CSS and vanilla JavaScript assets used by internal/web.
//
//go:embed *.css *.js
var FS embed.FS
