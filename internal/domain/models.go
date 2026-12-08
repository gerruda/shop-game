// Package domain holds the pure data model of the shop game.
//
// It has no persistence or transport dependencies so it can be unit-tested
// in isolation and reused by the engine, store and API layers.
package domain

import (
	"errors"
	"time"
)

// Stage is the business level of the player's enterprise.
type Stage string

const (
	StageStall   Stage = "stall"
	StageStore   Stage = "store"
	StageNetwork Stage = "network"
)

// Valid reports whether s is a known stage.
func (s Stage) Valid() bool {
	switch s {
	case StageStall, StageStore, StageNetwork:
		return true
	default:
		return false
	}
}

// Next returns the next stage and whether a transition is possible.
func (s Stage) Next() (Stage, bool) {
	switch s {
	case StageStall:
		return StageStore, true
	case StageStore:
		return StageNetwork, true
	default:
		return s, false
	}
}

// Label returns a human-readable (Russian) stage name.
func (s Stage) Label() string {
	switch s {
	case StageStall:
		return "Ларёк"
	case StageStore:
		return "Магазин"
	case StageNetwork:
		return "Сеть"
	default:
		return string(s)
	}
}

// OperationType classifies a ledger entry.
type OperationType string

const (
	// OpSupply is a stock purchase paid from the shop's money.
	OpSupply OperationType = "supply"
	// OpSale is a customer purchase that credits the shop's money.
	OpSale OperationType = "sale"
	// OpExpense is a recurring cost (rent, salaries) paid by the shop.
	OpExpense OperationType = "expense"
	// OpWithdrawal moves shop money to the player's personal money.
	OpWithdrawal OperationType = "withdrawal"
	// OpAutoOrder is a supply created by an automation rule.
	OpAutoOrder OperationType = "auto_order"
	// OpTransfer moves money between two shops (used at the network stage).
	OpTransfer OperationType = "transfer"
)

// Valid reports whether t is a known operation type.
func (t OperationType) Valid() bool {
	switch t {
	case OpSupply, OpSale, OpExpense, OpWithdrawal, OpAutoOrder, OpTransfer:
		return true
	default:
		return false
	}
}

// IsCredit reports whether the operation increases the shop's money.
func (t OperationType) IsCredit() bool {
	return t == OpSale
}

// IsCountable reports whether the operation changes stock of a product.
func (t OperationType) IsCountable() bool {
	return t == OpSupply || t == OpSale || t == OpAutoOrder
}

// Shop kind mirrors the stage at which a shop was opened.
const (
	KindStall = "stall"
	KindStore = "store"
)

// Upgrade thresholds, kept here so engine, store and UI share one source.
const (
	StoreUpgradeMoney   int64 = 10_000
	NetworkUpgradeMoney int64 = 50_000
	NetworkMinDay             = 30
	DefaultDemandAlpha        = 0.3
)

// UpgradeRequirement returns the money and minimum day required to reach target.
func UpgradeRequirement(target Stage) (money int64, minDay int, ok bool) {
	switch target {
	case StageStore:
		return StoreUpgradeMoney, 1, true
	case StageNetwork:
		return NetworkUpgradeMoney, NetworkMinDay, true
	default:
		return 0, 0, false
	}
}

// Game is the single persisted save.
type Game struct {
	ID          int64     `json:"id"`
	Stage       Stage     `json:"stage"`
	Day         int       `json:"day"`
	PlayerMoney int64     `json:"player_money"`
	CreatedAt   time.Time `json:"created_at"`
}

// Shop is one point of sale owned by the player.
type Shop struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	OpenedDay    int    `json:"opened_day"`
	Money        int64  `json:"money"`
	InitialMoney int64  `json:"initial_money"`
}

// Product is an item in the catalog.
type Product struct {
	ID                 int64  `json:"id"`
	Name               string `json:"name"`
	Unit               string `json:"unit"`
	BuyPrice           int64  `json:"buy_price"`
	SellPrice          int64  `json:"sell_price"`
	Category           string `json:"category"`
	AvailableFromStage Stage  `json:"available_from_stage"`
}

// Inventory is the current stock of one product in one shop.
type Inventory struct {
	ShopID    int64 `json:"shop_id"`
	ProductID int64 `json:"product_id"`
	Qty       int   `json:"qty"`
}

