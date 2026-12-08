package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"shopgame/internal/domain"
)

// queryer is satisfied by both *sql.DB and *sql.Tx, so CRUD helpers can run
// either standalone or inside a transaction.
type queryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type scanner interface {
	Scan(dest ...any) error
}

// --- game ------------------------------------------------------------------

func (s *Store) GetGame(ctx context.Context) (*domain.Game, error) {
	return getGame(ctx, s.db)
}

func getGame(ctx context.Context, q queryer) (*domain.Game, error) {
	var g domain.Game
	var stage string
	var created sql.NullString
	err := q.QueryRowContext(ctx,
		`SELECT id, stage, day, player_money, created_at FROM game WHERE id = 1`).
		Scan(&g.ID, &stage, &g.Day, &g.PlayerMoney, &created)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	g.Stage = domain.Stage(stage)
	g.CreatedAt = parseTime(created)
	return &g, nil
}

func (s *Store) UpdateGame(ctx context.Context, g *domain.Game) error {
	return updateGame(ctx, s.db, *g)
}

func updateGame(ctx context.Context, q queryer, g domain.Game) error {
	_, err := q.ExecContext(ctx,
		`UPDATE game SET stage = ?, day = ?, player_money = ? WHERE id = 1`,
		string(g.Stage), g.Day, g.PlayerMoney)
	return err
}

// --- shop ------------------------------------------------------------------

func (s *Store) GetShop(ctx context.Context, id int64) (*domain.Shop, error) {
	return getShop(ctx, s.db, id)
}

func getShop(ctx context.Context, q queryer, id int64) (*domain.Shop, error) {
	var sh domain.Shop
	err := q.QueryRowContext(ctx,
		`SELECT id, name, kind, opened_day, money, initial_money FROM shop WHERE id = ?`, id).
		Scan(&sh.ID, &sh.Name, &sh.Kind, &sh.OpenedDay, &sh.Money, &sh.InitialMoney)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &sh, nil
}

func (s *Store) ListShops(ctx context.Context) ([]domain.Shop, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, kind, opened_day, money, initial_money FROM shop ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Shop
	for rows.Next() {
		var sh domain.Shop
		if err := rows.Scan(&sh.ID, &sh.Name, &sh.Kind, &sh.OpenedDay, &sh.Money, &sh.InitialMoney); err != nil {
			return nil, err
		}
		out = append(out, sh)
	}
	return out, rows.Err()
}

func (s *Store) InsertShop(ctx context.Context, sh *domain.Shop) (int64, error) {
	return insertShop(ctx, s.db, sh)
}

func insertShop(ctx context.Context, q queryer, sh *domain.Shop) (int64, error) {
	if sh.InitialMoney == 0 {
		sh.InitialMoney = sh.Money
	}
	res, err := q.ExecContext(ctx,
		`INSERT INTO shop (name, kind, opened_day, money, initial_money) VALUES (?, ?, ?, ?, ?)`,
		sh.Name, sh.Kind, sh.OpenedDay, sh.Money, sh.InitialMoney)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err == nil {
		sh.ID = id
	}
	return id, err
}

func (s *Store) UpdateShop(ctx context.Context, sh *domain.Shop) error {
	return updateShop(ctx, s.db, *sh)
}

func updateShop(ctx context.Context, q queryer, sh domain.Shop) error {
	_, err := q.ExecContext(ctx,
		`UPDATE shop SET name = ?, kind = ?, opened_day = ?, money = ? WHERE id = ?`,
		sh.Name, sh.Kind, sh.OpenedDay, sh.Money, sh.ID)
	return err
}

// --- product ---------------------------------------------------------------

func (s *Store) GetProduct(ctx context.Context, id int64) (*domain.Product, error) {
	return getProduct(ctx, s.db, id)
}

func getProduct(ctx context.Context, q queryer, id int64) (*domain.Product, error) {
	var p domain.Product
	var stage string
	err := q.QueryRowContext(ctx,
		`SELECT id, name, unit, buy_price, sell_price, category, available_from_stage
		 FROM product WHERE id = ?`, id).
		Scan(&p.ID, &p.Name, &p.Unit, &p.BuyPrice, &p.SellPrice, &p.Category, &stage)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	p.AvailableFromStage = domain.Stage(stage)
	return &p, nil
}

