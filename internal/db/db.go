package db

import (
	"database/sql"
	"embed"
	"fmt"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Open abre (criando se necessário) o banco SQLite no diretório de dados do
// usuário e aplica as migrations pendentes.
func Open() (*sql.DB, error) {
	path, err := DatabasePath()
	if err != nil {
		return nil, fmt.Errorf("resolver caminho do banco: %w", err)
	}

	dsn := path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)"
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("abrir banco: %w", err)
	}
	// SQLite não lida bem com múltiplas conexões escrevendo em paralelo;
	// como o app é single-user local, uma única conexão evita "database is locked".
	conn.SetMaxOpenConns(1)

	goose.SetBaseFS(migrationsFS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		return nil, fmt.Errorf("configurar dialeto de migration: %w", err)
	}
	if err := goose.Up(conn, "migrations"); err != nil {
		return nil, fmt.Errorf("aplicar migrations: %w", err)
	}

	return conn, nil
}
