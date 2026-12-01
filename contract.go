package feuillet

import (
	"github.com/maxb1906/socle/v2/app"
	"github.com/maxb1906/socle/v2/report"
	"github.com/maxb1906/socle/v2/suite"
)

// contract décrit l'interface machine de Feuillet (contrat suite v2).
// Feuillet est un produit autonome, hors bilan : les consoles le lancent
// (section « Bureautique ») et peuvent lui demander le seul profil sans
// écriture, le contrôle avant envoi d'un dossier (métadonnées, GPS,
// auteurs, révisions, feuilles masquées). Aucun fichier n'est lu tant
// qu'aucun dossier n'est donné ; rien n'est jamais modifié.
func contract() *app.Contract {
	return &app.Contract{Domain: "bureautique", Scope: suite.ScopeMachine, Profiles: []app.Profile{{
		Profile: suite.Profile{ID: "controle",
			Label: suite.T3("Contrôle avant envoi d'un dossier", "Controle vóór verzending van een map", "Pre-send check of a folder"),
			Admin: suite.AdminNo, DurationS: 30,
			Params: map[string]any{"dossier": "", "recursif": false},
			Footprint: suite.T3("Lecture seule des fichiers du dossier choisi ; aucun accès réseau, aucune modification.",
				"Alleen lezen van de bestanden in de gekozen map; geen netwerktoegang, geen wijzigingen.",
				"Read-only access to the files of the chosen folder; no network access, no changes.")},
		Run: func(c *app.Context, req *suite.Request) (*report.Report, error) {
			dir := req.Param("dossier", "")
			if dir == "" {
				r := c.NewReport("feuillet.report.check")
				r.Add(report.Finding{Code: "feuillet.check.nofolder", Severity: report.SevInfo, Title: c.T("feuillet.check.nofolder")})
				return r, nil
			}
			r, _, err := CheckReport(c, []string{dir}, req.Param("recursif", "") == "true")
			return r, err
		},
	}}}
}
