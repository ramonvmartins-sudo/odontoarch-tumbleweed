package main

import (
	"bytes"
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"odontoarch/internal/applog"
	"odontoarch/internal/appointments"
	"odontoarch/internal/auth"
	"odontoarch/internal/backup"
	"odontoarch/internal/billing"
	"odontoarch/internal/calendarsync"
	"odontoarch/internal/certificates"
	"odontoarch/internal/chart"
	"odontoarch/internal/contracts"
	"odontoarch/internal/db"
	"odontoarch/internal/documents"
	"odontoarch/internal/generalnotes"
	"odontoarch/internal/httpapi"
	"odontoarch/internal/implants"
	"odontoarch/internal/inventory"
	"odontoarch/internal/ortho"
	"odontoarch/internal/patients"
	"odontoarch/internal/pdf"
	"odontoarch/internal/prescriptions"
	"odontoarch/internal/procedures"
	"odontoarch/internal/quickactions"
	"odontoarch/internal/recalls"
	"odontoarch/internal/remotedocs"
	"odontoarch/internal/reports"
	"odontoarch/internal/seed"
	"odontoarch/internal/settings"
	"odontoarch/internal/treatments"
	"odontoarch/internal/updater"
	"odontoarch/internal/whatsapp"
)

//go:embed all:frontend/dist
var embeddedAssets embed.FS

// networkPort é a porta do servidor HTTP real: a janela desktop navega para
// http://127.0.0.1:<porta> (ver BootstrapHandler) e outros computadores da
// rede local acessam o mesmo servidor pelo IP da máquina.
const networkPort = 8420

