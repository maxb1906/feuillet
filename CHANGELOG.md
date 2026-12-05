# Changelog

## 2.1.0 — à publier

- **Signature eID** : `sign` (PAdES B-B, CMS détaché SHA-256/SHA-384, signingCertificateV2) par CNG avec le certificat « Signature » de la carte ; PIN demandé par Windows après la confirmation ; signature revérifiée avant écriture ; `sign --list`.
- **Formulaires** : `form fields`, `form fill --valeurs v.json` (texte, cases, radios, listes ; XFA dynamique refusé) ; mise à jour incrémentale, signatures existantes conservées.
- **Comparaison** : `compare a.pdf b.pdf` (code 0 identiques, 1 différences).
- **Office → PDF** : `convert` avec LibreOffice portable facultatif (`libreoffice\`).
- Interface : onglet « Formulaires et signature », cartes Comparer et Convertir.
- **Allemand** : interface, rapports et README en allemand (`--lang de`, détection de Windows en allemand) ; nécessite le socle v2.1.
- Archives de release `feuillet-<version>-windows-<arch>.zip` (`make release`), pour winget et Scoop.

## 2.0.0 — à publier (réorganisation des suites)

- **Produit autonome** : dépôt propre (extrait de `casse/feuillet` avec son historique), page de releases propre, README utilisateur final FR/NL/EN (RGPD, eID). Toujours lançable depuis les consoles Casse et Établi s'il est présent dans `outils\`.
- **Codes de sortie (contrat v2 des suites)** : mauvaise utilisation, dont une sortie qui écraserait un fichier existant : **4 → 7** ; confirmation refusée ou `--dry-run` : **0 → 6**. Les scripts qui testaient `%ERRORLEVEL% == 4` doivent tester 7 (`--legacy-exit-codes` rétablit l'ancien code d'usage).
- `feuillet.exe suite info/run` : profil `controle` (contrôle avant envoi d'un dossier, lecture seule).
- Rapports marqués suite `feuillet` (au lieu de `casse`).
- `windows/arm64` ajouté.
- Code commun pris dans le module `socle` v2 ; garantie « zéro réseau » inchangée et contrôlée sur Feuillet **et** les paquets du socle qu'il importe.
