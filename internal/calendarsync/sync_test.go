package calendarsync

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav"
	"github.com/emersion/go-webdav/caldav"

	"odontoarch/internal/appointments"
	"odontoarch/internal/auth"
	"odontoarch/internal/db"
	"odontoarch/internal/patients"
	"odontoarch/internal/settings"
)

// fakeBackend implementa caldav.Backend em memória, reaproveitando o
// próprio caldav.Handler (servidor de referência da lib) como servidor
// CalDAV fake — assim o protocolo HTTP/XML real (PROPFIND, REPORT, PUT) é
// exercitado de verdade, só a persistência é trocada por um mapa em
// memória. MKCALENDAR não é coberto aqui: a lib não implementa esse verbo
// nem no cliente nem no servidor de referência (ver comentário em
// service.go) — a criação de calendário é testada só no nível HTTP
// (TestMkcalendarStatusHandling), separado da sincronização.
type fakeBackend struct {
	mu        sync.Mutex
	principal string
	homeSet   string
	calendars map[string]*caldav.Calendar
	objects   map[string]*caldav.CalendarObject
	seq       int
}

func newFakeBackend() *fakeBackend {
	return &fakeBackend{
		principal: "/principals/dentista/",
		homeSet:   "/calendars/dentista/",
		calendars: map[string]*caldav.Calendar{
			"/calendars/dentista/main/": {Path: "/calendars/dentista/main/", Name: "OdontoArch"},
		},
		objects: map[string]*caldav.CalendarObject{},
	}
}

func (b *fakeBackend) CurrentUserPrincipal(context.Context) (string, error) { return b.principal, nil }
func (b *fakeBackend) CalendarHomeSetPath(context.Context) (string, error)  { return b.homeSet, nil }

func (b *fakeBackend) CreateCalendar(_ context.Context, calendar *caldav.Calendar) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.calendars[calendar.Path] = calendar
	return nil
}

func (b *fakeBackend) ListCalendars(context.Context) ([]caldav.Calendar, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	list := make([]caldav.Calendar, 0, len(b.calendars))
	for _, c := range b.calendars {
		list = append(list, *c)
	}
	return list, nil
}

func (b *fakeBackend) GetCalendar(_ context.Context, path string) (*caldav.Calendar, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	c, ok := b.calendars[path]
	if !ok {
		return nil, webdav.NewHTTPError(http.StatusNotFound, fmt.Errorf("calendar not found: %s", path))
	}
	return c, nil
}

func (b *fakeBackend) GetCalendarObject(_ context.Context, path string, _ *caldav.CalendarCompRequest) (*caldav.CalendarObject, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	o, ok := b.objects[path]
	if !ok {
		return nil, webdav.NewHTTPError(http.StatusNotFound, fmt.Errorf("object not found: %s", path))
	}
	return o, nil
}

func (b *fakeBackend) ListCalendarObjects(ctx context.Context, path string, req *caldav.CalendarCompRequest) ([]caldav.CalendarObject, error) {
	return b.QueryCalendarObjects(ctx, path, nil)
}

func (b *fakeBackend) QueryCalendarObjects(_ context.Context, path string, _ *caldav.CalendarQuery) ([]caldav.CalendarObject, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var list []caldav.CalendarObject
	for objPath, o := range b.objects {
		if strings.HasPrefix(objPath, path) {
			list = append(list, *o)
		}
	}
	return list, nil
}

func (b *fakeBackend) PutCalendarObject(_ context.Context, path string, cal *ical.Calendar, _ *caldav.PutCalendarObjectOptions) (*caldav.CalendarObject, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.seq++
	obj := &caldav.CalendarObject{Path: path, ETag: fmt.Sprintf("etag-%d", b.seq), Data: cal}
	b.objects[path] = obj
	return obj, nil
}

func (b *fakeBackend) DeleteCalendarObject(_ context.Context, path string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.objects, path)
	return nil
}

