package reports

import (
	"database/sql"
	"fmt"
)

// AttendedAppointment representa uma consulta concluída, para o relatório
// de pacientes atendidos por período.
type AttendedAppointment struct {
	ID          string `json:"id"`
	PatientID   string `json:"patientId"`
	PatientName string `json:"patientName"`
	StartAt     string `json:"startAt"`
}

type RevenuePayment struct {
	ID          string `json:"id"`
	PatientID   string `json:"patientId"`
	PatientName string `json:"patientName"`
	Amount      int64  `json:"amount"`
	PaidAt      string `json:"paidAt"`
	Method      string `json:"method"`
}

type RevenueSummary struct {
	Total    int64            `json:"total"`
	Payments []RevenuePayment `json:"payments"`
}

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// PatientsSeen lista as consultas concluídas cujo início cai no intervalo
// [from, to).
func (s *Service) PatientsSeen(from, to string) ([]AttendedAppointment, error) {
	rows, err := s.db.Query(
		`SELECT a.id, a.patient_id, p.name, a.start_at
		 FROM appointments a JOIN patients p ON p.id = a.patient_id
		 WHERE a.status = 'concluida' AND a.start_at >= ? AND a.start_at < ?
		 ORDER BY a.start_at`,
		from, to,
	)
	if err != nil {
		return nil, fmt.Errorf("consultar pacientes atendidos: %w", err)
	}
	defer rows.Close()

	list := []AttendedAppointment{}
	for rows.Next() {
		var a AttendedAppointment
		if err := rows.Scan(&a.ID, &a.PatientID, &a.PatientName, &a.StartAt); err != nil {
			return nil, fmt.Errorf("ler consulta: %w", err)
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

// Revenue soma os pagamentos com data (paid_at) no intervalo [from, to].
func (s *Service) Revenue(from, to string) (RevenueSummary, error) {
	rows, err := s.db.Query(
		`SELECT pay.id, pay.patient_id, p.name, pay.amount, pay.paid_at, COALESCE(pay.method, '')
		 FROM payments pay JOIN patients p ON p.id = pay.patient_id
		 WHERE pay.paid_at >= ? AND pay.paid_at <= ?
		 ORDER BY pay.paid_at`,
		from, to,
	)
	if err != nil {
		return RevenueSummary{}, fmt.Errorf("consultar faturamento: %w", err)
	}
	defer rows.Close()

	summary := RevenueSummary{Payments: []RevenuePayment{}}
	for rows.Next() {
		var p RevenuePayment
		if err := rows.Scan(&p.ID, &p.PatientID, &p.PatientName, &p.Amount, &p.PaidAt, &p.Method); err != nil {
			return RevenueSummary{}, fmt.Errorf("ler pagamento: %w", err)
		}
		summary.Total += p.Amount
		summary.Payments = append(summary.Payments, p)
	}
	return summary, rows.Err()
}
