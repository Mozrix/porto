package web

import "embed"

// FS embeds static assets, JSON data files, and HTML templates into the binary.
//
//go:embed assets data templates
var FS embed.FS
