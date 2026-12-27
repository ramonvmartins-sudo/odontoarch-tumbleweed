// Package procedures gerencia o catálogo de procedimentos padrão (nome e
// valor) usado para orçar tratamentos rapidamente a partir do odontograma,
// em vez de digitar descrição e valor à mão a cada procedimento.
package procedures

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Procedure struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DefaultCost int64  `json:"defaultCost"` // centavos
	// AutoTrigger, quando preenchido, faz esse procedimento ser lançado e
	// marcado como realizado automaticamente (com dedução de estoque) sem
	// precisar orçar nada antes:
	//   - "colado"/"removido": ao marcar o bracket de um dente com esse
	//     status no odontograma (ver ProntuarioOdontograma.tsx
	//     handleSetBracketStatus / handleSetBracketStatusForSelection).
	//   - "manutencao": ao clicar no botão "Manutenção realizada" no
	//     odontograma (ver handleManutencaoRealizada).
	//   - "mi_colocado"/"mi_removido": ao marcar um ponto de mini-implante
	//     com esse status no odontograma (ver
	//     ProntuarioOdontograma.maybeTriggerImplantProcedure). Vale para
	//     qualquer um dos 7 pontos, sem distinção de arcada.
	AutoTrigger string `json:"autoTrigger"` // "" | "colado" | "removido" | "manutencao" | "mi_colocado" | "mi_removido"
	// TriggerArch restringe um gatilho de bracket ("colado"/"removido") a
	// uma arcada específica — permite ter, por exemplo, dois procedimentos
	// de "Bracket colado" com custos diferentes, um pra cada arcada. Vazio
	// significa "vale pra qualquer arcada" (não se aplica a "manutencao" nem
	// a "mi_colocado"/"mi_removido", que não têm noção de arcada). Ver
	// validateAutoTrigger pra como dois procedimentos podem coexistir no
	// mesmo AutoTrigger com arcadas diferentes, e
	// ProntuarioOdontograma.archForTooth no frontend pra como a arcada do
	// dente marcado decide qual procedimento é lançado.
	TriggerArch string `json:"triggerArch"` // "" | "superior" | "inferior"
	// MarksToothAusente, quando true, faz com que a conclusão de um item de
	// tratamento com este procedimento marque automaticamente o dente
	// correspondente como "ausente" no odontograma (ex: Extração) — ver
	// handleTreatmentItemComplete. Não tem efeito em itens sem dente.
	MarksToothAusente bool   `json:"marksToothAusente"`
	CreatedAt         string `json:"createdAt"`
	UpdatedAt         string `json:"updatedAt"`
}

var ErrNotFound = errors.New("procedimento não encontrado")

var validAutoTriggers = map[string]bool{
	"": true, "colado": true, "removido": true, "manutencao": true,
	"mi_colocado": true, "mi_removido": true,
}

// archlessTriggers não distinguem arcada — igual "manutencao" já era,
// "mi_colocado"/"mi_removido" também não têm noção de arcada (mini-implante
// não é um bracket colado num arco específico).
var archlessTriggers = map[string]bool{"manutencao": true, "mi_colocado": true, "mi_removido": true}
var validTriggerArches = map[string]bool{"": true, "superior": true, "inferior": true}

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func (s *Service) List() ([]Procedure, error) {
	rows, err := s.db.Query(
		`SELECT id, name, default_cost, auto_trigger, trigger_arch, marks_tooth_ausente, created_at, updated_at FROM procedures ORDER BY name`,
	)
	if err != nil {
		return nil, fmt.Errorf("listar procedimentos: %w", err)
	}
	defer rows.Close()

	procs := []Procedure{}
	for rows.Next() {
		var p Procedure
		if err := rows.Scan(&p.ID, &p.Name, &p.DefaultCost, &p.AutoTrigger, &p.TriggerArch, &p.MarksToothAusente, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, fmt.Errorf("ler procedimento: %w", err)
		}
		procs = append(procs, p)
	}
	return procs, rows.Err()
}

