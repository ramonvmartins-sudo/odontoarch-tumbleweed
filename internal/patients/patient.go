package patients

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Patient struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	BirthDate         string `json:"birthDate"`
	Phone             string `json:"phone"`
	Email             string `json:"email"`
	CPF               string `json:"cpf"`
	InsuranceType     string `json:"insuranceType"` // particular | convenio
	InsuranceName     string `json:"insuranceName"`
	MedicalHistory    string `json:"medicalHistory"`
	Allergies         string `json:"allergies"`
	Alerts            string `json:"alerts"`
	Notes             string `json:"notes"`
	AddressStreet     string `json:"addressStreet"`
	AddressNumber     string `json:"addressNumber"`
	AddressComplement string `json:"addressComplement"`
	AddressDistrict   string `json:"addressDistrict"`
	AddressCity       string `json:"addressCity"`
	AddressState      string `json:"addressState"`
	AddressZip        string `json:"addressZip"`
	CreatedBy         string `json:"createdBy,omitempty"`
	CreatedByName     string `json:"createdByName,omitempty"`
	UpdatedBy         string `json:"updatedBy,omitempty"`
	UpdatedByName     string `json:"updatedByName,omitempty"`
	CreatedAt         string `json:"createdAt"`
	UpdatedAt         string `json:"updatedAt"`
}

var ErrNotFound = errors.New("paciente não encontrado")

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func (s *Service) validate(p *Patient) error {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return errors.New("nome é obrigatório")
	}
	if p.InsuranceType == "" {
		p.InsuranceType = "particular"
	}
	if p.InsuranceType != "particular" && p.InsuranceType != "convenio" {
		return errors.New("tipo de convênio inválido")
	}
	return nil
}

// List retorna pacientes ordenados por nome, com filtro opcional por texto
// (nome, telefone, cpf ou email).
const selectColumns = `p.id, p.name, p.birth_date, p.phone, p.email, p.cpf, p.insurance_type, p.insurance_name,
	                  p.medical_history, p.allergies, p.alerts, p.notes,
	                  p.address_street, p.address_number, p.address_complement, p.address_district,
	                  p.address_city, p.address_state, p.address_zip,
	                  COALESCE(p.created_by, ''), COALESCE(cu.username, ''),
	                  COALESCE(p.updated_by, ''), COALESCE(uu.username, ''),
	                  p.created_at, p.updated_at`

const fromClause = ` FROM patients p
	          LEFT JOIN users cu ON cu.id = p.created_by
	          LEFT JOIN users uu ON uu.id = p.updated_by`

func (s *Service) List(search string) ([]Patient, error) {
	query := `SELECT ` + selectColumns + fromClause
	args := []interface{}{}
	if search = strings.TrimSpace(search); search != "" {
		query += ` WHERE p.name LIKE ? OR p.phone LIKE ? OR p.cpf LIKE ? OR p.email LIKE ?`
		like := "%" + search + "%"
		args = append(args, like, like, like, like)
	}
	query += ` ORDER BY p.name COLLATE NOCASE`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("listar pacientes: %w", err)
	}
	defer rows.Close()

	patients := []Patient{}
	for rows.Next() {
		var p Patient
		if err := scanPatient(rows, &p); err != nil {
			return nil, fmt.Errorf("ler paciente: %w", err)
		}
		patients = append(patients, p)
	}
	return patients, rows.Err()
}

// ListBornOnDate retorna pacientes cujo aniversário (mês-dia de birth_date)
// bate com monthDay (formato "MM-DD").
func (s *Service) ListBornOnDate(monthDay string) ([]Patient, error) {
	query := `SELECT ` + selectColumns + fromClause + `
		 WHERE p.birth_date IS NOT NULL AND p.birth_date != '' AND strftime('%m-%d', p.birth_date) = ?
		 ORDER BY p.name COLLATE NOCASE`
	rows, err := s.db.Query(query, monthDay)
	if err != nil {
		return nil, fmt.Errorf("listar aniversariantes: %w", err)
	}
	defer rows.Close()

	patients := []Patient{}
	for rows.Next() {
		var p Patient
		if err := scanPatient(rows, &p); err != nil {
			return nil, fmt.Errorf("ler paciente: %w", err)
		}
		patients = append(patients, p)
	}
	return patients, rows.Err()
}

