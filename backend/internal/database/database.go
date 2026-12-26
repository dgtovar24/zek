// Package database gestiona el acceso a PostgreSQL, las migraciones y el
// contexto de Row-Level Security de cada transacción.
package database

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // controlador para goose
	"github.com/pressly/goose/v3"

	"github.com/dgtovar24/zek/backend/internal/database/db"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Scope es el contexto RLS con el que se abre una transacción.
type Scope struct {
	OrgID  uuid.UUID
	UserID uuid.UUID
	Lookup string // hash de invitación o identificador público de un token
}

// Store envuelve el pool de conexiones.
type Store struct{ pool *pgxpool.Pool }

// Open conecta y espera a que la base de datos responda.
func Open(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, errors.New("ZEK_DATABASE_URL no es válida") // sin el DSN: lleva contraseña
	}
	for i := 0; ; i++ {
		if err = pool.Ping(ctx); err == nil {
			return &Store{pool}, nil
		}
		if i == 30 || ctx.Err() != nil {
			pool.Close()
			return nil, fmt.Errorf("PostgreSQL no responde: %w", err)
		}
		time.Sleep(time.Second)
	}
}

// Close cierra el pool.
func (s *Store) Close() { s.pool.Close() }

// Ping comprueba la conexión.
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// Tx ejecuta fn en una transacción con el contexto RLS indicado. Toda consulta
// del servidor pasa por aquí: sin contexto, RLS no devuelve ninguna fila.
func (s *Store) Tx(ctx context.Context, scope Scope, fn func(*db.Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := SetScope(ctx, q, scope); err != nil {
			return err
		}
		return fn(q)
	})
}

// Snapshot ejecuta fn sobre una foto fija y de solo lectura de la base de datos.
func (s *Store) Snapshot(ctx context.Context, fn func(*db.Queries) error) error {
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	return pgx.BeginTxFunc(ctx, s.pool, opts, func(tx pgx.Tx) error { return fn(db.New(tx)) })
}

// SetScope cambia el contexto RLS dentro de una transacción ya abierta.
func SetScope(ctx context.Context, q *db.Queries, scope Scope) error {
	return q.SetContext(ctx, db.SetContextParams{OrgID: optional(scope.OrgID), UserID: optional(scope.UserID), LookupKey: scope.Lookup})
}

func optional(id uuid.UUID) string {
	if id == uuid.Nil {
		return ""
	}
	return id.String()
}

// IsUnique indica si err viene de una restricción UNIQUE.
func IsUnique(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

// Describe resume un error para el log. El detalle de PostgreSQL incluye los
// valores de la fila, que no deben registrarse.
func Describe(err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return "PostgreSQL " + pg.Code + " " + pg.TableName + " " + pg.ConstraintName
	}
	return err.Error()
}

// IsNotFound indica que la consulta no devolvió filas.
func IsNotFound(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// Migrate crea o actualiza el rol zek_app y aplica las migraciones. Se ejecuta
// con el rol zek_migrator, nunca con el del servidor.
func Migrate(ctx context.Context, migratorDSN, appPassword string) error {
	conn, err := sql.Open("pgx", migratorDSN)
	if err != nil {
		return errors.New("ZEK_MIGRATOR_DATABASE_URL no es válida")
	}
	defer func() { _ = conn.Close() }()
	for i := 0; ; i++ {
		if err = conn.PingContext(ctx); err == nil {
			break
		}
		if i == 30 || ctx.Err() != nil {
			return fmt.Errorf("PostgreSQL no responde: %w", err)
		}
		time.Sleep(time.Second)
	}
	// CREATE ROLE no admite parámetros; format(%L) hace el escapado en el servidor.
	var exists bool
	if err := conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'zek_app')`).Scan(&exists); err != nil {
		return err
	}
	verb := "CREATE"
	if exists {
		verb = "ALTER"
	}
	var stmt string
	if err := conn.QueryRowContext(ctx,
		`SELECT format('%s ROLE zek_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS PASSWORD %L', $1::text, $2::text)`,
		verb, appPassword).Scan(&stmt); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, stmt); err != nil {
		return errors.New("no se pudo preparar el rol zek_app") // el error podría incluir la contraseña
	}
	goose.SetBaseFS(migrations)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.UpContext(ctx, conn, "migrations")
}