// seedEvent injeta diretamente um evento no backend fake, simulando algo
// criado fora do app (ex: pelo celular) — usado para testar o pull.
func (b *fakeBackend) seedEvent(path, uid, summary string, start, end time.Time) {
	event := ical.NewEvent()
	event.Props.SetText(ical.PropUID, uid)
	event.Props.SetDateTime(ical.PropDateTimeStamp, time.Now().UTC())
	event.Props.SetDateTime(ical.PropDateTimeStart, start.UTC())
	event.Props.SetDateTime(ical.PropDateTimeEnd, end.UTC())
	event.Props.SetText(ical.PropSummary, summary)

	cal := ical.NewCalendar()
	cal.Props.SetText(ical.PropVersion, "2.0")
	cal.Props.SetText(ical.PropProductID, "-//test//")
	cal.Children = append(cal.Children, event.Component)

	b.mu.Lock()
	defer b.mu.Unlock()
	b.seq++
	b.objects[path] = &caldav.CalendarObject{Path: path, ETag: fmt.Sprintf("etag-%d", b.seq), Data: cal}
}

// testEnv monta um ambiente isolado: banco SQLite temporário (migrado do
// zero) + serviços reais + um servidor CalDAV fake já configurado como
// calendário do usuário de teste.
type testEnv struct {
	appointments *appointments.Service
	sync         *Service
	backend      *fakeBackend
	server       *httptest.Server
	userID       string
	patientID    string
	calendarPath string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	conn, err := db.Open()
	if err != nil {
		t.Fatalf("abrir banco de teste: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	authSvc := auth.NewService(conn)
	patientsSvc := patients.NewService(conn)
	appointmentsSvc := appointments.NewService(conn)
	settingsSvc := settings.NewService(conn, t.TempDir())
	syncSvc := NewService(conn, settingsSvc, authSvc, appointmentsSvc)

	user, _, err := authSvc.CreateUser("dentista", "senha12345")
	if err != nil {
		t.Fatalf("criar usuário: %v", err)
	}
	patient, err := patientsSvc.Create(patients.Patient{Name: "Paciente Teste"})
	if err != nil {
		t.Fatalf("criar paciente: %v", err)
	}

	backend := newFakeBackend()
	server := httptest.NewServer(&caldav.Handler{Backend: backend})
	t.Cleanup(server.Close)

	if _, err := settingsSvc.UpdateCalDAVSettings(settings.CalDAVSettings{
		Enabled: true, BaseURL: server.URL, Username: "dentista", Password: "senha-caldav",
	}); err != nil {
		t.Fatalf("configurar CalDAV: %v", err)
	}

	calendarPath := "/calendars/dentista/main/"
	if _, err := conn.Exec(
		`INSERT INTO caldav_calendars (id, user_id, calendar_url, created_at) VALUES (?, ?, ?, ?)`,
		"cal-1", user.ID, calendarPath, time.Now().UTC().Format(time.RFC3339),
	); err != nil {
		t.Fatalf("gravar mapeamento do calendário: %v", err)
	}

	return &testEnv{
		appointments: appointmentsSvc, sync: syncSvc, backend: backend, server: server,
		userID: user.ID, patientID: patient.ID, calendarPath: calendarPath,
	}
}

func TestSyncAllPushesNewAppointment(t *testing.T) {
	env := newTestEnv(t)

	appt, err := env.appointments.Create(appointments.Appointment{
		PatientID: env.patientID, StartAt: "2026-08-10T14:00:00", EndAt: "2026-08-10T14:30:00",
		ProfessionalID: env.userID, CreatedBy: env.userID,
	})
	if err != nil {
		t.Fatalf("criar consulta: %v", err)
	}

	result, err := env.sync.SyncAll(context.Background())
	if err != nil {
		t.Fatalf("SyncAll: %v", err)
	}
	if result.Pushed != 1 {
		t.Fatalf("Pushed = %d, esperado 1", result.Pushed)
	}

	if len(env.backend.objects) != 1 {
		t.Fatalf("backend tem %d objetos, esperado 1", len(env.backend.objects))
	}

	updated, err := env.appointments.Get(appt.ID)
	if err != nil {
		t.Fatalf("buscar consulta atualizada: %v", err)
	}
	if updated.CalDAVUID == "" || updated.CalDAVETag == "" || updated.CalDAVSyncedAt == "" {
		t.Fatalf("consulta não ficou marcada como sincronizada: %+v", updated)
	}

	// Um segundo sync não deve reenviar (nada mudou localmente).
	result2, err := env.sync.SyncAll(context.Background())
	if err != nil {
		t.Fatalf("segundo SyncAll: %v", err)
	}
	if result2.Pushed != 0 {
		t.Fatalf("segundo Pushed = %d, esperado 0 (nada mudou)", result2.Pushed)
	}
}

func TestSyncAllImportsNewRemoteEventAsPending(t *testing.T) {
	env := newTestEnv(t)

	start := time.Now().AddDate(0, 0, 1)
	env.backend.seedEvent(env.calendarPath+"ext-1.ics", "ext-uid-1", "Consulta João 15h", start, start.Add(30*time.Minute))

	result, err := env.sync.SyncAll(context.Background())
	if err != nil {
		t.Fatalf("SyncAll: %v", err)
	}
	if result.Imported != 1 {
		t.Fatalf("Imported = %d, esperado 1", result.Imported)
	}

	from := time.Now().Format(dateTimeLayout)
	to := time.Now().AddDate(0, 0, 3).Format(dateTimeLayout)
	pending, err := env.sync.ListPending(from, to)
	if err != nil {
		t.Fatalf("ListPending: %v", err)
	}
	if len(pending) != 1 {
		t.Fatalf("pending = %d, esperado 1", len(pending))
	}
	if pending[0].Summary != "Consulta João 15h" {
		t.Fatalf("summary = %q, esperado o texto do evento remoto", pending[0].Summary)
	}
}

func TestLinkPendingCreatesAppointment(t *testing.T) {
	env := newTestEnv(t)

	start := time.Now().AddDate(0, 0, 1)
	env.backend.seedEvent(env.calendarPath+"ext-2.ics", "ext-uid-2", "Consulta Maria", start, start.Add(30*time.Minute))
	if _, err := env.sync.SyncAll(context.Background()); err != nil {
		t.Fatalf("SyncAll: %v", err)
	}

	from := time.Now().Format(dateTimeLayout)
	to := time.Now().AddDate(0, 0, 3).Format(dateTimeLayout)
	pending, err := env.sync.ListPending(from, to)
	if err != nil || len(pending) != 1 {
		t.Fatalf("ListPending: %v (%d itens)", err, len(pending))
	}

	appt, err := env.sync.LinkPending(env.patientID, pending[0].ID)
	if err != nil {
		t.Fatalf("LinkPending: %v", err)
	}
	if appt.PatientID != env.patientID || appt.CalDAVUID != "ext-uid-2" {
		t.Fatalf("consulta criada incorreta: %+v", appt)
	}

	remaining, err := env.sync.ListPending(from, to)
	if err != nil {
		t.Fatalf("ListPending após vínculo: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("evento pendente ainda listado depois de vinculado: %+v", remaining)
	}
}

func TestSyncAllMarksCanceledWhenRemoteEventDisappears(t *testing.T) {
	env := newTestEnv(t)

	appt, err := env.appointments.Create(appointments.Appointment{
		PatientID: env.patientID, StartAt: "2026-08-10T14:00:00", EndAt: "2026-08-10T14:30:00",
		ProfessionalID: env.userID, CreatedBy: env.userID,
	})
	if err != nil {
		t.Fatalf("criar consulta: %v", err)
	}
	if _, err := env.sync.SyncAll(context.Background()); err != nil {
		t.Fatalf("primeiro SyncAll (push): %v", err)
	}

	// Simula o evento sendo apagado no celular: remove do backend fake.
	env.backend.mu.Lock()
	for path := range env.backend.objects {
		delete(env.backend.objects, path)
	}
	env.backend.mu.Unlock()

	if _, err := env.sync.SyncAll(context.Background()); err != nil {
		t.Fatalf("segundo SyncAll (pull, deveria reconciliar): %v", err)
	}

	updated, err := env.appointments.Get(appt.ID)
	if err != nil {
		t.Fatalf("buscar consulta: %v", err)
	}
	if updated.Status != "cancelada" {
		t.Fatalf("status = %q, esperado 'cancelada' após evento sumir do CalDAV", updated.Status)
	}
	if updated.CalDAVUID != "" {
		t.Fatalf("caldav_uid deveria ter sido limpo, ainda é %q", updated.CalDAVUID)
	}
}

// TestDiscardPendingDeletesCorrectRemoteObject reproduz o bug relatado: um
// evento criado direto no Nextcloud não usa "{uid}.ics" como nome de
// recurso (esse era o caminho que o app reconstruía e tentava excluir,
// sempre errando o alvo). Descartar precisa apagar o objeto no caminho real
// devolvido pelo servidor, e o evento não pode reaparecer no sync seguinte.
func TestDiscardPendingDeletesCorrectRemoteObject(t *testing.T) {
	env := newTestEnv(t)

	start := time.Now().AddDate(0, 0, 1)
	realPath := env.calendarPath + "AB12-nome-escolhido-pelo-nextcloud.ics"
	env.backend.seedEvent(realPath, "ext-uid-3", "Consulta Pedro", start, start.Add(30*time.Minute))

	if _, err := env.sync.SyncAll(context.Background()); err != nil {
		t.Fatalf("SyncAll: %v", err)
	}

	from := time.Now().Format(dateTimeLayout)
	to := time.Now().AddDate(0, 0, 3).Format(dateTimeLayout)
	pending, err := env.sync.ListPending(from, to)
	if err != nil || len(pending) != 1 {
		t.Fatalf("ListPending: %v (%d itens)", err, len(pending))
	}

	if err := env.sync.DiscardPending(context.Background(), pending[0].ID); err != nil {
		t.Fatalf("DiscardPending: %v", err)
	}

	env.backend.mu.Lock()
	_, stillThere := env.backend.objects[realPath]
	env.backend.mu.Unlock()
	if stillThere {
		t.Fatalf("evento ainda existe no servidor CalDAV depois de descartado (caminho reconstruído errado)")
	}

	if _, err := env.sync.SyncAll(context.Background()); err != nil {
		t.Fatalf("segundo SyncAll: %v", err)
	}
	pendingAfter, err := env.sync.ListPending(from, to)
	if err != nil {
		t.Fatalf("ListPending depois do segundo sync: %v", err)
	}
	if len(pendingAfter) != 0 {
		t.Fatalf("evento descartado reapareceu como pendente: %+v", pendingAfter)
	}
}

// TestLinkPendingThenEditPushesToSameRemoteObject garante que, depois de
// vincular um evento importado a um paciente, editar essa consulta no app
// atualiza o MESMO objeto no servidor (usando o caminho real herdado do
// evento pendente) em vez de criar um recurso duplicado.
func TestLinkPendingThenEditPushesToSameRemoteObject(t *testing.T) {
	env := newTestEnv(t)

	start := time.Now().AddDate(0, 0, 1)
	realPath := env.calendarPath + "nome-escolhido-pelo-nextcloud.ics"
	env.backend.seedEvent(realPath, "ext-uid-4", "Consulta Ana", start, start.Add(30*time.Minute))

	if _, err := env.sync.SyncAll(context.Background()); err != nil {
		t.Fatalf("SyncAll: %v", err)
	}
	from := time.Now().Format(dateTimeLayout)
	to := time.Now().AddDate(0, 0, 3).Format(dateTimeLayout)
	pending, err := env.sync.ListPending(from, to)
	if err != nil || len(pending) != 1 {
		t.Fatalf("ListPending: %v", err)
	}

	appt, err := env.sync.LinkPending(env.patientID, pending[0].ID)
	if err != nil {
		t.Fatalf("LinkPending: %v", err)
	}

	if _, err := env.appointments.Update(appt.ID, appointments.Appointment{
		PatientID: env.patientID, StartAt: appt.StartAt, EndAt: appt.EndAt,
		ProcedureNote: "Retorno agendado", ProfessionalID: env.userID, UpdatedBy: env.userID,
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	if _, err := env.sync.SyncAll(context.Background()); err != nil {
		t.Fatalf("SyncAll após edição: %v", err)
	}

	env.backend.mu.Lock()
	defer env.backend.mu.Unlock()
	if len(env.backend.objects) != 1 {
		t.Fatalf("esperado 1 objeto no backend (atualizado no lugar), tem %d", len(env.backend.objects))
	}
	if _, ok := env.backend.objects[realPath]; !ok {
		t.Fatalf("consulta editada foi enviada para um caminho novo em vez de atualizar %s", realPath)
	}
}

// TestDeletingAppointmentRemovesRemoteEvent garante a direção espelhada do
// mesmo bug: excluir uma consulta já sincronizada no app também remove o
// evento no CalDAV, usando o caminho real do recurso.
func TestDeletingAppointmentRemovesRemoteEvent(t *testing.T) {
	env := newTestEnv(t)

	appt, err := env.appointments.Create(appointments.Appointment{
		PatientID: env.patientID, StartAt: "2026-08-10T14:00:00", EndAt: "2026-08-10T14:30:00",
		ProfessionalID: env.userID, CreatedBy: env.userID,
	})
	if err != nil {
		t.Fatalf("criar consulta: %v", err)
	}
	if _, err := env.sync.SyncAll(context.Background()); err != nil {
		t.Fatalf("SyncAll: %v", err)
	}

	updated, err := env.appointments.Get(appt.ID)
	if err != nil || updated.CalDAVObjectPath == "" {
		t.Fatalf("consulta não sincronizada corretamente: %+v (%v)", updated, err)
	}

	if err := env.sync.DeleteRemoteEvent(context.Background(), updated.CalDAVObjectPath); err != nil {
		t.Fatalf("DeleteRemoteEvent: %v", err)
	}

	env.backend.mu.Lock()
	_, stillThere := env.backend.objects[updated.CalDAVObjectPath]
	env.backend.mu.Unlock()
	if stillThere {
		t.Fatalf("evento remoto não foi excluído")
	}
}

// TestMkcalendarStatusHandling verifica só a interpretação dos códigos de
// status HTTP de MKCALENDAR (verbo não implementado pela lib nem do lado
// cliente nem do servidor de referência — ver comentário em fakeBackend).
func TestMkcalendarStatusHandling(t *testing.T) {
	cases := []struct {
		status  int
		wantErr bool
	}{
		{http.StatusCreated, false},
		{http.StatusMethodNotAllowed, false},
		{http.StatusConflict, false},
		{http.StatusInternalServerError, true},
	}
	for _, tc := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "MKCALENDAR" {
				t.Errorf("método = %s, esperado MKCALENDAR", r.Method)
			}
			w.WriteHeader(tc.status)
		}))
		err := mkcalendar(context.Background(), settings.CalDAVSettings{BaseURL: srv.URL, Username: "u", Password: "p"}, "/calendars/u/x/", "X")
		srv.Close()
		if (err != nil) != tc.wantErr {
			t.Errorf("status %d: err = %v, wantErr = %v", tc.status, err, tc.wantErr)
		}
	}
}
