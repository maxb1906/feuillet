# CLAUDE.md — Feuillet

Boîte à outils PDF et bureautique **hors ligne** pour utilisateurs finaux (RGPD). Produit autonome, lançable depuis les consoles Casse et Établi.

- Module `github.com/maxb1906/feuillet`, Go pur, `CGO_ENABLED=0`, GPL-3.0 ; code commun `github.com/maxb1906/socle/v2` (`app`, `app/edgegui`, `report`, `safety`, `i18n`, `winlite`, `suite`), `replace ../socle` tant que le socle v2 n'est pas publié.
- **Zéro réseau, non négociable** : `make zeronet` doit passer (aucun `net`, `net/*`, `x/net`, `crypto/tls`, `crypto/x509`, wails, `x/sys/windows` dans l'arbre, Windows et Linux, amd64 et arm64). Toute nouvelle dépendance (y compris du socle) est vérifiée par ce contrôle.
- Ne jamais écraser un fichier : chaque opération écrit un nouveau fichier, via `socle/safety` (simulation → récapitulatif → confirmation → journal).
- Dépendances tierces MIT/BSD/Apache/ISC/MPL uniquement (`make licenses`) ; jamais MuPDF ni Ghostscript (AGPL).
- Interface et messages FR / NL / EN (`internal/loc/locales`), aucune chaîne utilisateur en dur.
- Contrat suite v2 : profil `controle` (lecture seule) ; `TestSuiteConformance`.
- Code Windows validé par compilation ; ce qui n'est vérifiable que sous Windows va dans `docs/RECETTE.md`.
- Avant de pousser : `make all`.
