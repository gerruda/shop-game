package store

import (
	"context"
	"database/sql"

	"shopgame/internal/domain"
)

// Plan describes one atomic mutation of the game world.
//
// Engine computes the new values as pure functions; Apply persists them in a
// single SQLite transaction together with the ledger entry that explains them.
type Plan struct {
	Operation     domain.Operation
	Shop          *domain.Shop
	Inventory     *domain.Inventory
	Game          *domain.Game
	Rule          *domain.AutomationRule
	Demand        *domain.DemandModel
	DemandHistory *domain.DemandHistoryEntry
}

// Apply persists a Plan atomically and returns the inserted operation id.
func (s *Store) Apply(ctx context.Context, p Plan) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	id, err := applyTx(ctx, tx, p)
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// ApplyAll persists several plans in one transaction (used for whole game days).
func (s *Store) ApplyAll(ctx context.Context, plans []Plan) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, p := range plans {
		if _, err := applyTx(ctx, tx, p); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func applyTx(ctx context.Context, tx *sql.Tx, p Plan) (int64, error) {
	var opID int64
	var err error
	if p.Operation.Type != "" {
		opID, err = insertOperation(ctx, tx, &p.Operation)
		if err != nil {
			return 0, err
		}
	}
	if p.Shop != nil {
		if err := updateShop(ctx, tx, *p.Shop); err != nil {
			return 0, err
		}
	}
	if p.Inventory != nil {
		if err := upsertInventory(ctx, tx, *p.Inventory); err != nil {
			return 0, err
		}
	}
	if p.Game != nil {
		if err := updateGame(ctx, tx, *p.Game); err != nil {
			return 0, err
		}
	}
	if p.Rule != nil {
		if err := updateRule(ctx, tx, *p.Rule); err != nil {
			return 0, err
		}
	}
	if p.Demand != nil {
		if err := upsertDemand(ctx, tx, *p.Demand); err != nil {
			return 0, err
		}
	}
	if p.DemandHistory != nil {
		if err := insertDemandHistory(ctx, tx, *p.DemandHistory); err != nil {
			return 0, err
		}
	}
	return opID, nil
}
