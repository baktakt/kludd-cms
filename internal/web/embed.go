// Package web embeds the minimal admin landing page.
package web

import "embed"

// FS holds static files served at /.
//
//go:embed index.html
var FS embed.FS
