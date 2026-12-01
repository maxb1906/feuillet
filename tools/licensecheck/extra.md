## Composants hors modules Go

| Composant | Utilisé par | Licence | Remarque |
|---|---|---|---|
| Go (bibliothèque standard) | tous | BSD-3-Clause | |
| Microsoft Edge WebView2 Runtime | Presse, Trame, Mire, Console, Feuillet (interface graphique) | composant Windows (Microsoft), non redistribué | utilisé s'il est installé sur le poste ; le chargeur est réimplémenté en Go par go-webview2 (aucune DLL Microsoft embarquée, vérifié dans les exe) |
| usb.ids (linux-usb.org) | Trame | BSD-3-Clause (double licence GPL-2.0+/BSD-3, branche BSD retenue, vérifiée sur linux-usb.org/usb-ids.html) | base embarquée, date affichée au rapport |
| Base OUI IEEE (MA-L) | Presse | données publiques du registre IEEE | constructeur des adresses MAC |
| Corpus EDID de test (linuxhw/EDID) | tests de Mire uniquement (non embarqué) | CC-BY-4.0 | attribution dans `casse/mire/internal/edid/testdata/corpus/README.md` |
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