func (s *Service) Get(id string) (Procedure, error) {
	var p Procedure
	err := s.db.QueryRow(
		`SELECT id, name, default_cost, auto_trigger, trigger_arch, marks_tooth_ausente, created_at, updated_at FROM procedures WHERE id = ?`,
		id,
	).Scan(&p.ID, &p.Name, &p.DefaultCost, &p.AutoTrigger, &p.TriggerArch, &p.MarksToothAusente, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Procedure{}, ErrNotFound
	}
	if err != nil {
		return Procedure{}, fmt.Errorf("buscar procedimento: %w", err)
	}
	return p, nil
}

// validateAutoTrigger garante que no máximo um procedimento reivindique cada
// combinação de gatilho+arcada — um procedimento com arcada vazia ("vale
// pra qualquer arcada") conflita com qualquer outro que já tenha o mesmo
// gatilho, seja qual for a arcada dele; um procedimento com arcada
// específica só conflita com outro de arcada vazia ou da mesma arcada.
func (s *Service) validateAutoTrigger(id, trigger, arch string) error {
	if !validAutoTriggers[trigger] {
		return errors.New("gatilho automático inválido")
	}
	if !validTriggerArches[arch] {
		return errors.New("arcada do gatilho inválida")
	}
	if trigger == "" {
		return nil
	}
	if archlessTriggers[trigger] && arch != "" {
		return errors.New("esse gatilho não distingue arcada")
	}

	query := `SELECT name FROM procedures WHERE auto_trigger = ? AND id != ?`
	args := []interface{}{trigger, id}
	if arch != "" {
		query += ` AND (trigger_arch = '' OR trigger_arch = ?)`
		args = append(args, arch)
	}

	var existingName string
	err := s.db.QueryRow(query, args...).Scan(&existingName)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("verificar gatilho automático: %w", err)
	}
	return fmt.Errorf("o procedimento %q já é o gatilho automático para esse evento/arcada", existingName)
}

func (s *Service) Create(p Procedure) (Procedure, error) {
	if p.Name == "" {
		return Procedure{}, errors.New("nome do procedimento é obrigatório")
	}
	p.ID = uuid.NewString()
	if err := s.validateAutoTrigger(p.ID, p.AutoTrigger, p.TriggerArch); err != nil {
		return Procedure{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	p.CreatedAt, p.UpdatedAt = now, now

	_, err := s.db.Exec(
		`INSERT INTO procedures (id, name, default_cost, auto_trigger, trigger_arch, marks_tooth_ausente, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.DefaultCost, p.AutoTrigger, p.TriggerArch, p.MarksToothAusente, p.CreatedAt, p.UpdatedAt,
	)
	if err != nil {
		return Procedure{}, fmt.Errorf("criar procedimento: %w", err)
	}
	return p, nil
}

func (s *Service) Update(id string, p Procedure) (Procedure, error) {
	if p.Name == "" {
		return Procedure{}, errors.New("nome do procedimento é obrigatório")
	}
	if err := s.validateAutoTrigger(id, p.AutoTrigger, p.TriggerArch); err != nil {
		return Procedure{}, err
	}
	p.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	res, err := s.db.Exec(
		`UPDATE procedures SET name = ?, default_cost = ?, auto_trigger = ?, trigger_arch = ?, marks_tooth_ausente = ?, updated_at = ? WHERE id = ?`,
		p.Name, p.DefaultCost, p.AutoTrigger, p.TriggerArch, p.MarksToothAusente, p.UpdatedAt, id,
	)
	if err != nil {
		return Procedure{}, fmt.Errorf("atualizar procedimento: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Procedure{}, ErrNotFound
	}
	p.ID = id
	return p, nil
}

func (s *Service) Delete(id string) error {
	res, err := s.db.Exec(`DELETE FROM procedures WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("excluir procedimento: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
