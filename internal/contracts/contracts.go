// Package contracts gerencia modelos de contrato/termo de consentimento
// (cadastrados em Configurações) e as instâncias geradas para um paciente
// específico, já personalizadas com os dados dele — cada instância guarda
// um snapshot do texto já substituído (RenderedBody), imutável mesmo que o
// modelo original seja editado ou excluído depois.
package contracts

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"odontoarch/internal/patients"
)

type Template struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type Instance struct {
	ID            string `json:"id"`
	PatientID     string `json:"patientId"`
	TemplateID    string `json:"templateId,omitempty"`
	Title         string `json:"title"`
	RenderedBody  string `json:"renderedBody"`
	CreatedBy     string `json:"createdBy,omitempty"`
	CreatedByName string `json:"createdByName,omitempty"`
	CreatedAt     string `json:"createdAt"`
}

var ErrNotFound = errors.New("registro não encontrado")

type TemplateService struct {
	db *sql.DB
}

func NewTemplateService(db *sql.DB) *TemplateService {
	return &TemplateService{db: db}
}

func (s *TemplateService) List() ([]Template, error) {
	rows, err := s.db.Query(`SELECT id, title, body, created_at, updated_at FROM document_templates ORDER BY title`)
	if err != nil {
		return nil, fmt.Errorf("listar modelos de contrato: %w", err)
	}
	defer rows.Close()

	templates := []Template{}
	for rows.Next() {
		var t Template
		if err := rows.Scan(&t.ID, &t.Title, &t.Body, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, fmt.Errorf("ler modelo de contrato: %w", err)
		}
		templates = append(templates, t)
	}
	return templates, rows.Err()
}

func (s *TemplateService) Get(id string) (Template, error) {
	var t Template
	err := s.db.QueryRow(`SELECT id, title, body, created_at, updated_at FROM document_templates WHERE id = ?`, id).
		Scan(&t.ID, &t.Title, &t.Body, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Template{}, ErrNotFound
	}
	if err != nil {
		return Template{}, fmt.Errorf("buscar modelo de contrato: %w", err)
	}
	return t, nil
}

func (s *TemplateService) validate(t Template) error {
	if t.Title == "" {
		return errors.New("título do modelo é obrigatório")
	}
	if t.Body == "" {
		return errors.New("texto do modelo é obrigatório")
	}
	return nil
}

func (s *TemplateService) Create(t Template) (Template, error) {
	if err := s.validate(t); err != nil {
		return Template{}, err
	}
	t.ID = uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	t.CreatedAt, t.UpdatedAt = now, now

	_, err := s.db.Exec(
		`INSERT INTO document_templates (id, title, body, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		t.ID, t.Title, t.Body, t.CreatedAt, t.UpdatedAt,
	)
	if err != nil {
		return Template{}, fmt.Errorf("criar modelo de contrato: %w", err)
	}
	return t, nil
}

func (s *TemplateService) Update(id string, t Template) (Template, error) {
	if err := s.validate(t); err != nil {
		return Template{}, err
	}
	t.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	res, err := s.db.Exec(
		`UPDATE document_templates SET title = ?, body = ?, updated_at = ? WHERE id = ?`,
		t.Title, t.Body, t.UpdatedAt, id,
	)
	if err != nil {
		return Template{}, fmt.Errorf("atualizar modelo de contrato: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Template{}, ErrNotFound
	}
	t.ID = id
	return t, nil
}

func (s *TemplateService) Delete(id string) error {
	res, err := s.db.Exec(`DELETE FROM document_templates WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("excluir modelo de contrato: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

type InstanceService struct {
	db        *sql.DB
	templates *TemplateService
}

func NewInstanceService(db *sql.DB, templates *TemplateService) *InstanceService {
	return &InstanceService{db: db, templates: templates}
}

// substitutePlaceholders troca as variáveis do modelo pelos dados do
// paciente — suporta {{paciente_nome}}, {{paciente_cpf}},
// {{paciente_data_nascimento}} e {{data_atual}}.
func substitutePlaceholders(body string, p patients.Patient) string {
	replacer := strings.NewReplacer(
		"{{paciente_nome}}", p.Name,
		"{{paciente_cpf}}", p.CPF,
		"{{paciente_data_nascimento}}", formatDateOnlyBR(p.BirthDate),
		"{{data_atual}}", formatDateOnlyBR(time.Now().Format("2006-01-02")),
	)
	return replacer.Replace(body)
}

func formatDateOnlyBR(iso string) string {
	if iso == "" {
		return ""
	}
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	return t.Format("02/01/2006")
}

// Create gera uma nova instância de contrato para o paciente a partir de um
// modelo — o texto já sai personalizado e é gravado como snapshot
// (RenderedBody), então edições futuras no modelo não afetam contratos já
// gerados.
func (s *InstanceService) Create(patientID, templateID string, patient patients.Patient, createdBy string) (Instance, error) {
	tmpl, err := s.templates.Get(templateID)
	if err != nil {
		return Instance{}, err
	}

	inst := Instance{
		ID: uuid.NewString(), PatientID: patientID, TemplateID: templateID,
		Title: tmpl.Title, RenderedBody: substitutePlaceholders(tmpl.Body, patient),
		CreatedBy: createdBy, CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}

	var createdByArg interface{}
	if inst.CreatedBy != "" {
		createdByArg = inst.CreatedBy
	}
	_, err = s.db.Exec(
		`INSERT INTO contract_instances (id, patient_id, template_id, title, rendered_body, created_by, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		inst.ID, inst.PatientID, inst.TemplateID, inst.Title, inst.RenderedBody, createdByArg, inst.CreatedAt,
	)
	if err != nil {
		return Instance{}, fmt.Errorf("gerar contrato: %w", err)
	}
	return inst, nil
}

func (s *InstanceService) Get(id string) (Instance, error) {
	row := s.db.QueryRow(
		`SELECT i.id, i.patient_id, COALESCE(i.template_id, ''), i.title, i.rendered_body,
		        COALESCE(i.created_by, ''), COALESCE(u.username, ''), i.created_at
		 FROM contract_instances i
		 LEFT JOIN users u ON u.id = i.created_by
		 WHERE i.id = ?`,
		id,
	)
	var inst Instance
	if err := row.Scan(&inst.ID, &inst.PatientID, &inst.TemplateID, &inst.Title, &inst.RenderedBody,
		&inst.CreatedBy, &inst.CreatedByName, &inst.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Instance{}, ErrNotFound
		}
		return Instance{}, fmt.Errorf("buscar contrato: %w", err)
	}
	return inst, nil
}

func (s *InstanceService) ListByPatient(patientID string) ([]Instance, error) {
	rows, err := s.db.Query(
		`SELECT i.id, i.patient_id, COALESCE(i.template_id, ''), i.title, i.rendered_body,
		        COALESCE(i.created_by, ''), COALESCE(u.username, ''), i.created_at
		 FROM contract_instances i
		 LEFT JOIN users u ON u.id = i.created_by
		 WHERE i.patient_id = ? ORDER BY i.created_at DESC`,
		patientID,
	)
	if err != nil {
		return nil, fmt.Errorf("listar contratos: %w", err)
	}
	defer rows.Close()

	list := []Instance{}
	for rows.Next() {
		var inst Instance
		if err := rows.Scan(&inst.ID, &inst.PatientID, &inst.TemplateID, &inst.Title, &inst.RenderedBody,
			&inst.CreatedBy, &inst.CreatedByName, &inst.CreatedAt); err != nil {
			return nil, fmt.Errorf("ler contrato: %w", err)
		}
		list = append(list, inst)
	}
	return list, rows.Err()
}
