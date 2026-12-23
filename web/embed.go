package web

import "embed"

// Files holds the dashboard UI that is baked into the executable.
//
//go:embed index.html app.js style.css
var Files embed.FS
