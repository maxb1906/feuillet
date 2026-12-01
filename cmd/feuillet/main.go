// Commande feuillet : PDF et bureautique hors ligne (aucune pile réseau).
package main

import (
	"github.com/maxb1906/feuillet"
	"github.com/maxb1906/socle/v2/app"
	_ "github.com/maxb1906/socle/v2/app/edgegui"
)

func main() { app.Main(feuillet.Tool()) }
