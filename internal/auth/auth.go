package auth

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const sessionTTL = 30 * 24 * time.Hour

var (
	ErrInvalidCredentials = errors.New("usuário ou senha inválidos")
	ErrUsernameTaken      = errors.New("nome de usuário já existe")
	ErrSessionNotFound    = errors.New("sessão inválida ou expirada")
	ErrLastUser           = errors.New("não é possível excluir o último usuário do sistema")
	ErrNotFound           = errors.New("usuário não encontrado")
)

type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	// Dados profissionais usados para compor o cabeçalho do receituário/
	// atestado — todos opcionais, preenchidos via UpdateProfile.
	FullName  string `json:"fullName,omitempty"`
	Specialty string `json:"specialty,omitempty"`
	Title     string `json:"title,omitempty"`
	CRO       string `json:"cro,omitempty"`
	Address   string `json:"address,omitempty"`
	Phone     string `json:"phone,omitempty"`
	Email     string `json:"email,omitempty"`
}

// UserProfile agrupa os dados profissionais editáveis de um usuário — ver
// Service.UpdateProfile.
type UserProfile struct {
	FullName  string `json:"fullName"`
	Specialty string `json:"specialty"`
	Title     string `json:"title"`
	CRO       string `json:"cro"`
	Address   string `json:"address"`
	Phone     string `json:"phone"`
	Email     string `json:"email"`
}

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// HasAnyUser indica se já existe ao menos um usuário cadastrado (define se
// o app deve mostrar a tela de criação da primeira conta ou a de login).
func (s *Service) HasAnyUser() (bool, error) {
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return false, fmt.Errorf("contar usuários: %w", err)
	}
	return count > 0, nil
}

func normalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

// insertUser valida e grava um novo usuário, sem mexer em sessões — usado
// tanto por CreateUser (primeiro acesso, já loga automaticamente) quanto por
// CreateAdditionalUser (cadastro de mais uma conta por um usuário já logado,
// que não deve ter sua própria sessão substituída).
func (s *Service) insertUser(username, password string) (User, error) {
	username = normalizeUsername(username)
	if username == "" {
		return User{}, errors.New("nome de usuário é obrigatório")
	}
	if len(password) < 6 {
		return User{}, errors.New("senha deve ter ao menos 6 caracteres")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, fmt.Errorf("gerar hash da senha: %w", err)
	}

	user := User{ID: uuid.NewString(), Username: username}
	_, err = s.db.Exec(
		`INSERT INTO users (id, username, password_hash) VALUES (?, ?, ?)`,
		user.ID, user.Username, string(hash),
	)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return User{}, ErrUsernameTaken
		}
		return User{}, fmt.Errorf("criar usuário: %w", err)
	}
	return user, nil
}

// CreateUser cadastra um novo usuário (identificado pelo primeiro nome) e já
// retorna uma sessão ativa, evitando um segundo passo de login após o setup.
func (s *Service) CreateUser(username, password string) (User, string, error) {
	user, err := s.insertUser(username, password)
	if err != nil {
		return User{}, "", err
	}
	token, err := s.createSession(user.ID)
	if err != nil {
		return User{}, "", err
	}
	return user, token, nil
}

// CreateAdditionalUser cadastra mais uma conta de login (usado pela tela de
// Usuários, por alguém que já está logado) sem criar/alterar nenhuma sessão.
func (s *Service) CreateAdditionalUser(username, password string) (User, error) {
	return s.insertUser(username, password)
}

