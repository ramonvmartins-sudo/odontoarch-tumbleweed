// Package quickactions gerencia os atalhos persistentes do odontograma que
// lançam e concluem um procedimento do catálogo direto, sem passar pela
// etapa manual de orçamento — o botão "+" na tela do odontograma cria um
// desses atalhos, que passam a aparecer em todos os prontuários (não são
// por paciente, ver internal/httpapi/quickactions_routes.go).
package quickactions

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// QuickAction é o atalho em si, já com o nome/custo do procedimento
// vinculado anexados (join) — o nome do botão no frontend é sempre o nome
// do procedimento, sem campo próprio pra não duplicar/dessincronizar.
type QuickAction struct {
	ID            string `json:"id"`
	ProcedureID   string `json:"procedureId"`
	ProcedureName string `json:"procedureName"`
	ProcedureCost int64  `json:"procedureCost"`
	RequiresTooth bool   `json:"requiresTooth"`
	CreatedAt     string `json:"createdAt"`
}

var ErrNotFound = errors.New("ação rápida não encontrada")

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func (s *Service) List() ([]QuickAction, error) {
	rows, err := s.db.Query(
		`SELECT qa.id, qa.procedure_id, p.name, p.default_cost, qa.requires_tooth, qa.created_at
		 FROM quick_actions qa JOIN procedures p ON p.id = qa.procedure_id
		 ORDER BY p.name`,
	)
	if err != nil {
		return nil, fmt.Errorf("listar ações rápidas: %w", err)
	}
	defer rows.Close()

	actions := []QuickAction{}
	for rows.Next() {
		var a QuickAction
		if err := rows.Scan(&a.ID, &a.ProcedureID, &a.ProcedureName, &a.ProcedureCost, &a.RequiresTooth, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("ler ação rápida: %w", err)
		}
		actions = append(actions, a)
	}
	return actions, rows.Err()
}

func (s *Service) Create(procedureID string, requiresTooth bool) (QuickAction, error) {
	if procedureID == "" {
		return QuickAction{}, errors.New("procedimento é obrigatório")
	}
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.Exec(
		`INSERT INTO quick_actions (id, procedure_id, requires_tooth, created_at) VALUES (?, ?, ?, ?)`,
		id, procedureID, requiresTooth, now,
	); err != nil {
		return QuickAction{}, fmt.Errorf("criar ação rápida: %w", err)
	}

	var a QuickAction
	err := s.db.QueryRow(
		`SELECT qa.id, qa.procedure_id, p.name, p.default_cost, qa.requires_tooth, qa.created_at
		 FROM quick_actions qa JOIN procedures p ON p.id = qa.procedure_id WHERE qa.id = ?`,
		id,
	).Scan(&a.ID, &a.ProcedureID, &a.ProcedureName, &a.ProcedureCost, &a.RequiresTooth, &a.CreatedAt)
	if err != nil {
		return QuickAction{}, fmt.Errorf("buscar ação rápida criada: %w", err)
	}
	return a, nil
}

func (s *Service) Delete(id string) error {
	res, err := s.db.Exec(`DELETE FROM quick_actions WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("excluir ação rápida: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
