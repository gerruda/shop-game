package store

import (
	"context"

	"shopgame/internal/domain"
)

// AllOperations returns every ledger entry of a shop, oldest first.
// It is used by the reconciliation report.
func (s *Store) AllOperations(ctx context.Context, shopID int64) ([]domain.Operation, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+operationColumns+` FROM operation WHERE shop_id = ? ORDER BY id`, shopID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Operation
	for rows.Next() {
		o, err := scanOperation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// ListCustomers returns the seeded customer names used as sale counterparties.
func (s *Store) ListCustomers(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name FROM customer ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// OpenShop inserts a new shop and updates the game (player money) atomically.
func (s *Store) OpenShop(ctx context.Context, shop *domain.Shop, game *domain.Game) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := insertShop(ctx, tx, shop); err != nil {
		return err
	}
	if err := updateGame(ctx, tx, *game); err != nil {
		return err
	}
	return tx.Commit()
}
