# Licences tierces

Fichier généré par `go run ./tools/licensecheck -write` — ne pas éditer à la main (éditer `tools/licensecheck/extra.md`).

Feuillet est sous licence GPL-3.0 (`LICENSE`). Licences autorisées pour les composants tiers : MIT, BSD, Apache-2.0, ISC, MPL-2.0 (toutes compatibles avec la GPL-3.0). Interdites pour les composants tiers : AGPL (MuPDF, Ghostscript), GPL.

## Composants hors modules Go

| Composant | Utilisé par | Licence | Remarque |
|---|---|---|---|
| Go (bibliothèque standard) | tous | BSD-3-Clause | |
| Microsoft Edge WebView2 Runtime | Feuillet (interface graphique) | composant Windows (Microsoft), non redistribué | utilisé s'il est installé sur le poste ; le chargeur est réimplémenté en Go par go-webview2 (aucune DLL Microsoft embarquée, vérifié dans les exe) |
| `socle/third_party/webview2` (fork allégé de github.com/wailsapp/go-webview2 v1.0.22 : `pkg/edge`, `pkg/combridge`, `webviewloader`, `internal/w32`, dans le module github.com/maxb1906/socle/v2) | Feuillet | MIT (`third_party/webview2/LICENSE` du socle) | `net/http.StatusText` remplacé, `x/sys/windows` remplacé par `socle/winlite` |
| Profil ICC sRGB de Feuillet | Feuillet (PDF/A) | code maison | généré à partir des primaires IEC 61966-2.1, aucun profil tiers copié |
| Liste de confiance de l'UE (LOTL + listes nationales) | Feuillet (signatures) | données publiques de la Commission européenne et des États membres | base embarquée, date de génération affichée au rapport |
| Tesseract OCR | Feuillet (module facultatif, **non livré**) | Apache-2.0 | exe externe que l'utilisateur place à côté de Feuillet ; jamais téléchargé ni embarqué |

### Go — bibliothèque standard et runtime (LICENSE)

```
Copyright 2009 The Go Authors.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google LLC nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

## Modules Go liés dans les exécutables

| Module | Version | Licence |
|---|---|---|
| golang.org/x/image | v0.48.0 | BSD-3-Clause |

## Textes des licences

### golang.org/x/image (LICENSE)

```text
Copyright 2009 The Go Authors.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google LLC nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```
