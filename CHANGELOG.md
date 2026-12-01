# Changelog

## 2.0.0 — à publier (réorganisation des suites)

- **Produit autonome** : dépôt propre (extrait de `casse/feuillet` avec son historique), page de releases propre, README utilisateur final FR/NL/EN (RGPD, eID). Toujours lançable depuis les consoles Casse et Établi s'il est présent dans `outils\`.
- **Codes de sortie (contrat v2 des suites)** : mauvaise utilisation, dont une sortie qui écraserait un fichier existant : **4 → 7** ; confirmation refusée ou `--dry-run` : **0 → 6**. Les scripts qui testaient `%ERRORLEVEL% == 4` doivent tester 7 (`--legacy-exit-codes` rétablit l'ancien code d'usage).
- `feuillet.exe suite info/run` : profil `controle` (contrôle avant envoi d'un dossier, lecture seule).
- Rapports marqués suite `feuillet` (au lieu de `casse`).
- `windows/arm64` ajouté.
- Code commun pris dans le module `socle` v2 ; garantie « zéro réseau » inchangée et contrôlée sur Feuillet **et** les paquets du socle qu'il importe.
