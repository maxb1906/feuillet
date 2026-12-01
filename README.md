# Feuillet

**Vos PDF et documents de bureau, traités sur votre ordinateur — jamais sur Internet.**

[Nederlands](README.nl.md) · [English](README.en.md) · Licence [GPL-3.0](LICENSE) · Windows 10 et 11 (x64 et ARM)

Fusionner deux PDF, compresser un scan trop lourd, retirer un numéro de registre national avant d'envoyer un document : ces gestes se font souvent sur un site web gratuit… qui reçoit alors une copie de vos documents. Pour un dossier patient, une pièce d'identité ou un document RH, c'est une **fuite de données** au sens du RGPD.

Feuillet fait tout cela **sur le poste, sans connexion** : aucune donnée ne sort de l'ordinateur.

## Ce que Feuillet sait faire

| Besoin | Fonction |
|---|---|
| Assembler, découper | fusion, découpe, extraction et réordonnancement de pages, rotation, images (scans, photos) → PDF |
| Protéger | chiffrement AES-256 par mot de passe, retrait d'un mot de passe connu, filigrane « COPIE » |
| Alléger | compression des images d'un PDF, redimensionnement |
| **Caviarder pour de vrai** | le texte est **supprimé** du PDF (pas seulement masqué par un rectangle noir) : n° de registre national, IBAN, e-mails, téléphones, termes choisis ; rapport de vérification |
| **Contrôler avant envoi** | sur un dossier entier : auteurs, commentaires, suivi des modifications, feuilles Excel masquées, **position GPS des photos** ; « Nettoyer » produit des copies propres |
| **Vérifier une signature eID** | intégrité d'un PDF signé avec une **carte d'identité belge**, chaîne de certificats, niveau « qualifiée » selon la liste de confiance européenne (eIDAS) |
| Archiver | conversion PDF/A-2b ; OCR (texte cherchable) avec le module facultatif Tesseract |
| Chercher | extraction de texte, recherche dans un lot de PDF |

## Les promesses

- **Zéro réseau, vérifié** : le programme ne contient aucune pile réseau. C'est contrôlé automatiquement à chaque version (`make zeronet`) et vérifiable avec Process Monitor. Le badge « Hors ligne » est affiché en permanence.
- **Jamais d'écrasement** : chaque opération crée un **nouveau fichier** (« … - fusion.pdf », « … - fusion (2).pdf »…) ; vos originaux ne sont jamais modifiés.
- **Rien à installer, aucun compte** : un seul fichier `feuillet.exe`, utilisable depuis une clé USB.
- **Signatures : honnête sur ses limites** — hors ligne, la révocation d'un certificat (OCSP/CRL) ne peut pas être vérifiée. Feuillet l'écrit en toutes lettres (« signature intègre, chaîne valide, révocation non vérifiée ») et n'affiche jamais « valide » tout court.

## Démarrer

1. Téléchargez `feuillet_<version>_windows_amd64.zip` (PC classique) ou `…_arm64.zip` (PC ARM) depuis la page des releases.
2. Décompressez et double-cliquez sur `feuillet.exe`. L'interface s'ouvre dans la langue de Windows (français, néerlandais ou anglais).
3. Glissez vos fichiers dans la fenêtre (ou « Ajouter des fichiers… »), choisissez l'opération, vérifiez le récapitulatif, confirmez.

Vérifier l'intégrité du téléchargement : `certutil -hashfile feuillet.exe SHA256`, à comparer à `SHA256SUMS`.

Interface : WebView2 de Microsoft Edge (présent sur Windows 10 et 11 à jour). La page est chargée en mémoire, sans serveur ni accès réseau.

### OCR (facultatif)

Pour rendre un scan cherchable, placez **Tesseract** (licence Apache-2.0, par ex. la version UB Mannheim) dans un dossier `tesseract\` à côté de `feuillet.exe`, avec les langues `fra` / `nld`. Feuillet ne télécharge jamais rien : sans Tesseract, un message l'explique.

## En ligne de commande

```bat
feuillet.exe merge a.pdf b.pdf -o c.pdf --yes
feuillet.exe redact contrat.pdf --preset rrn,iban
feuillet.exe check "C:\Dossier à envoyer" --recursive
feuillet.exe verify document-signe.pdf
feuillet.exe --help
```

Codes de sortie (contrat v2 des suites) : 0 OK · 1 avertissements · 2 problèmes · 3 erreur · 4 interrompu · 6 refusé · 7 mauvaise utilisation (dont : sortie qui écraserait un fichier existant).

## Pour les informaticiens

Feuillet est un **produit autonome**. Les consoles **Casse** et **Établi** le lancent s'il est présent dans leur dossier `outils\` (section « Bureautique ») ; la commande `feuillet.exe suite info --json` expose un seul profil, en lecture seule : `controle` (contrôle avant envoi d'un dossier, paramètre `dossier`).

Construction : `make all` (format, vet, tests, lint, zéro réseau, licences, compilation `windows/amd64` et `windows/arm64`). Go pur, `CGO_ENABLED=0`, module commun [`socle`](https://github.com/maxb1906/socle) v2. Composants tiers : [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md) (MIT/BSD/Apache uniquement ; ni MuPDF ni Ghostscript). Recette manuelle : [docs/RECETTE.md](docs/RECETTE.md).

Historique : Feuillet faisait partie de la suite Casse (`casse/feuillet`) jusqu'à la réorganisation des suites de décembre 2026 ; ce dépôt en reprend l'historique.