func (s *Store) ListProducts(ctx context.Context) ([]domain.Product, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, unit, buy_price, sell_price, category, available_from_stage
		 FROM product ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Product
	for rows.Next() {
		var p domain.Product
		var stage string
		if err := rows.Scan(&p.ID, &p.Name, &p.Unit, &p.BuyPrice, &p.SellPrice, &p.Category, &stage); err != nil {
			return nil, err
		}
		p.AvailableFromStage = domain.Stage(stage)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) InsertProduct(ctx context.Context, p *domain.Product) (int64, error) {
	if err := p.Validate(); err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO product (name, unit, buy_price, sell_price, category, available_from_stage)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		p.Name, p.Unit, p.BuyPrice, p.SellPrice, p.Category, string(p.AvailableFromStage))
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err == nil {
		p.ID = id
	}
	return id, err
}

// --- inventory -------------------------------------------------------------

func (s *Store) GetInventory(ctx context.Context, shopID, productID int64) (*domain.Inventory, error) {
	return getInventory(ctx, s.db, shopID, productID)
}

func getInventory(ctx context.Context, q queryer, shopID, productID int64) (*domain.Inventory, error) {
	var inv domain.Inventory
	err := q.QueryRowContext(ctx,
		`SELECT shop_id, product_id, qty FROM inventory WHERE shop_id = ? AND product_id = ?`,
		shopID, productID).Scan(&inv.ShopID, &inv.ProductID, &inv.Qty)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &inv, nil
}

func (s *Store) ListInventory(ctx context.Context, shopID int64) ([]domain.Inventory, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT shop_id, product_id, qty FROM inventory WHERE shop_id = ? ORDER BY product_id`, shopID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Inventory
	for rows.Next() {
		var inv domain.Inventory
		if err := rows.Scan(&inv.ShopID, &inv.ProductID, &inv.Qty); err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

func (s *Store) UpsertInventory(ctx context.Context, inv *domain.Inventory) error {
	return upsertInventory(ctx, s.db, *inv)
}

func upsertInventory(ctx context.Context, q queryer, inv domain.Inventory) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO inventory (shop_id, product_id, qty) VALUES (?, ?, ?)
		 ON CONFLICT(shop_id, product_id) DO UPDATE SET qty = excluded.qty`,
		inv.ShopID, inv.ProductID, inv.Qty)
	return err
}

// --- operation -------------------------------------------------------------

// OperationFilter narrows the ledger query.
type OperationFilter struct {
	Type      domain.OperationType
	ProductID *int64
	Query     string
	FromDay   int
	ToDay     int
	Page      int
	Limit     int
}

const operationColumns = `id, shop_id, type, product_id, qty, unit_price, amount, counterparty, day, created_at, note`

func (s *Store) InsertOperation(ctx context.Context, o *domain.Operation) (int64, error) {
	return insertOperation(ctx, s.db, o)
}