func main() {
	seedFlag := flag.Bool("seed", false, "popular o banco com dados de teste (não faz nada se já houver pacientes cadastrados)")
	versionFlag := flag.Bool("versao", false, "mostrar a versão e sair (usado pela atualização automática para testar o binário novo)")
	flag.Parse()

	if *versionFlag {
		fmt.Println("OdontoArch", updater.Version)
		return
	}

	// Geração de bindings (wails build): o Wails executa este binário só
	// para ler as structs ligadas ao frontend (nenhuma, neste app). Sai antes
	// de abrir banco, porta 8420, log ou restauração de backup: a atualização
	// automática roda o build com o app aberto, e a porta estaria ocupada.
	if bindingsBuild {
		_ = wails.Run(&options.App{Title: "OdontoArch"})
		return
	}

	// Log em arquivo numa pasta fixa (ver internal/applog) — antes de tudo,
	// para que qualquer erro de inicialização já fique registrado.
	applog.Setup(updater.Version)
	defer applog.RecoverAndLog("main")

	// Se uma restauração de backup foi staged numa execução anterior (ver
	// internal/backup.Service.StageRestore + handleSystemQuit), aplica agora
	// — precisa ser antes de qualquer conexão com o banco ser aberta.
	if err := db.ApplyPendingRestore(); err != nil {
		log.Fatalf("erro ao aplicar restauração de backup pendente: %v", err)
	}

	conn, err := db.Open()
	if err != nil {
		log.Fatalf("erro ao abrir banco de dados: %v", err)
	}
	defer conn.Close()

	authSvc := auth.NewService(conn)
	patientsSvc := patients.NewService(conn)
	appointmentsSvc := appointments.NewService(conn)
	chartSvc := chart.NewService(conn)
	treatmentsSvc := treatments.NewService(conn)
	billingSvc := billing.NewService(conn)

	documentsDir, err := db.DocumentsDir()
	if err != nil {
		log.Fatalf("erro ao preparar diretório de documentos: %v", err)
	}
	documentsSvc := documents.NewService(conn, documentsDir)
	orthoSvc := ortho.NewService(conn)
	proceduresSvc := procedures.NewService(conn)
	inventorySvc := inventory.NewService(conn)
	recallsSvc := recalls.NewService(conn)
	reportsSvc := reports.NewService(conn)
	logoDir, err := db.LogoDir()
	if err != nil {
		log.Fatalf("erro ao preparar diretório de branding: %v", err)
	}
	settingsSvc := settings.NewService(conn, logoDir)
	calendarSyncSvc := calendarsync.NewService(conn, settingsSvc, authSvc, appointmentsSvc)
	restoreStagingDir, err := db.RestoreStagingDir()
	if err != nil {
		log.Fatalf("erro ao preparar diretório de staging de restauração: %v", err)
	}
	backupSvc := backup.NewService(conn, documentsDir, restoreStagingDir)
	certificatesSvc := certificates.NewService(conn)
	prescriptionsSvc := prescriptions.NewService(conn)
	generalNotesSvc := generalnotes.NewService(conn)
	implantsSvc := implants.NewService(conn)
	quickActionsSvc := quickactions.NewService(conn)
	contractTemplatesSvc := contracts.NewTemplateService(conn)
	contractInstancesSvc := contracts.NewInstanceService(conn, contractTemplatesSvc)

	whatsappSessionDir, err := db.WhatsAppSessionDir()
	if err != nil {
		log.Fatalf("erro ao preparar diretório de sessão do WhatsApp: %v", err)
	}
	whatsappMediaDir, err := db.WhatsAppMediaDir()
	if err != nil {
		log.Fatalf("erro ao preparar diretório de mídia do WhatsApp: %v", err)
	}
	whatsappSvc := whatsapp.NewService(conn, settingsSvc, patientsSvc, appointmentsSvc, whatsappSessionDir, whatsappMediaDir, networkPort)

	dataDir, err := db.DataDir()
	if err != nil {
		log.Fatalf("erro ao preparar diretório de dados: %v", err)
	}
	updaterSvc := updater.NewService(conn, dataDir, applog.Path())
	updaterSvc.SetBeforeInstall(whatsappSvc.KillOrphanSidecars)
	updaterSvc.SetWhatsAppHooks(updater.WhatsAppHooks{
		SidecarPath: whatsappSvc.SidecarPath,
		Pause:       whatsappSvc.PauseSidecar,
		Resume:      whatsappSvc.ResumeSidecar,
		State: func() string {
			st, err := whatsappSvc.Status()
			if err != nil {
				return "offline"
			}
			return st.Status
		},
	})
	remoteDocsSvc := remotedocs.NewService(conn, documentsSvc)

	if *seedFlag {
		err := seed.Run(seed.Deps{
			Auth:         authSvc,
			Patients:     patientsSvc,
			Appointments: appointmentsSvc,
			Chart:        chartSvc,
			Treatments:   treatmentsSvc,
			Billing:      billingSvc,
			Recalls:      recallsSvc,
			Ortho:        orthoSvc,
		})
		if err != nil {
			log.Printf("erro ao popular dados de teste: %v", err)
		}
	}

	frontendAssets, err := fs.Sub(embeddedAssets, "frontend/dist")
	if err != nil {
		log.Fatalf("erro ao montar assets do frontend: %v", err)
	}

	app := NewApp()

	handler, err := httpapi.NewHandler(httpapi.Deps{
		DB:                conn,
		Auth:              authSvc,
		Patients:          patientsSvc,
		Appointments:      appointmentsSvc,
		Chart:             chartSvc,
		Treatments:        treatmentsSvc,
		Billing:           billingSvc,
		Documents:         documentsSvc,
		Ortho:             orthoSvc,
		Procedures:        proceduresSvc,
		Inventory:         inventorySvc,
		Recalls:           recallsSvc,
		Reports:           reportsSvc,
		Settings:          settingsSvc,
		CalendarSync:      calendarSyncSvc,
		Backup:            backupSvc,
		Certificates:      certificatesSvc,
		Prescriptions:     prescriptionsSvc,
		GeneralNotes:      generalNotesSvc,
		Implants:          implantsSvc,
		QuickActions:      quickActionsSvc,
		ContractTemplates: contractTemplatesSvc,
		ContractInstances: contractInstancesSvc,
		WhatsApp:          whatsappSvc,
		Updater:           updaterSvc,
		RemoteDocs:        remoteDocsSvc,
		Assets:            frontendAssets,
		NetworkPort:       networkPort,
		OpenURL:           app.OpenURL,
		QuitApp:           app.Quit,
	})
	if err != nil {
		log.Fatalf("erro ao montar servidor HTTP: %v", err)
	}

	// Escuta em todas as interfaces para que outros computadores na mesma
	// rede local possam acessar o app pelo navegador. O app não faz nenhuma
	// chamada de rede externa — só aceita conexões de entrada na LAN.
	listener, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", networkPort))
	if err != nil {
		log.Fatalf("erro ao abrir porta %d: %v", networkPort, err)
	}
	go func() {
		if err := http.Serve(listener, httpapi.WithRequestLog(handler)); err != nil {
			log.Printf("servidor HTTP encerrado: %v", err)
		}
	}()

	// Sincronização periódica com o CalDAV, quando habilitado (ver
	// internal/calendarsync — vira no-op instantâneo se não estiver). Erros
	// são só logados: o servidor CalDAV ficar fora do ar não pode derrubar
	// o app nem travar nada mais.
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			if _, err := calendarSyncSvc.SyncAll(context.Background()); err != nil {
				log.Printf("caldav: erro na sincronização periódica: %v", err)
			}
		}
	}()

	// Geração automática do relatório semanal de consumo de estoque, no dia
	// da semana configurado em Estoque. Roda a cada hora (em vez de agendar
	// para o instante exato da meia-noite) e evita gerar duas vezes no mesmo
	// dia via LastReportGeneratedDate — assim funciona mesmo que o app não
	// esteja de pé o tempo todo.
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for {
			generateInventoryReportIfDue(inventorySvc)
			<-ticker.C
		}
	}()

	// Sobe o sidecar do WhatsApp (Baileys) em background — vira no-op com log
	// se o binário não estiver presente nesta instalação (ex: `wails dev`
	// sem ter buildado o sidecar). Encerrado no OnShutdown, abaixo.
	whatsappCtx, cancelWhatsApp := context.WithCancel(context.Background())
	whatsappSvc.Start(whatsappCtx)

	// Atualização automática pelo GitHub (ver internal/updater): verifica
	// alguns segundos depois de abrir e, se houver versão nova, compila em
	// segundo plano. A versão nova vale quando o app for reaberto.
	updaterCtx, cancelUpdater := context.WithCancel(context.Background())
	updaterSvc.Start(updaterCtx)

	// Documentos enviados pela clínica de radiologia na página de upload
	// remoto (ver internal/remotedocs): baixa no boot, se estiver
	// configurado. O frontend mostra o diálogo de confirmação depois.
	go func() {
		defer applog.RecoverAndLog("upload remoto")
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		if err := remoteDocsSvc.Sync(ctx); err != nil {
			log.Printf("upload remoto: sincronização do início falhou: %v", err)
		}
	}()

	// Lembrete automático de consulta e mensagem automática de aniversário,
	// quando habilitados em Configurações (internal/whatsapp.SendDueReminders
	// e SendDueBirthdayMessages viram no-op se estiverem desabilitados ou se
	// o WhatsApp não estiver conectado). Rodam uma vez imediatamente no
	// startup — é isso que garante o catch-up: se o app ficou fechado na
	// hora programada, o pendente sai assim que reabre, sem precisar de
	// nenhum tratamento especial — e depois a cada 2 minutos.
	go func() {
		ticker := time.NewTicker(2 * time.Minute)
		defer ticker.Stop()
		for {
			if sent, err := whatsappSvc.SendDueReminders(); err != nil {
				log.Printf("whatsapp: erro ao verificar lembretes de consulta: %v", err)
			} else if sent > 0 {
				log.Printf("whatsapp: %d lembrete(s) de consulta enviado(s)", sent)
			}
			if sent, err := whatsappSvc.SendDueBirthdayMessages(); err != nil {
				log.Printf("whatsapp: erro ao verificar mensagens de aniversário: %v", err)
			} else if sent > 0 {
				log.Printf("whatsapp: %d mensagem(ns) de aniversário enviada(s)", sent)
			}
			<-ticker.C
		}
	}()

	err = wails.Run(&options.App{
		Title:  "OdontoArch",
		Width:  1280,
		Height: 832,
		// Janela com a moldura do sistema (minimizar, maximizar, fechar) e
		// aberta maximizada: em notebooks com tela menor que 1280x832 (ou com
		// zoom do Windows), a janela centralizada ficava com a barra de
		// título fora da tela, sem os botões.
		Frameless:        false,
		WindowStartState: options.Maximised,
		MinWidth:         900,
		MinHeight:        600,
		AssetServer: &assetserver.Options{
			Handler: httpapi.BootstrapHandler(networkPort),
		},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		OnStartup:        app.startup,
		OnShutdown: func(ctx context.Context) {
			_ = listener.Close()
			whatsappSvc.Stop()
			cancelWhatsApp()
			cancelUpdater()
		},
	})

	if err != nil {
		log.Printf("erro do Wails: %v", err)
	}
	log.Printf("==== OdontoArch encerrado ====")
}

