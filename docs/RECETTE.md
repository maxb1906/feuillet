# Recette Feuillet sur VM Windows

À dérouler sur VM Windows 10 et 11, **toujours sur snapshot**. Copier `dist\windows-amd64\feuillet.exe` (ou l'archive de release) sur la VM.
Pour chaque ligne : ✅ conforme, ⚠️ réserve (noter), ❌ anomalie (noter la commande, le code de sortie, joindre les fichiers).

## Produit autonome et contrat suite v2 (réorganisation des suites)

| # | Vérification | Attendu | État |
|---|---|---|---|
| A1 | Archive de release seule (feuillet.exe + README FR/NL/EN + licences) sur un poste sans Casse | Fonctionne seule ; « À propos » : version 2.0.0, empreinte = `SHA256SUMS` | ☐ |
| A2 | `feuillet.exe suite info --json` | `"contract": "2"`, domaine `bureautique`, profil unique `controle` (lecture seule) | ☐ |
| A3 | `feuillet.exe suite run --profile controle --params p.json --out C:\t\o --data C:\t\d --lang nl` avec `{"dossier": "C:\\Docs"}` | NDJSON, `result.json` v2 avec résumé NL, constats de métadonnées ; rien d'écrit hors `C:\t` ; fichiers de `C:\Docs` inchangés | ☐ |
| A4 | Console Casse et console Établi avec `feuillet.exe` dans `outils\` | Feuillet proposé dans la section hors bilan « Bureautique » et lancé ; absent : section masquée, aucun bilan cassé | ☐ |
| A5 | `feuillet.exe watermark a.pdf --text X --dry-run` | Code 6 (simulation, rien n'est créé) | ☐ |

## Fonctions (reprises de la recette de Casse)

Matériel utile : VM Windows 10 et 11 **sans réseau** (carte désactivée), Process Monitor (Sysinternals), un PDF signé avec une carte eID belge, un PDF scanné, Tesseract 5 (UB Mannheim, licence Apache-2.0) copié dans `tesseract\` à côté de feuillet.exe.

| # | Vérification | Attendu | État |
|---|---|---|---|
| F1 | Lancer feuillet.exe (double-clic) sur Windows 10 et 11 | Fenêtre WebView2, badge « Hors ligne », langue du système (FR/NL/EN), changement de langue y compris le titre. **1er essai (2026-12-01) : fenêtre blanche** → correctif hôte, à revérifier. Si l'interface reste vide : relancer avec `set CASSE_DEVTOOLS=1` puis `feuillet.exe`, ouvrir F12 → Console et relever l'erreur ; un message « pas de réponse de l'hôte » doit apparaître après 15 s au lieu d'une page vide | ☐ |
| F2 | VM sans runtime WebView2 (Windows 10 LTSC) | Message clair « WebView2 absent » proposant le mode ligne de commande ; aucun plantage | ☐ |
| F3 | Glisser-déposer de fichiers depuis l'Explorateur sur la fenêtre (zone de page et barre de titre) | Fichiers ajoutés à la liste ; sinon noter le comportement (le bouton « Ajouter des fichiers… » reste la voie nominale) | ☐ |
| F4 | Boutons « Ajouter des fichiers… » (sélection multiple), « Analyser un dossier… », « Ouvrir » sur un fichier produit | Dialogues Windows natifs ; ouverture dans le lecteur PDF par défaut | ☐ |
| F5 | Fusion de 3 PDF dont un protégé (mot de passe saisi) | Récapitulatif, confirmation, nouveau fichier « … - fusion.pdf » protégé par le même mot de passe ; sources inchangées (comparer `Get-FileHash` avant/après) | ☐ |
| F6 | Relancer la même fusion | Nouveau nom « … - fusion (2).pdf » ; le premier fichier n'est pas modifié | ☐ |
| F7 | CLI : `feuillet.exe rotate a.pdf --angle 90 -o a.pdf` puis `-o existant.pdf` | Refus **code 7** (mauvaise utilisation, contrat v2 ; 4 avant la 2.0) dans les deux cas, aucun fichier modifié | ☐ |
| F8 | CLI dans `cmd` et PowerShell : `feuillet.exe merge a.pdf b.pdf -o c.pdf --yes`, `feuillet.exe text a.pdf`, `--json -` | Sortie dans la console appelante, accents corrects, codes de sortie 0/1/2 ; sans `--yes` ni terminal : refus, code 6 | ☐ |
| F9 | Ouvrir les PDF produits (fusion, protégé AES-256, filigrane, caviardé, PDF/A) dans Acrobat Reader et Edge | Lisibles, sans message de réparation ; mot de passe demandé pour le PDF protégé | ☐ |
| F10 | Caviarder un n° de registre national dans un PDF Word exporté | Zones noires, texte absent à la recherche Ctrl+F et au copier-coller dans Acrobat ; rapport « vérifié » | ☐ |
| F11 | Vérifier un PDF signé avec une carte eID belge (Acrobat ou DigiDoc) | Signataire, n° national (serialNumber), chaîne reconnue via la liste UE, niveau « qualifiée », « révocation non vérifiée » affiché | ☐ |
| F12 | OCR d'un scan (Tesseract dans `tesseract\`, langues fra/nld) | Module détecté (version, langues) ; PDF produit cherchable dans Acrobat, image d'origine intacte ; sans Tesseract : message clair, rien n'est téléchargé | ☐ |
| F13 | PDF/A-2b d'un PDF Word puis validation veraPDF (sur un autre poste) | Conforme si polices incorporées ; sinon non-conformités annoncées par Feuillet = celles de veraPDF | ☐ |
| F14 | Process Monitor filtré sur feuillet.exe pendant F1–F13 | Aucun chargement de ws2_32.dll / dnsapi.dll / winhttp.dll, aucune activité réseau (onglet Réseau vide) ; WebView2 (msedgewebview2.exe) : aucune requête réseau (page injectée, pas de serveur) | ☐ |
| F15 | Contrôle avant envoi d'un dossier contenant photos de smartphone, docx avec suivi des modifications, xlsx avec feuille masquée | GPS, auteurs, révisions, feuille masquée signalés ; « Nettoyer » produit des copies sans ces éléments (revérifier) | ☐ |
| F16 | Fichiers sur partage réseau mappé et chemin long (> 260 caractères) | Lecture et écriture des sorties fonctionnent (le partage est un chemin de fichiers, pas un accès réseau de Feuillet) | ☐ |