func (s *Service) Get(id string) (Patient, error) {
	row := s.db.QueryRow(
		`SELECT `+selectColumns+fromClause+` WHERE p.id = ?`, id,
	)
	var p Patient
	if err := scanPatient(row, &p); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Patient{}, ErrNotFound
		}
		return Patient{}, fmt.Errorf("buscar paciente: %w", err)
	}
	return p, nil
}

func (s *Service) Create(p Patient) (Patient, error) {
	if err := s.validate(&p); err != nil {
		return Patient{}, err
	}
	p.ID = uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	p.CreatedAt, p.UpdatedAt = now, now

	var createdBy, updatedBy interface{}
	if p.CreatedBy != "" {
		createdBy = p.CreatedBy
	}
	if p.UpdatedBy != "" {
		updatedBy = p.UpdatedBy
	}

	_, err := s.db.Exec(
		`INSERT INTO patients (id, name, birth_date, phone, email, cpf, insurance_type, insurance_name,
		                        medical_history, allergies, alerts, notes,
		                        address_street, address_number, address_complement, address_district,
		                        address_city, address_state, address_zip,
		                        created_by, updated_by, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.BirthDate, p.Phone, p.Email, p.CPF, p.InsuranceType, p.InsuranceName,
		p.MedicalHistory, p.Allergies, p.Alerts, p.Notes,
		p.AddressStreet, p.AddressNumber, p.AddressComplement, p.AddressDistrict,
		p.AddressCity, p.AddressState, p.AddressZip,
		createdBy, updatedBy, p.CreatedAt, p.UpdatedAt,
	)
	if err != nil {
		return Patient{}, fmt.Errorf("criar paciente: %w", err)
	}
	return s.Get(p.ID)
}

func (s *Service) Update(id string, p Patient) (Patient, error) {
	if err := s.validate(&p); err != nil {
		return Patient{}, err
	}
	p.ID = id
	p.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	var updatedBy interface{}
	if p.UpdatedBy != "" {
		updatedBy = p.UpdatedBy
	}

	res, err := s.db.Exec(
		`UPDATE patients SET name = ?, birth_date = ?, phone = ?, email = ?, cpf = ?,
		                      insurance_type = ?, insurance_name = ?, medical_history = ?,
		                      allergies = ?, alerts = ?, notes = ?,
		                      address_street = ?, address_number = ?, address_complement = ?, address_district = ?,
		                      address_city = ?, address_state = ?, address_zip = ?,
		                      updated_by = ?, updated_at = ?
		 WHERE id = ?`,
		p.Name, p.BirthDate, p.Phone, p.Email, p.CPF, p.InsuranceType, p.InsuranceName,
		p.MedicalHistory, p.Allergies, p.Alerts, p.Notes,
		p.AddressStreet, p.AddressNumber, p.AddressComplement, p.AddressDistrict,
		p.AddressCity, p.AddressState, p.AddressZip,
		updatedBy, p.UpdatedAt, id,
	)
	if err != nil {
		return Patient{}, fmt.Errorf("atualizar paciente: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Patient{}, ErrNotFound
	}
	return s.Get(id)
}

func (s *Service) Delete(id string) error {
	res, err := s.db.Exec(`DELETE FROM patients WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("excluir paciente: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

type scanner interface {
	Scan(dest ...interface{}) error
}

func scanPatient(row scanner, p *Patient) error {
	var birthDate, phone, email, cpf, insuranceName, medicalHistory, allergies, alerts, notes sql.NullString
	if err := row.Scan(
		&p.ID, &p.Name, &birthDate, &phone, &email, &cpf, &p.InsuranceType, &insuranceName,
		&medicalHistory, &allergies, &alerts, &notes,
		&p.AddressStreet, &p.AddressNumber, &p.AddressComplement, &p.AddressDistrict,
		&p.AddressCity, &p.AddressState, &p.AddressZip,
		&p.CreatedBy, &p.CreatedByName, &p.UpdatedBy, &p.UpdatedByName,
		&p.CreatedAt, &p.UpdatedAt,
	); err != nil {
		return err
	}
	p.BirthDate = birthDate.String
	p.Phone = phone.String
	p.Email = email.String
	p.CPF = cpf.String
	p.InsuranceName = insuranceName.String
	p.MedicalHistory = medicalHistory.String
	p.Allergies = allergies.String
	p.Alerts = alerts.String
	p.Notes = notes.String
	return nil
}
