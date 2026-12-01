## Composants hors modules Go

| Composant | Utilisé par | Licence | Remarque |
|---|---|---|---|
| Go (bibliothèque standard) | tous | BSD-3-Clause | |
| Microsoft WebView2Loader.dll (embarqué par go-webview2) | Presse, Trame, Mire, Console, Feuillet | BSD-3-Clause (WebView2 SDK) | chargé en mémoire par le chargeur de go-webview2 |
| `third_party/webview2` (fork allégé de github.com/wailsapp/go-webview2 `pkg/edge`) | Feuillet | MIT | fichiers important `net/http` retirés (voir `third_party/webview2/README.md`) |
