// Package web embeds the built SvelteKit frontend.
package web

import "embed"

//go:embed all:frontend_dist
var Dist embed.FS
