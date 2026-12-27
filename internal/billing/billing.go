package billing

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Payment struct {
	ID              string `json:"id"`
	PatientID       string `json:"patientId"`
	TreatmentItemID string `json:"treatmentItemId,omitempty"`
	Amount          int64  `json:"amount"` // centavos
	PaidAt          string `json:"paidAt"`
	Method          string `json:"method"`
	Note            string `json:"note"`
	CreatedBy       string `json:"createdBy,omitempty"`
	CreatedByName   string `json:"createdByName,omitempty"`
	CreatedAt       string `json:"createdAt"`
}

// PatientBalance resume a situação financeira de um paciente: quanto foi
// orçado em tratamentos, quanto já foi pago, e o saldo (positivo = paciente
// deve; negativo ou zero = quitado/crédito).
type PatientBalance struct {
	TotalTreatmentCost int64 `json:"totalTreatmentCost"`
	TotalPaid          int64 `json:"totalPaid"`
	Balance            int64 `json:"balance"`
}

var ErrNotFound = errors.New("pagamento não encontrado")

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func (s *Service) ListPayments(patientID string) ([]Payment, error) {
	rows, err := s.db.Query(
		`SELECT p.id, p.patient_id, COALESCE(p.treatment_item_id, ''), p.amount, p.paid_at, COALESCE(p.method, ''), COALESCE(p.note, ''),
		        COALESCE(p.created_by, ''), COALESCE(cu.username, ''), p.created_at
		 FROM payments p
		 LEFT JOIN users cu ON cu.id = p.created_by
		 WHERE p.patient_id = ? ORDER BY p.paid_at DESC, p.created_at DESC`,
		patientID,
	)
	if err != nil {
		return nil, fmt.Errorf("listar pagamentos: %w", err)
	}
	defer rows.Close()

	payments := []Payment{}
	for rows.Next() {
		var p Payment
		if err := rows.Scan(&p.ID, &p.PatientID, &p.TreatmentItemID, &p.Amount, &p.PaidAt, &p.Method, &p.Note,
			&p.CreatedBy, &p.CreatedByName, &p.CreatedAt); err != nil {
			return nil, fmt.Errorf("ler pagamento: %w", err)
		}
		payments = append(payments, p)
	}
	return payments, rows.Err()
}

func (s *Service) Balance(patientID string) (PatientBalance, error) {
	var balance PatientBalance

	err := s.db.QueryRow(
		`SELECT COALESCE(SUM(ti.estimated_cost), 0)
		 FROM treatment_items ti JOIN treatment_plans tp ON tp.id = ti.treatment_plan_id
		 WHERE tp.patient_id = ?`, patientID,
	).Scan(&balance.TotalTreatmentCost)
	if err != nil {
		return PatientBalance{}, fmt.Errorf("calcular custo total de tratamento: %w", err)
	}

	err = s.db.QueryRow(
		`SELECT COALESCE(SUM(amount), 0) FROM payments WHERE patient_id = ?`, patientID,
	).Scan(&balance.TotalPaid)
	if err != nil {
		return PatientBalance{}, fmt.Errorf("calcular total pago: %w", err)
	}

	balance.Balance = balance.TotalTreatmentCost - balance.TotalPaid
	return balance, nil
}

func (s *Service) CreatePayment(p Payment) (Payment, error) {
	if p.Amount <= 0 {
		return Payment{}, errors.New("valor do pagamento deve ser maior que zero")
	}
	if p.PaidAt == "" {
		return Payment{}, errors.New("data do pagamento é obrigatória")
	}
	p.ID = uuid.NewString()
	p.CreatedAt = time.Now().UTC().Format(time.RFC3339)

	var treatmentItemID, createdBy interface{}
	if p.TreatmentItemID != "" {
		treatmentItemID = p.TreatmentItemID
	}
	if p.CreatedBy != "" {
		createdBy = p.CreatedBy
	}

	_, err := s.db.Exec(
		`INSERT INTO payments (id, patient_id, treatment_item_id, amount, paid_at, method, note, created_by, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.PatientID, treatmentItemID, p.Amount, p.PaidAt, p.Method, p.Note, createdBy, p.CreatedAt,
	)
	if err != nil {
		return Payment{}, fmt.Errorf("criar pagamento: %w", err)
	}
	return p, nil
}

func (s *Service) DeletePayment(id string) error {
	res, err := s.db.Exec(`DELETE FROM payments WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("excluir pagamento: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
