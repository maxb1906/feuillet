// Package loc enregistre les catalogues FR/NL/EN de Feuillet.
package loc

import (
	"embed"

	"github.com/maxb1906/socle/v2/i18n"
)

//go:embed locales/*.json
var fsys embed.FS

func init() { i18n.MustLoad(fsys, "locales", "feuillet") }
