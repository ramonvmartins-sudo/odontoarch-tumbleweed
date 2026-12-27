// Package prescriptions gera e guarda o histórico de receituários emitidos
// para um paciente: os 4 modelos fixos de antibiótico (receituário
// controlado) ou orientações em texto livre (receituário simples).
package prescriptions

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound    = errors.New("receituário não encontrado")
	ErrInvalidKind = errors.New("tipo de receituário inválido")
)

type Kind string

const (
	KindAntibiotico Kind = "antibiotico"
	KindOrientacao  Kind = "orientacao"
)

// AntibioticModel é um dos 4 modelos fixos de prescrição de antibiótico —
// o texto clínico nunca é aceito do cliente, só a chave do modelo.
type AntibioticModel struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// antibioticText mapeia cada modelo fixo ao texto exato da prescrição,
// resolvido aqui no backend (nunca a partir do que o cliente envia).
var antibioticText = map[string]string{
	"amoxi_clav_500":   "Amoxicilina + clavulanato 500/125mg\n8/8 horas por 7 dias",
	"amoxi_clav_875":   "Amoxicilina + clavulanato 875/125mg\n12/12 horas por 7 dias",
	"azitromicina_500": "Azitromicina 500mg\n01 vez por dia por 5 dias",
	"clinda_metro":     "Clindamicina 300mg\nMetronidazol 500mg\n8/8 horas por 7 dias",
}

// AntibioticModels lista os modelos fixos, na ordem de exibição — o
// frontend usa isso só pra montar os rótulos do seletor.
var AntibioticModels = []AntibioticModel{
	{Key: "amoxi_clav_500", Label: "Amoxicilina + clavulanato 500/125mg — 8/8h por 7 dias"},
	{Key: "amoxi_clav_875", Label: "Amoxicilina + clavulanato 875/125mg — 12/12h por 7 dias"},
	{Key: "azitromicina_500", Label: "Azitromicina 500mg — 1x ao dia por 5 dias"},
	{Key: "clinda_metro", Label: "Clindamicina 300mg + Metronidazol 500mg — 8/8h por 7 dias"},
}

type Prescription struct {
	ID           string `json:"id"`
	PatientID    string `json:"patientId"`
	IssuedBy     string `json:"issuedBy,omitempty"`
	IssuedByName string `json:"issuedByName,omitempty"`
	Kind         Kind   `json:"kind"`
	ModelKey     string `json:"modelKey,omitempty"`
	Content      string `json:"content"`
	CreatedAt    string `json:"createdAt"`
}

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// Create resolve e grava um novo receituário. Para kind=antibiotico, o
// texto é sempre resolvido a partir do catálogo fixo pela modelKey — o que
// vier em freeContent é ignorado. Para kind=orientacao, freeContent é
// obrigatório e vira o conteúdo do documento.
func (s *Service) Create(patientID string, kind Kind, modelKey, freeContent, issuedBy string) (Prescription, error) {
	p := Prescription{
		ID: uuid.NewString(), PatientID: patientID, IssuedBy: issuedBy, Kind: kind,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}

	switch kind {
	case KindAntibiotico:
		text, ok := antibioticText[modelKey]
		if !ok {
			return Prescription{}, ErrInvalidKind
		}
		p.ModelKey = modelKey
		p.Content = text
	case KindOrientacao:
		if freeContent == "" {
			return Prescription{}, errors.New("orientação não pode ficar em branco")
		}
		p.Content = freeContent
	default:
		return Prescription{}, ErrInvalidKind
	}

	var issuedByArg, modelKeyArg interface{}
	if p.IssuedBy != "" {
		issuedByArg = p.IssuedBy
	}
	if p.ModelKey != "" {
		modelKeyArg = p.ModelKey
	}
	_, err := s.db.Exec(
		`INSERT INTO receituarios (id, patient_id, issued_by, kind, model_key, content, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.PatientID, issuedByArg, string(p.Kind), modelKeyArg, p.Content, p.CreatedAt,
	)
	if err != nil {
		return Prescription{}, fmt.Errorf("criar receituário: %w", err)
	}
	return p, nil
}

// Get busca um receituário pelo id, com o nome de quem emitiu.
func (s *Service) Get(id string) (Prescription, error) {
	row := s.db.QueryRow(
		`SELECT r.id, r.patient_id, COALESCE(r.issued_by, ''), COALESCE(u.username, ''),
		        r.kind, COALESCE(r.model_key, ''), r.content, r.created_at
		 FROM receituarios r
		 LEFT JOIN users u ON u.id = r.issued_by
		 WHERE r.id = ?`,
		id,
	)
	var p Prescription
	if err := row.Scan(&p.ID, &p.PatientID, &p.IssuedBy, &p.IssuedByName, &p.Kind, &p.ModelKey, &p.Content, &p.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Prescription{}, ErrNotFound
		}
		return Prescription{}, fmt.Errorf("buscar receituário: %w", err)
	}
	return p, nil
}

// ListByPatient retorna os receituários do paciente, mais recentes primeiro.
func (s *Service) ListByPatient(patientID string) ([]Prescription, error) {
	rows, err := s.db.Query(
		`SELECT r.id, r.patient_id, COALESCE(r.issued_by, ''), COALESCE(u.username, ''),
		        r.kind, COALESCE(r.model_key, ''), r.content, r.created_at
		 FROM receituarios r
		 LEFT JOIN users u ON u.id = r.issued_by
		 WHERE r.patient_id = ? ORDER BY r.created_at DESC`,
		patientID,
	)
	if err != nil {
		return nil, fmt.Errorf("listar receituários: %w", err)
	}
	defer rows.Close()

	list := []Prescription{}
	for rows.Next() {
		var p Prescription
		if err := rows.Scan(&p.ID, &p.PatientID, &p.IssuedBy, &p.IssuedByName, &p.Kind, &p.ModelKey, &p.Content, &p.CreatedAt); err != nil {
			return nil, fmt.Errorf("ler receituário: %w", err)
		}
		list = append(list, p)
	}
	return list, rows.Err()
}
