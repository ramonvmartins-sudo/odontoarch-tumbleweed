package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"io/fs"
	"net/http"
	"time"

	"odontoarch/internal/appointments"
	"odontoarch/internal/auth"
	"odontoarch/internal/backup"
	"odontoarch/internal/billing"
	"odontoarch/internal/calendarsync"
	"odontoarch/internal/certificates"
	"odontoarch/internal/chart"
	"odontoarch/internal/contracts"
	"odontoarch/internal/documents"
	"odontoarch/internal/generalnotes"
	"odontoarch/internal/implants"
	"odontoarch/internal/inventory"
	"odontoarch/internal/ortho"
	"odontoarch/internal/patients"
	"odontoarch/internal/prescriptions"
	"odontoarch/internal/procedures"
	"odontoarch/internal/quickactions"
	"odontoarch/internal/recalls"
	"odontoarch/internal/remotedocs"
	"odontoarch/internal/reports"
	"odontoarch/internal/settings"
	"odontoarch/internal/treatments"
	"odontoarch/internal/updater"
	"odontoarch/internal/whatsapp"
)

const sessionCookieName = "oa_session"

type Deps struct {
	DB                *sql.DB
	Auth              *auth.Service
	Patients          *patients.Service
	Appointments      *appointments.Service
	Chart             *chart.Service
	Treatments        *treatments.Service
	Billing           *billing.Service
	Documents         *documents.Service
	Ortho             *ortho.Service
	Procedures        *procedures.Service
	Inventory         *inventory.Service
	Recalls           *recalls.Service
	Reports           *reports.Service
	Settings          *settings.Service
	CalendarSync      *calendarsync.Service
	Backup            *backup.Service
	Certificates      *certificates.Service
	Prescriptions     *prescriptions.Service
	GeneralNotes      *generalnotes.Service
	Implants          *implants.Service
	QuickActions      *quickactions.Service
	ContractTemplates *contracts.TemplateService
	ContractInstances *contracts.InstanceService
	WhatsApp          *whatsapp.Service
	Updater           *updater.Service
	RemoteDocs        *remotedocs.Service
	Assets            fs.FS // já apontando para a raiz do build do frontend (ex: frontend/dist)
	NetworkPort       int
	OpenURL           func(url string) // abre a URL no navegador nativo do SO (ver App.OpenURL)
	QuitApp           func()           // encerra o app (ver App.Quit) — usado após staging de restauração de backup
}

type Handler struct {
	deps      Deps
	mux       *http.ServeMux
	pdfTokens *pdfTokenStore
}