func insertOperation(ctx context.Context, q queryer, o *domain.Operation) (int64, error) {
	res, err := q.ExecContext(ctx,
		`INSERT INTO operation (shop_id, type, product_id, qty, unit_price, amount, counterparty, day, note)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		o.ShopID, string(o.Type), o.ProductID, o.Qty, o.UnitPrice, o.Amount, o.Counterparty, o.Day, o.Note)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err == nil {
		o.ID = id
	}
	return id, err
}

// ListOperations returns a page of ledger entries (newest first) and the total count.
func (s *Store) ListOperations(ctx context.Context, shopID int64, f OperationFilter) ([]domain.Operation, int, error) {
	where := []string{"shop_id = ?"}
	args := []any{shopID}
	if f.Type != "" {
		where = append(where, "type = ?")
		args = append(args, string(f.Type))
	}
	if f.ProductID != nil {
		where = append(where, "product_id = ?")
		args = append(args, *f.ProductID)
	}
	if f.Query != "" {
		where = append(where, "(counterparty LIKE ? OR note LIKE ?)")
		like := "%" + f.Query + "%"
		args = append(args, like, like)
	}
	if f.FromDay > 0 {
		where = append(where, "day >= ?")
		args = append(args, f.FromDay)
	}
	if f.ToDay > 0 {
		where = append(where, "day <= ?")
		args = append(args, f.ToDay)
	}
	cond := strings.Join(where, " AND ")

	var total int
	if err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM operation WHERE "+cond, args...).Scan(&total); err != nil { //nolint:gosec // cond is built from fixed snippets and placeholders
		return nil, 0, err
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	page := f.Page
	if page <= 0 {
		page = 1
	}
	q := "SELECT " + operationColumns + " FROM operation WHERE " + cond + " ORDER BY id DESC LIMIT ? OFFSET ?" //nolint:gosec // cond is built from fixed snippets and placeholders
	qargs := append(append([]any{}, args...), limit, (page-1)*limit)
	rows, err := s.db.QueryContext(ctx, q, qargs...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	var out []domain.Operation
	for rows.Next() {
		o, err := scanOperation(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, o)
	}
	return out, total, rows.Err()
}

func scanOperation(sc scanner) (domain.Operation, error) {
	var o domain.Operation
	var typ string
	var pid sql.NullInt64
	var created sql.NullString
	if err := sc.Scan(&o.ID, &o.ShopID, &typ, &pid, &o.Qty, &o.UnitPrice,
		&o.Amount, &o.Counterparty, &o.Day, &created, &o.Note); err != nil {
		return o, err
	}
	o.Type = domain.OperationType(typ)
	if pid.Valid {
		v := pid.Int64
		o.ProductID = &v
	}
	o.CreatedAt = parseTime(created)
	return o, nil
}

// SumAmounts aggregates signed amounts per operation type for a shop and day range.
func (s *Store) SumAmounts(ctx context.Context, shopID int64, fromDay, toDay int) (map[domain.OperationType]int64, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT type, COALESCE(SUM(amount), 0) FROM operation
		 WHERE shop_id = ? AND day >= ? AND day <= ? GROUP BY type`,
		shopID, fromDay, toDay)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[domain.OperationType]int64{}
	for rows.Next() {
		var typ string
		var sum int64
		if err := rows.Scan(&typ, &sum); err != nil {
			return nil, err
		}
		out[domain.OperationType(typ)] = sum
	}
	return out, rows.Err()
}

// --- automation rule -------------------------------------------------------

const ruleColumns = `id, shop_id, product_id, min_stock, order_qty, enabled, last_triggered_day, last_triggered_at`

func scanRule(sc scanner) (domain.AutomationRule, error) {
	var r domain.AutomationRule
	var enabled int
	var lastDay sql.NullInt64
	var lastAt sql.NullString
	if err := sc.Scan(&r.ID, &r.ShopID, &r.ProductID, &r.MinStock, &r.OrderQty,
		&enabled, &lastDay, &lastAt); err != nil {
		return r, err
	}
	r.Enabled = enabled != 0
	if lastDay.Valid {
		v := int(lastDay.Int64)
		r.LastTriggeredDay = &v
	}
	if t := parseTime(lastAt); !t.IsZero() {
		r.LastTriggeredAt = &t
	}
	return r, nil
}

