// Package store is the SQLite persistence layer.
//
// Business rules live in internal/engine; this package only reads and writes
// domain objects, plus an atomic Apply for composite operations.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"shopgame/internal/domain"
	"shopgame/migrations"
)

// ErrNotFound is returned when a requested entity does not exist.
var ErrNotFound = errors.New("store: not found")

// Store wraps a SQLite database.
type Store struct {
	db *sql.DB
}

// Open opens (or creates) the SQLite database at path, applies the schema and
// seeds the initial game when the database is empty.
func Open(ctx context.Context, path string) (*Store, error) {
	dsn := "file:" + path +
		"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// SQLite allows one writer; serialising connections keeps the prototype free
	// from "database is locked" surprises.
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	s := &Store{db: db}
	if err := s.Migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.Seed(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// New wraps an existing connection (used by tests and custom setups).
func New(db *sql.DB) *Store { return &Store{db: db} }

// DB exposes the underlying handle.
func (s *Store) DB() *sql.DB { return s.db }

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Migrate applies the embedded schema. Every statement is idempotent.
func (s *Store) Migrate(ctx context.Context) error {
	return execScript(ctx, s.db, migrations.Schema)
}

// execScript splits a script on ";" and runs each non-empty statement.
// The schema contains no semicolons inside string literals, so splitting is safe.
func execScript(ctx context.Context, db *sql.DB, script string) error {
	for _, raw := range strings.Split(script, ";") {
		stmt := strings.TrimSpace(raw)
		if stmt == "" {
			continue
		}
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate statement %q: %w", firstLine(stmt), err)
		}
	}
	return nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 60 {
		s = s[:60] + "…"
	}
	return s
}

// parseTime accepts the formats SQLite may produce.
func parseTime(v sql.NullString) time.Time {
	if !v.Valid || v.String == "" {
		return time.Time{}
	}
	for _, layout := range []string{
		"2006-01-02 15:04:05",
		time.RFC3339,
		"2006-01-02T15:04:05Z",
	} {
		if t, err := time.Parse(layout, v.String); err == nil {
			return t
		}
	}
	return time.Time{}
}

// Seed inserts the initial game world when the database has no game yet.
func (s *Store) Seed(ctx context.Context) error {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM game`).Scan(&count); err != nil {
		return fmt.Errorf("seed count game: %w", err)
	}
	if count > 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("seed begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO game (id, stage, day, player_money) VALUES (1, 'stall', 1, 0)`); err != nil {
		return fmt.Errorf("seed game: %w", err)
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO shop (name, kind, opened_day, money, initial_money) VALUES (?, 'stall', 1, 5000, 5000)`,
		"Ларёк у дома")
	if err != nil {
		return fmt.Errorf("seed shop: %w", err)
	}
	shopID, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("seed shop id: %w", err)
	}

	type seedProduct struct {
		name, unit, category string
		buy, sell            int64
		baseDemand           float64
		stock                int
	}
	products := []seedProduct{
		{"Кофе", "стакан", "Напитки", 30, 60, 5, 15},
		{"Чай", "стакан", "Напитки", 20, 45, 4, 15},
		{"Булочка", "шт", "Выпечка", 25, 55, 6, 10},
		{"Вода", "бутылка", "Напитки", 15, 35, 8, 20},
		{"Шоколад", "шт", "Снеки", 40, 80, 3, 10},
		{"Сэндвич", "шт", "Еда", 55, 110, 4, 8},
	}
	for _, p := range products {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO product (name, unit, buy_price, sell_price, category, available_from_stage)
			 VALUES (?, ?, ?, ?, ?, 'stall')`,
			p.name, p.unit, p.buy, p.sell, p.category)
		if err != nil {
			return fmt.Errorf("seed product %q: %w", p.name, err)
		}
		pid, err := res.LastInsertId()
		if err != nil {
			return fmt.Errorf("seed product id: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO inventory (shop_id, product_id, qty) VALUES (?, ?, ?)`,
			shopID, pid, p.stock); err != nil {
			return fmt.Errorf("seed inventory: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO demand_model (product_id, base_demand, weight, window, updated_day) VALUES (?, ?, 1.0, 7, 1)`,
			pid, p.baseDemand); err != nil {
			return fmt.Errorf("seed demand: %w", err)
		}
	}

	for _, name := range []string{"Ольга", "Дмитрий", "Анна", "Сергей", "Мария"} {
		if _, err := tx.ExecContext(ctx, `INSERT INTO customer (name) VALUES (?)`, name); err != nil {
			return fmt.Errorf("seed customer: %w", err)
		}
	}
	for _, name := range []string{`ООО "КофеОпт"`, `ПК "Хлебный дом"`, `ООО "СнекТорг"`} {
		if _, err := tx.ExecContext(ctx, `INSERT INTO supplier (name) VALUES (?)`, name); err != nil {
			return fmt.Errorf("seed supplier: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("seed commit: %w", err)
	}
	return nil
}

// ResetGame deletes all mutable data and re-seeds a fresh game.
func (s *Store) ResetGame(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, table := range []string{
		"demand_history", "demand_model", "automation_rule", "operation",
		"inventory", "product", "shop", "customer", "supplier", "game",
	} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table); err != nil { //nolint:gosec // table comes from a fixed internal list
			return fmt.Errorf("reset %s: %w", table, err)
		}
	}
	// Restart AUTOINCREMENT sequences so a reset game has stable ids (1,2,3...).
	if _, err := tx.ExecContext(ctx, `DELETE FROM sqlite_sequence`); err != nil {
		return fmt.Errorf("reset sequences: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.Seed(ctx)
}

// ensure the domain package is referenced when only types are used in this file.
var _ = domain.StageStall
