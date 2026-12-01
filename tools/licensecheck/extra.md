## Composants hors modules Go

| Composant | Utilisé par | Licence | Remarque |
|---|---|---|---|
| Go (bibliothèque standard) | tous | BSD-3-Clause | |
| Microsoft WebView2Loader.dll (embarqué par go-webview2) | Presse, Trame, Mire, Console, Feuillet | BSD-3-Clause (WebView2 SDK) | chargé en mémoire par le chargeur de go-webview2 |
| usb.ids (linux-usb.org) | Trame | BSD-3-Clause (double licence GPL-2.0+/BSD-3, branche BSD retenue, vérifiée sur linux-usb.org/usb-ids.html) | base embarquée, date affichée au rapport |
| Base OUI IEEE (MA-L) | Presse | données publiques du registre IEEE | constructeur des adresses MAC |
| Corpus EDID de test (linuxhw/EDID) | tests de Mire uniquement (non embarqué) | CC-BY-4.0 | attribution dans `casse/mire/internal/edid/testdata/corpus/README.md` |
| `third_party/webview2` (fork allégé de github.com/wailsapp/go-webview2 `pkg/edge`) | Feuillet | MIT | fichiers important `net/http` retirés (voir `third_party/webview2/README.md`) |
