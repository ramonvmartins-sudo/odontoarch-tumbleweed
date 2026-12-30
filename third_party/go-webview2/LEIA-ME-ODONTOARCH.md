# Cópia corrigida do go-webview2 v1.0.22

Cópia do módulo `github.com/wailsapp/go-webview2` v1.0.22 (licença MIT, em
LICENSE), usada pelo `replace` do go.mod. O Wails v2.13.0 (e até o v2.17.7)
ainda depende desta versão.

Mudanças, só em `pkg/edge/chromium.go`:

- `Chromium.Focus`: uma falha do `MoveFocus` vai para o log em vez de encerrar
  o app (`os.Exit(1)` dentro de `errorCallback`). Era o que fechava o
  OdontoArch no Windows quando a janela voltava a ter foco depois do diálogo
  de escolher arquivo. O Wails fez a mesma correção no módulo novo
  `github.com/wailsapp/wails/webview2` (v1.0.26+, wailsapp/wails#4158).
- `globalErrorHandler`: a mensagem do erro vai para o log (antes ia para o
  stdout, que não existe num app de janela no Windows).

Quando o Wails v2 passar a usar uma versão com essa correção, apague esta
pasta e o `replace`.
