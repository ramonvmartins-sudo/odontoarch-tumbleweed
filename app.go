package main

import (
	"context"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App guarda o contexto do runtime do Wails. Toda a lógica de negócio roda
// por trás da API HTTP (internal/httpapi), usada tanto pela janela desktop
// quanto por outros computadores na rede local — este struct fica reservado
// para funcionalidades que dependem especificamente do runtime nativo do
// Wails (ex: diálogos nativos de arquivo para o backup, na Fase 8).
type App struct {
	ctx context.Context
}

func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// OpenURL abre a URL no navegador padrão do sistema operacional. A janela
// desktop roda numa WebView embutida (WebKitGTK) que não expõe a ponte JS
// do Wails nas páginas servidas pelo nosso próprio servidor HTTP (necessário
// para a sessão de login funcionar — ver httpapi.BootstrapHandler), então
// abrir o navegador não pode ser feito a partir do JS do frontend. Em vez
// disso, o próprio backend chama a API nativa do Wails diretamente.
func (a *App) OpenURL(url string) {
	wailsruntime.BrowserOpenURL(a.ctx, url)
}

// Quit encerra o app — usado depois de uma restauração de backup ser staged
// (ver internal/backup.Service.StageRestore), porque trocar o banco de
// dados com o app ainda rodando não é seguro: a restauração só é aplicada
// de fato no próximo start (ver internal/db.ApplyPendingRestore), então o
// app precisa fechar agora para o usuário reabrir e concluir.
func (a *App) Quit() {
	wailsruntime.Quit(a.ctx)
}