func (s *Store) ListRules(ctx context.Context, shopID int64) ([]domain.AutomationRule, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+ruleColumns+` FROM automation_rule WHERE shop_id = ? ORDER BY id`, shopID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.AutomationRule
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetRule(ctx context.Context, id int64) (*domain.AutomationRule, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+ruleColumns+` FROM automation_rule WHERE id = ?`, id)
	r, err := scanRule(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &r, nil
}

func (s *Store) InsertRule(ctx context.Context, r *domain.AutomationRule) (int64, error) {
	if err := r.Validate(); err != nil {
		return 0, err
	}
	return insertRule(ctx, s.db, r)
}

func insertRule(ctx context.Context, q queryer, r *domain.AutomationRule) (int64, error) {
	res, err := q.ExecContext(ctx,
		`INSERT INTO automation_rule (shop_id, product_id, min_stock, order_qty, enabled, last_triggered_day, last_triggered_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		r.ShopID, r.ProductID, r.MinStock, r.OrderQty, boolInt(r.Enabled),
		nullableInt(r.LastTriggeredDay), nullableTime(r.LastTriggeredAt))
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err == nil {
		r.ID = id
	}
	return id, err
}

func (s *Store) UpdateRule(ctx context.Context, r *domain.AutomationRule) error {
	if err := r.Validate(); err != nil {
		return err
	}
	return updateRule(ctx, s.db, *r)
}

func updateRule(ctx context.Context, q queryer, r domain.AutomationRule) error {
	_, err := q.ExecContext(ctx,
		`UPDATE automation_rule
		 SET shop_id = ?, product_id = ?, min_stock = ?, order_qty = ?, enabled = ?,
		     last_triggered_day = ?, last_triggered_at = ?
		 WHERE id = ?`,
		r.ShopID, r.ProductID, r.MinStock, r.OrderQty, boolInt(r.Enabled),
		nullableInt(r.LastTriggeredDay), nullableTime(r.LastTriggeredAt), r.ID)
	return err
}

func (s *Store) DeleteRule(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM automation_rule WHERE id = ?`, id)
	return err
}

// --- demand ----------------------------------------------------------------

func (s *Store) GetDemandModel(ctx context.Context, productID int64) (*domain.DemandModel, error) {
	var d domain.DemandModel
	err := s.db.QueryRowContext(ctx,
		`SELECT product_id, base_demand, weight, window, updated_day FROM demand_model WHERE product_id = ?`,
		productID).Scan(&d.ProductID, &d.BaseDemand, &d.Weight, &d.Window, &d.UpdatedDay)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &d, nil
}

func (s *Store) ListDemandModels(ctx context.Context) ([]domain.DemandModel, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT product_id, base_demand, weight, window, updated_day FROM demand_model ORDER BY product_id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.DemandModel
	for rows.Next() {
		var d domain.DemandModel
		if err := rows.Scan(&d.ProductID, &d.BaseDemand, &d.Weight, &d.Window, &d.UpdatedDay); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) UpsertDemandModel(ctx context.Context, d *domain.DemandModel) error {
	return upsertDemand(ctx, s.db, *d)
}

func upsertDemand(ctx context.Context, q queryer, d domain.DemandModel) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO demand_model (product_id, base_demand, weight, window, updated_day) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(product_id) DO UPDATE SET
		   base_demand = excluded.base_demand, weight = excluded.weight,
		   window = excluded.window, updated_day = excluded.updated_day`,
		d.ProductID, d.BaseDemand, d.Weight, d.Window, d.UpdatedDay)
	return err
}

func (s *Store) InsertDemandHistory(ctx context.Context, h *domain.DemandHistoryEntry) error {
	return insertDemandHistory(ctx, s.db, *h)
}

func insertDemandHistory(ctx context.Context, q queryer, h domain.DemandHistoryEntry) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO demand_history (product_id, day, sold_qty, weight_before, weight_after)
		 VALUES (?, ?, ?, ?, ?)`,
		h.ProductID, h.Day, h.SoldQty, h.WeightBefore, h.WeightAfter)
	return err
}

func (s *Store) ListDemandHistory(ctx context.Context, productID int64) ([]domain.DemandHistoryEntry, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, product_id, day, sold_qty, weight_before, weight_after
		 FROM demand_history WHERE product_id = ? ORDER BY day DESC, id DESC`, productID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.DemandHistoryEntry
	for rows.Next() {
		var h domain.DemandHistoryEntry
		if err := rows.Scan(&h.ID, &h.ProductID, &h.Day, &h.SoldQty, &h.WeightBefore, &h.WeightAfter); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// ResetDemand restores every product's demand weight to 1 and clears the history.
func (s *Store) ResetDemand(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE demand_model SET weight = 1.0, updated_day = 1`); err != nil {
		return fmt.Errorf("reset demand model: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM demand_history`); err != nil {
		return fmt.Errorf("reset demand history: %w", err)
	}
	return nil
}

// --- helpers ---------------------------------------------------------------

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullableInt(v *int) any {
	if v == nil {
		return nil
	}
	return *v
}

func nullableTime(v *time.Time) any {
	if v == nil {
		return nil
	}
	return v.UTC().Format("2006-01-02 15:04:05")
}
