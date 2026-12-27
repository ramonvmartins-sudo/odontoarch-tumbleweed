package seed

import (
	"fmt"
	"time"

	"odontoarch/internal/appointments"
	"odontoarch/internal/auth"
	"odontoarch/internal/billing"
	"odontoarch/internal/chart"
	"odontoarch/internal/ortho"
	"odontoarch/internal/patients"
	"odontoarch/internal/recalls"
	"odontoarch/internal/treatments"
)

type Deps struct {
	Auth         *auth.Service
	Patients     *patients.Service
	Appointments *appointments.Service
	Chart        *chart.Service
	Treatments   *treatments.Service
	Billing      *billing.Service
	Recalls      *recalls.Service
	Ortho        *ortho.Service
}

// Run popula o banco com dados de exemplo, para testar o app rapidamente
// sem cadastrar tudo manualmente (flag --seed). Não faz nada se já existir
// algum paciente cadastrado, para não duplicar dados a cada execução.
func Run(d Deps) error {
	hasUser, err := d.Auth.HasAnyUser()
	if err != nil {
		return fmt.Errorf("verificar usuários existentes: %w", err)
	}
	if !hasUser {
		if _, _, err := d.Auth.CreateUser("dentista", "dentista123"); err != nil {
			return fmt.Errorf("criar usuário de teste: %w", err)
		}
		fmt.Println("[seed] usuário de teste criado: dentista / dentista123")
	}

	existing, err := d.Patients.List("")
	if err != nil {
		return fmt.Errorf("verificar pacientes existentes: %w", err)
	}
	if len(existing) > 0 {
		fmt.Println("[seed] já existem pacientes cadastrados, pulando seed")
		return nil
	}

	p1, err := d.Patients.Create(patients.Patient{
		Name: "Ana Beatriz Costa", Phone: "11 91234-5678", Email: "ana.costa@example.com",
		CPF: "111.111.111-11", InsuranceType: "particular",
		Allergies: "Penicilina", Notes: "Prefere atendimento pela manhã.",
	})
	if err != nil {
		return fmt.Errorf("criar paciente de teste: %w", err)
	}

	p2, err := d.Patients.Create(patients.Patient{
		Name: "Carlos Eduardo Lima", Phone: "11 92345-6789", InsuranceType: "convenio",
		InsuranceName: "OdontoPrev", BirthDate: "1985-03-22",
	})
	if err != nil {
		return fmt.Errorf("criar paciente de teste: %w", err)
	}

	p3, err := d.Patients.Create(patients.Patient{
		Name: "Fernanda Souza", Phone: "11 93456-7890", InsuranceType: "particular",
		Alerts: "Gestante",
	})
	if err != nil {
		return fmt.Errorf("criar paciente de teste: %w", err)
	}

	now := time.Now()
	today := now.Format("2006-01-02")
	tomorrow := now.AddDate(0, 0, 1).Format("2006-01-02")
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")

	appts := []appointments.Appointment{
		{PatientID: p1.ID, StartAt: today + "T09:00:00", EndAt: today + "T09:30:00", Status: "agendada", ProcedureNote: "Limpeza"},
		{PatientID: p2.ID, StartAt: today + "T14:00:00", EndAt: today + "T15:00:00", Status: "confirmada", ProcedureNote: "Avaliação para canal"},
		{PatientID: p1.ID, StartAt: yesterday + "T10:00:00", EndAt: yesterday + "T10:30:00", Status: "concluida", ProcedureNote: "Restauração"},
		{PatientID: p3.ID, StartAt: tomorrow + "T11:00:00", EndAt: tomorrow + "T11:30:00", Status: "agendada"},
	}
	for _, a := range appts {
		if _, err := d.Appointments.Create(a); err != nil {
			return fmt.Errorf("criar consulta de teste: %w", err)
		}
	}

	chartEntries := []chart.ChartEntry{
		{PatientID: p1.ID, ToothNumber: 16, Surface: "oclusal", Status: "tratado", Note: "Restauração em resina"},
		{PatientID: p1.ID, ToothNumber: 26, Surface: "distal", Status: "cariado"},
		{PatientID: p2.ID, ToothNumber: 46, Surface: "oclusal", Status: "planejado", Note: "Avaliar necessidade de canal"},
	}
	for _, e := range chartEntries {
		if _, err := d.Chart.Create(e); err != nil {
			return fmt.Errorf("criar registro de odontograma de teste: %w", err)
		}
	}

	plan, err := d.Treatments.CreatePlan(p2.ID, "")
	if err != nil {
		return fmt.Errorf("criar plano de tratamento de teste: %w", err)
	}
	tooth46 := 46
	items := []treatments.TreatmentItem{
		{ToothNumber: &tooth46, Description: "Tratamento de canal", EstimatedCost: 120000, Status: "planejado"},
		{Description: "Coroa provisória", EstimatedCost: 35000, Status: "planejado"},
	}
	for _, item := range items {
		if _, err := d.Treatments.CreateItem(plan.ID, item); err != nil {
			return fmt.Errorf("criar item de tratamento de teste: %w", err)
		}
	}

	if _, err := d.Billing.CreatePayment(billing.Payment{
		PatientID: p2.ID, Amount: 50000, PaidAt: today, Method: "PIX", Note: "Entrada",
	}); err != nil {
		return fmt.Errorf("criar pagamento de teste: %w", err)
	}

	recallType, err := d.Recalls.CreateType("Revisão semestral", 6)
	if err != nil {
		return fmt.Errorf("criar tipo de recall de teste: %w", err)
	}
	if _, err := d.Recalls.Create(p3.ID, recallType.ID, tomorrow, ""); err != nil {
		return fmt.Errorf("criar recall de teste: %w", err)
	}

	orthoTreatment, err := d.Ortho.CreateTreatment(ortho.OrthoTreatment{
		PatientID: p3.ID, ApplianceType: "Fixo metálico", Arch: "ambos",
		StartDate: yesterday, Notes: "Início do tratamento ortodôntico.",
	})
	if err != nil {
		return fmt.Errorf("criar tratamento ortodôntico de teste: %w", err)
	}
	nextVisitWeeks := 5
	if _, err := d.Ortho.CreateVisit(orthoTreatment.ID, ortho.OrthoVisit{
		VisitDate: today, UpperWire: "0.014 NiTi", LowerWire: "0.014 NiTi",
		ProcedureType: "ativacao", Notes: "Ativação de rotina.", NextVisitWeeks: &nextVisitWeeks,
	}); err != nil {
		return fmt.Errorf("criar visita ortodôntica de teste: %w", err)
	}

	fmt.Println("[seed] dados de teste criados: 3 pacientes, 4 consultas, odontograma, plano de tratamento, pagamento, recall e tratamento ortodôntico")
	return nil
}