// Operation is an immutable ledger entry. Amount is signed:
// sale is positive; supply/expense/withdrawal/auto_order are negative.
type Operation struct {
	ID           int64         `json:"id"`
	ShopID       int64         `json:"shop_id"`
	Type         OperationType `json:"type"`
	ProductID    *int64        `json:"product_id,omitempty"`
	Qty          int           `json:"qty"`
	UnitPrice    int64         `json:"unit_price"`
	Amount       int64         `json:"amount"`
	Counterparty string        `json:"counterparty"`
	Day          int           `json:"day"`
	CreatedAt    time.Time     `json:"created_at"`
	Note         string        `json:"note"`
}

// AutomationRule reorders a product when its stock drops below MinStock.
type AutomationRule struct {
	ID               int64      `json:"id"`
	ShopID           int64      `json:"shop_id"`
	ProductID        int64      `json:"product_id"`
	MinStock         int        `json:"min_stock"`
	OrderQty         int        `json:"order_qty"`
	Enabled          bool       `json:"enabled"`
	LastTriggeredDay *int       `json:"last_triggered_day,omitempty"`
	LastTriggeredAt  *time.Time `json:"last_triggered_at,omitempty"`
}

// DemandModel holds the adaptive demand parameters of a product.
type DemandModel struct {
	ProductID  int64   `json:"product_id"`
	BaseDemand float64 `json:"base_demand"`
	Weight     float64 `json:"weight"`
	Window     int     `json:"window"`
	UpdatedDay int     `json:"updated_day"`
}

// DemandHistoryEntry records how a day's sales changed the demand weight.
type DemandHistoryEntry struct {
	ID           int64   `json:"id"`
	ProductID    int64   `json:"product_id"`
	Day          int     `json:"day"`
	SoldQty      int     `json:"sold_qty"`
	WeightBefore float64 `json:"weight_before"`
	WeightAfter  float64 `json:"weight_after"`
}

// ValidationError describes a single invalid field.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Field + ": " + e.Message
}

// isFieldError helps tests assert a specific field failed validation.
func isFieldError(err error, field string) bool {
	var ve *ValidationError
	return errors.As(err, &ve) && ve.Field == field
}

// Validate checks invariants of a product.
func (p Product) Validate() error {
	if p.Name == "" {
		return &ValidationError{Field: "name", Message: "product name is required"}
	}
	if p.Unit == "" {
		return &ValidationError{Field: "unit", Message: "unit is required"}
	}
	if p.BuyPrice < 0 {
		return &ValidationError{Field: "buy_price", Message: "buy price must be non-negative"}
	}
	if p.SellPrice <= 0 {
		return &ValidationError{Field: "sell_price", Message: "sell price must be positive"}
	}
	if !p.AvailableFromStage.Valid() {
		return &ValidationError{Field: "available_from_stage", Message: "unknown stage"}
	}
	return nil
}

// Validate checks invariants of a shop.
func (s Shop) Validate() error {
	if s.Name == "" {
		return &ValidationError{Field: "name", Message: "shop name is required"}
	}
	if s.Kind != KindStall && s.Kind != KindStore {
		return &ValidationError{Field: "kind", Message: "kind must be stall or store"}
	}
	if s.Money < 0 {
		return &ValidationError{Field: "money", Message: "money must be non-negative"}
	}
	return nil
}

// Validate checks invariants of an automation rule.
func (r AutomationRule) Validate() error {
	if r.ShopID <= 0 {
		return &ValidationError{Field: "shop_id", Message: "shop_id is required"}
	}
	if r.ProductID <= 0 {
		return &ValidationError{Field: "product_id", Message: "product_id is required"}
	}
	if r.MinStock < 0 {
		return &ValidationError{Field: "min_stock", Message: "min_stock must be non-negative"}
	}
	if r.OrderQty <= 0 {
		return &ValidationError{Field: "order_qty", Message: "order_qty must be positive"}
	}
	return nil
}

// Validate checks invariants of a ledger entry.
func (o Operation) Validate() error {
	if !o.Type.Valid() {
		return &ValidationError{Field: "type", Message: "unknown operation type"}
	}
	if o.Qty < 0 {
		return &ValidationError{Field: "qty", Message: "quantity must be non-negative"}
	}
	if o.Type.IsCountable() && o.ProductID == nil {
		return &ValidationError{Field: "product_id", Message: "product is required for stock operations"}
	}
	if o.Type == OpSale && o.Amount < 0 {
		return &ValidationError{Field: "amount", Message: "sale amount must be positive"}
	}
	if (o.Type == OpSupply || o.Type == OpExpense || o.Type == OpWithdrawal || o.Type == OpAutoOrder) && o.Amount > 0 {
		return &ValidationError{Field: "amount", Message: "amount must be non-positive"}
	}
	return nil
}
