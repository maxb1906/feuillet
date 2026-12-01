// Commande feuillet : PDF et bureautique hors ligne (aucune pile réseau).
package main

import (
	"github.com/maxb1906/casse/feuillet"
	"github.com/maxb1906/casse/pkg/app"
	_ "github.com/maxb1906/casse/pkg/app/edgegui"
)

func main() { app.Main(feuillet.Tool()) }