// generateInventoryReportIfDue gera e salva em disco o PDF de consumo de
// estoque dos últimos 7 dias, se hoje for o dia da semana configurado e o
// relatório ainda não tiver sido gerado hoje. Erros são só logados — mesma
// postura do resto dos jobs periódicos deste arquivo (ex: sincronização
// CalDAV), que não podem derrubar o app.
func generateInventoryReportIfDue(inventorySvc *inventory.Service) {
	weekday, err := inventorySvc.GetReportWeekday()
	if err != nil {
		log.Printf("estoque: erro ao ler dia do relatório: %v", err)
		return
	}
	if int(time.Now().Weekday()) != weekday {
		return
	}

	today := time.Now().Format("2006-01-02")
	last, err := inventorySvc.LastReportGeneratedDate()
	if err != nil {
		log.Printf("estoque: erro ao ler última geração do relatório: %v", err)
		return
	}
	if last == today {
		return
	}

	from := time.Now().AddDate(0, 0, -7).Format("2006-01-02")
	toExclusive := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	rows, err := inventorySvc.ConsumptionSince(from+"T00:00:00Z", toExclusive+"T00:00:00Z")
	if err != nil {
		log.Printf("estoque: erro ao calcular consumo semanal: %v", err)
		return
	}

	var buf bytes.Buffer
	if err := pdf.RenderInventoryConsumption(&buf, pdf.InventoryConsumptionData{From: from, To: today, Rows: rows}); err != nil {
		log.Printf("estoque: erro ao gerar PDF de consumo: %v", err)
		return
	}

	reportsDir, err := db.ReportsDir("inventory")
	if err != nil {
		log.Printf("estoque: erro ao preparar pasta de relatórios: %v", err)
		return
	}
	filename := filepath.Join(reportsDir, fmt.Sprintf("consumo-%s.pdf", today))
	if err := os.WriteFile(filename, buf.Bytes(), 0o600); err != nil {
		log.Printf("estoque: erro ao salvar PDF de consumo: %v", err)
		return
	}

	if err := inventorySvc.SetLastReportGeneratedDate(today); err != nil {
		log.Printf("estoque: erro ao registrar geração do relatório: %v", err)
		return
	}
	log.Printf("estoque: relatório semanal de consumo gerado em %s", filename)
}
