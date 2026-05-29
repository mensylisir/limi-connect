// Package webui provides an embedded admin dashboard.
package webui

import "embed"

//go:embed index.html
var FS embed.FS