// ListUsers retorna todas as contas cadastradas, ordenadas por nome.
func (s *Service) ListUsers() ([]User, error) {
	rows, err := s.db.Query(
		`SELECT id, username, COALESCE(full_name, ''), COALESCE(specialty, ''), COALESCE(title, ''),
		        COALESCE(cro, ''), COALESCE(address, ''), COALESCE(phone, ''), COALESCE(email, '')
		 FROM users ORDER BY username`,
	)
	if err != nil {
		return nil, fmt.Errorf("listar usuários: %w", err)
	}
	defer rows.Close()

	users := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.FullName, &u.Specialty, &u.Title, &u.CRO, &u.Address, &u.Phone, &u.Email); err != nil {
			return nil, fmt.Errorf("ler usuário: %w", err)
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// UpdateProfile grava os dados profissionais de um usuário (usados para
// compor o cabeçalho do receituário/atestado). Não mexe em username/senha.
func (s *Service) UpdateProfile(id string, p UserProfile) (User, error) {
	res, err := s.db.Exec(
		`UPDATE users SET full_name = ?, specialty = ?, title = ?, cro = ?, address = ?, phone = ?, email = ? WHERE id = ?`,
		p.FullName, p.Specialty, p.Title, p.CRO, p.Address, p.Phone, p.Email, id,
	)
	if err != nil {
		return User{}, fmt.Errorf("atualizar perfil do usuário: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return User{}, ErrNotFound
	}
	return s.GetUser(id)
}

// GetUser busca um único usuário (com seus dados de perfil) pelo id.
func (s *Service) GetUser(id string) (User, error) {
	row := s.db.QueryRow(
		`SELECT id, username, COALESCE(full_name, ''), COALESCE(specialty, ''), COALESCE(title, ''),
		        COALESCE(cro, ''), COALESCE(address, ''), COALESCE(phone, ''), COALESCE(email, '')
		 FROM users WHERE id = ?`,
		id,
	)
	var u User
	if err := row.Scan(&u.ID, &u.Username, &u.FullName, &u.Specialty, &u.Title, &u.CRO, &u.Address, &u.Phone, &u.Email); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, fmt.Errorf("buscar usuário: %w", err)
	}
	return u, nil
}

// DeleteUser remove uma conta, exceto se for a última restante — isso
// trancaria todo mundo pra fora do sistema.
func (s *Service) DeleteUser(id string) error {
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&total); err != nil {
		return fmt.Errorf("contar usuários: %w", err)
	}
	if total <= 1 {
		return ErrLastUser
	}

	res, err := s.db.Exec(`DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("excluir usuário: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Authenticate confere usuário/senha e, se válidos, cria uma nova sessão.
func (s *Service) Authenticate(username, password string) (User, string, error) {
	username = normalizeUsername(username)

	var user User
	var hash string
	err := s.db.QueryRow(
		`SELECT id, username, password_hash FROM users WHERE username = ?`, username,
	).Scan(&user.ID, &user.Username, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, "", ErrInvalidCredentials
	}
	if err != nil {
		return User{}, "", fmt.Errorf("consultar usuário: %w", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return User{}, "", ErrInvalidCredentials
	}

	token, err := s.createSession(user.ID)
	if err != nil {
		return User{}, "", err
	}
	return user, token, nil
}

func (s *Service) createSession(userID string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("gerar token de sessão: %w", err)
	}
	token := hex.EncodeToString(raw)

	_, err := s.db.Exec(
		`INSERT INTO sessions (token, user_id, expires_at) VALUES (?, ?, ?)`,
		token, userID, time.Now().Add(sessionTTL).UTC().Format(time.RFC3339),
	)
	if err != nil {
		return "", fmt.Errorf("salvar sessão: %w", err)
	}
	return token, nil
}

// ValidateSession retorna o usuário dono do token, se a sessão existir e não
// tiver expirado.
func (s *Service) ValidateSession(token string) (User, error) {
	if token == "" {
		return User{}, ErrSessionNotFound
	}

	var user User
	var expiresAtRaw string
	err := s.db.QueryRow(
		`SELECT u.id, u.username, COALESCE(u.full_name, ''), COALESCE(u.specialty, ''), COALESCE(u.title, ''),
		        COALESCE(u.cro, ''), COALESCE(u.address, ''), COALESCE(u.phone, ''), COALESCE(u.email, ''),
		        s.expires_at
		 FROM sessions s JOIN users u ON u.id = s.user_id
		 WHERE s.token = ?`, token,
	).Scan(&user.ID, &user.Username, &user.FullName, &user.Specialty, &user.Title,
		&user.CRO, &user.Address, &user.Phone, &user.Email, &expiresAtRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrSessionNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("consultar sessão: %w", err)
	}

	expiresAt, err := time.Parse(time.RFC3339, expiresAtRaw)
	if err != nil {
		return User{}, fmt.Errorf("data de expiração inválida: %w", err)
	}
	if time.Now().UTC().After(expiresAt) {
		_, _ = s.db.Exec(`DELETE FROM sessions WHERE token = ?`, token)
		return User{}, ErrSessionNotFound
	}

	return user, nil
}

// Logout invalida a sessão associada ao token.
func (s *Service) Logout(token string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE token = ?`, token)
	if err != nil {
		return fmt.Errorf("remover sessão: %w", err)
	}
	return nil
}
