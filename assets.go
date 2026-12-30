package stocks

import (
	"embed"

	"github.com/localitas/localitas-go/assets"
)

// staticFS is the app's own static files: the libraries its page and its
// chart widget load, vendored under static/lib, so neither needs a CDN.
//
//go:embed static
var staticFS embed.FS

var staticFiles = assets.Handler(staticFS)