// NewHandler monta o handler HTTP único usado tanto pela janela desktop do
// Wails (via AssetServer.Handler) quanto pelo listener TCP exposto na rede
// local — o mesmo código atende os dois casos.
func NewHandler(deps Deps) (http.Handler, error) {
	h := &Handler{deps: deps, mux: http.NewServeMux(), pdfTokens: newPDFTokenStore()}

	h.mux.HandleFunc("GET /api/auth/status", h.handleAuthStatus)
	h.mux.HandleFunc("POST /api/auth/setup", h.handleAuthSetup)
	h.mux.HandleFunc("POST /api/auth/login", h.handleAuthLogin)
	h.mux.HandleFunc("POST /api/auth/logout", h.requireAuth(h.handleAuthLogout))
	h.mux.HandleFunc("GET /api/auth/me", h.requireAuth(h.handleAuthMe))
	h.mux.HandleFunc("GET /api/network/info", h.requireAuth(h.handleNetworkInfo))

	h.mux.HandleFunc("GET /api/users", h.requireAuth(h.handleUsersList))
	h.mux.HandleFunc("POST /api/users", h.requireAuth(h.handleUserCreate))
	h.mux.HandleFunc("PUT /api/users/{userId}", h.requireAuth(h.handleUserUpdateProfile))
	h.mux.HandleFunc("DELETE /api/users/{userId}", h.requireAuth(h.handleUserDelete))

	h.mux.HandleFunc("GET /api/patients", h.requireAuth(h.handlePatientsList))
	h.mux.HandleFunc("POST /api/patients", h.requireAuth(h.handlePatientCreate))
	h.mux.HandleFunc("GET /api/patients/{id}", h.requireAuth(h.handlePatientGet))
	h.mux.HandleFunc("PUT /api/patients/{id}", h.requireAuth(h.handlePatientUpdate))
	h.mux.HandleFunc("DELETE /api/patients/{id}", h.requireAuth(h.handlePatientDelete))

	h.mux.HandleFunc("GET /api/appointments", h.requireAuth(h.handleAppointmentsList))
	h.mux.HandleFunc("POST /api/appointments", h.requireAuth(h.handleAppointmentCreate))
	h.mux.HandleFunc("GET /api/appointments/{id}", h.requireAuth(h.handleAppointmentGet))
	h.mux.HandleFunc("PUT /api/appointments/{id}", h.requireAuth(h.handleAppointmentUpdate))
	h.mux.HandleFunc("DELETE /api/appointments/{id}", h.requireAuth(h.handleAppointmentDelete))

	h.mux.HandleFunc("GET /api/patients/{id}/chart", h.requireAuth(h.handleChartGet))
	h.mux.HandleFunc("POST /api/patients/{id}/chart", h.requireAuth(h.handleChartCreate))
	h.mux.HandleFunc("POST /api/patients/{id}/chart/batch", h.requireAuth(h.handleChartBatchCreate))
	h.mux.HandleFunc("DELETE /api/chart/{entryId}", h.requireAuth(h.handleChartEntryDelete))

	h.mux.HandleFunc("GET /api/patients/{id}/general-notes", h.requireAuth(h.handleGeneralNotesList))
	h.mux.HandleFunc("POST /api/patients/{id}/general-notes/batch", h.requireAuth(h.handleGeneralNotesBatchCreate))
	h.mux.HandleFunc("DELETE /api/general-notes/{noteId}", h.requireAuth(h.handleGeneralNoteDelete))

	h.mux.HandleFunc("GET /api/patients/{id}/implant-points", h.requireAuth(h.handleImplantPointsGet))
	h.mux.HandleFunc("POST /api/patients/{id}/implant-points/batch", h.requireAuth(h.handleImplantPointsBatchCreate))
	h.mux.HandleFunc("DELETE /api/implant-points/{entryId}", h.requireAuth(h.handleImplantPointDelete))

	h.mux.HandleFunc("GET /api/quick-actions", h.requireAuth(h.handleQuickActionsList))
	h.mux.HandleFunc("POST /api/quick-actions", h.requireAuth(h.handleQuickActionCreate))
	h.mux.HandleFunc("DELETE /api/quick-actions/{id}", h.requireAuth(h.handleQuickActionDelete))

	h.mux.HandleFunc("GET /api/document-templates", h.requireAuth(h.handleDocumentTemplatesList))
	h.mux.HandleFunc("POST /api/document-templates", h.requireAuth(h.handleDocumentTemplateCreate))
	h.mux.HandleFunc("PUT /api/document-templates/{templateId}", h.requireAuth(h.handleDocumentTemplateUpdate))
	h.mux.HandleFunc("DELETE /api/document-templates/{templateId}", h.requireAuth(h.handleDocumentTemplateDelete))
	h.mux.HandleFunc("GET /api/patients/{id}/contracts", h.requireAuth(h.handlePatientContractsList))
	h.mux.HandleFunc("POST /api/patients/{id}/contracts", h.requireAuth(h.handlePatientContractCreate))
	h.mux.HandleFunc("POST /api/contracts/{contractId}/pdf/open", h.requireAuth(h.handleContractPDFOpen))

	h.mux.HandleFunc("GET /api/patients/{id}/treatment-plans", h.requireAuth(h.handleTreatmentPlansList))
	h.mux.HandleFunc("POST /api/patients/{id}/treatment-plans", h.requireAuth(h.handleTreatmentPlanCreate))
	h.mux.HandleFunc("PUT /api/treatment-plans/{planId}", h.requireAuth(h.handleTreatmentPlanUpdate))
	h.mux.HandleFunc("POST /api/treatment-plans/{planId}/retroactive", h.requireAuth(h.handleTreatmentPlanApplyRetroactive))
	h.mux.HandleFunc("DELETE /api/treatment-plans/{planId}", h.requireAuth(h.handleTreatmentPlanDelete))
	h.mux.HandleFunc("POST /api/treatment-plans/{planId}/items", h.requireAuth(h.handleTreatmentItemCreate))
	h.mux.HandleFunc("PUT /api/treatment-items/{itemId}", h.requireAuth(h.handleTreatmentItemUpdate))
	h.mux.HandleFunc("DELETE /api/treatment-items/{itemId}", h.requireAuth(h.handleTreatmentItemDelete))
	h.mux.HandleFunc("POST /api/treatment-items/{itemId}/complete", h.requireAuth(h.handleTreatmentItemComplete))
	h.mux.HandleFunc("POST /api/patients/{id}/treatment-items", h.requireAuth(h.handlePatientTreatmentItemQuickAdd))

	h.mux.HandleFunc("GET /api/procedures", h.requireAuth(h.handleProceduresList))
	h.mux.HandleFunc("POST /api/procedures", h.requireAuth(h.handleProcedureCreate))
	h.mux.HandleFunc("PUT /api/procedures/{procedureId}", h.requireAuth(h.handleProcedureUpdate))
	h.mux.HandleFunc("DELETE /api/procedures/{procedureId}", h.requireAuth(h.handleProcedureDelete))
	h.mux.HandleFunc("GET /api/procedures/{procedureId}/products", h.requireAuth(h.handleProcedureProductsList))
	h.mux.HandleFunc("PUT /api/procedures/{procedureId}/products", h.requireAuth(h.handleProcedureProductsUpdate))

	h.mux.HandleFunc("GET /api/inventory/products", h.requireAuth(h.handleProductsList))
	h.mux.HandleFunc("POST /api/inventory/products", h.requireAuth(h.handleProductCreate))
	h.mux.HandleFunc("PUT /api/inventory/products/{productId}", h.requireAuth(h.handleProductUpdate))
	h.mux.HandleFunc("DELETE /api/inventory/products/{productId}", h.requireAuth(h.handleProductDelete))
	h.mux.HandleFunc("POST /api/inventory/products/{productId}/stock-entry", h.requireAuth(h.handleProductStockEntry))
	h.mux.HandleFunc("GET /api/inventory/alerts", h.requireAuth(h.handleInventoryAlerts))
	h.mux.HandleFunc("GET /api/inventory/report-settings", h.requireAuth(h.handleInventoryReportSettingsGet))
	h.mux.HandleFunc("PUT /api/inventory/report-settings", h.requireAuth(h.handleInventoryReportSettingsUpdate))
	h.mux.HandleFunc("POST /api/inventory/consumption-pdf/open", h.requireAuth(h.handleInventoryConsumptionPDFOpen))
	h.mux.HandleFunc("POST /api/inventory/shopping-list-pdf/open", h.requireAuth(h.handleShoppingListPDFOpen))

	h.mux.HandleFunc("GET /api/patients/{id}/billing", h.requireAuth(h.handleBillingGet))
	h.mux.HandleFunc("POST /api/patients/{id}/payments", h.requireAuth(h.handlePaymentCreate))
	h.mux.HandleFunc("DELETE /api/payments/{paymentId}", h.requireAuth(h.handlePaymentDelete))

	h.mux.HandleFunc("GET /api/patients/{id}/documents", h.requireAuth(h.handleDocumentsList))
	h.mux.HandleFunc("POST /api/patients/{id}/documents", h.requireAuth(h.handleDocumentUpload))
	h.mux.HandleFunc("GET /api/documents/{docId}/download", h.requireAuth(h.handleDocumentDownload))
	h.mux.HandleFunc("DELETE /api/documents/{docId}", h.requireAuth(h.handleDocumentDelete))

	h.mux.HandleFunc("POST /api/patients/{id}/prontuario-pdf/open", h.requireAuth(h.handleProntuarioPDFOpen))
	h.mux.HandleFunc("POST /api/patients/{id}/documents-pdf/open", h.requireAuth(h.handlePatientDocumentsPDFOpen))
	h.mux.HandleFunc("POST /api/patients/{id}/orcamento-pdf/open", h.requireAuth(h.handleOrcamentoPDFOpen))
	h.mux.HandleFunc("POST /api/patients/{id}/fatura-pdf/open", h.requireAuth(h.handleFaturaPDFOpen))
	h.mux.HandleFunc("GET /api/pdf-view/{token}", h.handlePDFView)

	h.mux.HandleFunc("GET /api/patients/{id}/atestados", h.requireAuth(h.handleCertificatesList))
	h.mux.HandleFunc("POST /api/patients/{id}/atestados", h.requireAuth(h.handleCertificateCreate))
	h.mux.HandleFunc("POST /api/atestados/{certId}/pdf/open", h.requireAuth(h.handleCertificatePDFOpen))

	h.mux.HandleFunc("GET /api/patients/{id}/receituarios", h.requireAuth(h.handlePrescriptionsList))
	h.mux.HandleFunc("POST /api/patients/{id}/receituarios", h.requireAuth(h.handlePrescriptionCreate))
	h.mux.HandleFunc("POST /api/receituarios/{prescId}/pdf/open", h.requireAuth(h.handlePrescriptionPDFOpen))

	h.mux.HandleFunc("GET /api/patients/{id}/ortho-treatments", h.requireAuth(h.handleOrthoTreatmentsList))
	h.mux.HandleFunc("POST /api/patients/{id}/ortho-treatments", h.requireAuth(h.handleOrthoTreatmentCreate))
	h.mux.HandleFunc("PUT /api/ortho-treatments/{treatmentId}", h.requireAuth(h.handleOrthoTreatmentUpdate))
	h.mux.HandleFunc("DELETE /api/ortho-treatments/{treatmentId}", h.requireAuth(h.handleOrthoTreatmentDelete))
	h.mux.HandleFunc("POST /api/ortho-treatments/{treatmentId}/visits", h.requireAuth(h.handleOrthoVisitCreate))
	h.mux.HandleFunc("PUT /api/ortho-visits/{visitId}", h.requireAuth(h.handleOrthoVisitUpdate))
	h.mux.HandleFunc("DELETE /api/ortho-visits/{visitId}", h.requireAuth(h.handleOrthoVisitDelete))

	h.mux.HandleFunc("GET /api/recall-types", h.requireAuth(h.handleRecallTypesList))
	h.mux.HandleFunc("POST /api/recall-types", h.requireAuth(h.handleRecallTypeCreate))
	h.mux.HandleFunc("DELETE /api/recall-types/{typeId}", h.requireAuth(h.handleRecallTypeDelete))
	h.mux.HandleFunc("GET /api/patients/{id}/recalls", h.requireAuth(h.handlePatientRecallsList))
	h.mux.HandleFunc("POST /api/patients/{id}/recalls", h.requireAuth(h.handlePatientRecallCreate))
	h.mux.HandleFunc("GET /api/recalls/due", h.requireAuth(h.handleRecallsDue))
	h.mux.HandleFunc("POST /api/recalls/{recallId}/done", h.requireAuth(h.handleRecallMarkDone))
	h.mux.HandleFunc("DELETE /api/recalls/{recallId}", h.requireAuth(h.handleRecallDelete))

	h.mux.HandleFunc("GET /api/settings/clinic-hours", h.requireAuth(h.handleClinicHoursGet))
	h.mux.HandleFunc("PUT /api/settings/clinic-hours", h.requireAuth(h.handleClinicHoursUpdate))

	h.mux.HandleFunc("POST /api/settings/logo", h.requireAuth(h.handleLogoUpload))
	h.mux.HandleFunc("DELETE /api/settings/logo", h.requireAuth(h.handleLogoRemove))
	h.mux.HandleFunc("GET /api/settings/logo/file", h.requireAuth(h.handleLogoFile))

	h.mux.HandleFunc("GET /api/settings/caldav", h.requireAuth(h.handleCalDAVSettingsGet))
	h.mux.HandleFunc("PUT /api/settings/caldav", h.requireAuth(h.handleCalDAVSettingsUpdate))
	h.mux.HandleFunc("POST /api/caldav/sync", h.requireAuth(h.handleCalDAVSyncNow))
	h.mux.HandleFunc("GET /api/caldav/pending", h.requireAuth(h.handleCalDAVPendingList))
	h.mux.HandleFunc("POST /api/caldav/pending/{id}/link", h.requireAuth(h.handleCalDAVPendingLink))
	h.mux.HandleFunc("DELETE /api/caldav/pending/{id}", h.requireAuth(h.handleCalDAVPendingDiscard))

	h.mux.HandleFunc("GET /api/reports/patients-seen", h.requireAuth(h.handleReportPatientsSeen))
	h.mux.HandleFunc("GET /api/reports/revenue", h.requireAuth(h.handleReportRevenue))

	h.mux.HandleFunc("GET /api/backup", h.requireAuth(h.handleBackup))
	h.mux.HandleFunc("POST /api/backup/open", h.requireAuth(h.handleBackupOpen))
	h.mux.HandleFunc("GET /api/backup-download/{token}", h.handleBackupDownload)
	h.mux.HandleFunc("POST /api/backup/restore", h.requireAuth(h.handleBackupRestore))
	h.mux.HandleFunc("POST /api/system/quit", h.requireAuth(h.handleSystemQuit))

	h.mux.HandleFunc("GET /api/update/status", h.requireAuth(h.handleUpdateStatus))
	h.mux.HandleFunc("POST /api/update/check", h.requireAuth(h.handleUpdateCheck))
	h.mux.HandleFunc("PUT /api/update/settings", h.requireAuth(h.handleUpdateSettings))
	h.mux.HandleFunc("GET /api/update/whatsapp-lib", h.requireAuth(h.handleWhatsAppLibStatus))
	h.mux.HandleFunc("POST /api/update/whatsapp-lib/update", h.requireAuth(h.handleWhatsAppLibUpdate))
	h.mux.HandleFunc("POST /api/update/whatsapp-lib/rollback", h.requireAuth(h.handleWhatsAppLibRollback))

	h.mux.HandleFunc("GET /api/settings/remote-docs", h.requireAuth(h.handleRemoteDocsSettingsGet))
	h.mux.HandleFunc("PUT /api/settings/remote-docs", h.requireAuth(h.handleRemoteDocsSettingsUpdate))
	h.mux.HandleFunc("GET /api/remote-docs/state", h.requireAuth(h.handleRemoteDocsState))
	h.mux.HandleFunc("POST /api/remote-docs/sync", h.requireAuth(h.handleRemoteDocsSync))
	h.mux.HandleFunc("POST /api/remote-docs/confirm", h.requireAuth(h.handleRemoteDocsConfirm))
	// Rotas de bootstrap: só respondem enquanto não existir nenhuma conta
	// cadastrada (mesmo espírito de /api/auth/setup) — permitem restaurar um
	// backup direto na tela de primeiro acesso, sem precisar logar antes
	// (não daria: numa instalação nova ainda não existe usuário nenhum).
	h.mux.HandleFunc("POST /api/setup/restore", h.handleBackupRestoreSetup)
	h.mux.HandleFunc("POST /api/setup/quit", h.handleSystemQuitSetup)

	h.mux.HandleFunc("GET /api/whatsapp/status", h.requireAuth(h.handleWhatsAppStatus))
	h.mux.HandleFunc("GET /api/whatsapp/qr", h.requireAuth(h.handleWhatsAppQR))
	h.mux.HandleFunc("POST /api/whatsapp/logout", h.requireAuth(h.handleWhatsAppLogout))
	h.mux.HandleFunc("POST /api/whatsapp/restart", h.requireAuth(h.handleWhatsAppRestart))
	h.mux.HandleFunc("POST /api/whatsapp/reset", h.requireAuth(h.handleWhatsAppReset))
	h.mux.HandleFunc("GET /api/whatsapp/unread-count", h.requireAuth(h.handleWhatsAppUnreadCount))
	h.mux.HandleFunc("GET /api/whatsapp/conversations", h.requireAuth(h.handleWhatsAppConversationsList))
	h.mux.HandleFunc("POST /api/whatsapp/conversations", h.requireAuth(h.handleWhatsAppConversationStart))
	h.mux.HandleFunc("GET /api/whatsapp/conversations/{id}/messages", h.requireAuth(h.handleWhatsAppMessagesList))
	h.mux.HandleFunc("POST /api/whatsapp/conversations/{id}/messages", h.requireAuth(h.handleWhatsAppMessageSend))
	h.mux.HandleFunc("POST /api/whatsapp/conversations/{id}/read", h.requireAuth(h.handleWhatsAppConversationRead))
	h.mux.HandleFunc("PUT /api/whatsapp/conversations/{id}/patient", h.requireAuth(h.handleWhatsAppConversationLinkPatient))
	h.mux.HandleFunc("GET /api/whatsapp/media/{messageId}", h.requireAuth(h.handleWhatsAppMediaDownload))
	h.mux.HandleFunc("GET /api/whatsapp/reminders/settings", h.requireAuth(h.handleWhatsAppReminderSettingsGet))
	h.mux.HandleFunc("PUT /api/whatsapp/reminders/settings", h.requireAuth(h.handleWhatsAppReminderSettingsUpdate))
	h.mux.HandleFunc("GET /api/whatsapp/birthdays/settings", h.requireAuth(h.handleWhatsAppBirthdaySettingsGet))
	h.mux.HandleFunc("PUT /api/whatsapp/birthdays/settings", h.requireAuth(h.handleWhatsAppBirthdaySettingsUpdate))
	h.mux.HandleFunc("POST /api/whatsapp/webhook", h.handleWhatsAppWebhook)

	staticHandler := newSPAFileServer(deps.Assets)
	h.mux.Handle("/", staticHandler)

	return h, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

type contextKey string

const userContextKey contextKey = "user"

// requireAuth protege rotas de API que exigem uma sessão válida.
func (h *Handler) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "não autenticado")
			return
		}
		user, err := h.deps.Auth.ValidateSession(cookie.Value)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "não autenticado")
			return
		}
		ctx := context.WithValue(r.Context(), userContextKey, user)
		next(w, r.WithContext(ctx))
	}
}

func userFromContext(r *http.Request) auth.User {
	user, _ := r.Context().Value(userContextKey).(auth.User)
	return user
}

func setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int((30 * 24 * time.Hour).Seconds()),
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
