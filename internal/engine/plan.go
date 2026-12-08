package engine

import (
	"math"

	"shopgame/internal/domain"
)

// MaxQuantity bounds a single stock operation so money math stays within int64.
const MaxQuantity = 1_000_000

// Mutation is one computed change to the game world. Engine returns the new
// values as copies; the store persists them atomically.
type Mutation struct {
	Operation domain.Operation
	Shop      *domain.Shop
	Inventory *domain.Inventory
	Game      *domain.Game
	Rule      *domain.AutomationRule
}

func pidPtr(id int64) *int64 { return &id }

// PlanSupply buys qty units at the product's buy price.
func PlanSupply(shop domain.Shop, inv domain.Inventory, p domain.Product, qty, day int) (Mutation, error) {
	if qty <= 0 {
		return Mutation{}, newErr(CodeInvalidQuantity, "количество должно быть положительным, получено %d", qty)
	}
	if qty > MaxQuantity {
		return Mutation{}, newErr(CodeInvalidQuantity, "количество слишком велико: %d (максимум %d)", qty, MaxQuantity)
	}
	if p.BuyPrice > 0 && int64(qty) > math.MaxInt64/p.BuyPrice {
		return Mutation{}, newErr(CodeInvalidQuantity, "стоимость поставки переполняет счётчик")
	}
	cost := int64(qty) * p.BuyPrice
	if shop.Money < cost {
		return Mutation{}, withDetails(
			newErr(CodeInsufficientFunds, "недостаточно денег: нужно %d, есть %d", cost, shop.Money),
			map[string]any{"need": cost, "have": shop.Money},
		)
	}
	newShop := shop
	newShop.Money -= cost
	newInv := inv
	newInv.ShopID = shop.ID
	newInv.ProductID = p.ID
	newInv.Qty += qty
	op := domain.Operation{
		ShopID: shop.ID, Type: domain.OpSupply, ProductID: pidPtr(p.ID),
		Qty: qty, UnitPrice: p.BuyPrice, Amount: -cost, Day: day, Note: "поставка",
	}
	return Mutation{Operation: op, Shop: &newShop, Inventory: &newInv}, nil
}

// PlanAutoOrder is a supply created by an automation rule.
func PlanAutoOrder(shop domain.Shop, inv domain.Inventory, p domain.Product, qty, day int) (Mutation, error) {
	m, err := PlanSupply(shop, inv, p, qty, day)
	if err != nil {
		return Mutation{}, err
	}
	m.Operation.Type = domain.OpAutoOrder
	m.Operation.Note = "автозаказ"
	return m, nil
}

// PlanSale sells qty units at the product's sell price.
func PlanSale(shop domain.Shop, inv domain.Inventory, p domain.Product, qty, day int, counterparty string) (Mutation, error) {
	if qty <= 0 {
		return Mutation{}, newErr(CodeInvalidQuantity, "количество должно быть положительным, получено %d", qty)
	}
	if qty > MaxQuantity {
		return Mutation{}, newErr(CodeInvalidQuantity, "количество слишком велико: %d (максимум %d)", qty, MaxQuantity)
	}
	if inv.Qty < qty {
		return Mutation{}, withDetails(
			newErr(CodeInsufficientStock, "недостаточно товара «%s»: есть %d, нужно %d", p.Name, inv.Qty, qty),
			map[string]any{"have": inv.Qty, "want": qty},
		)
	}
	revenue := int64(qty) * p.SellPrice
	newShop := shop
	newShop.Money += revenue
	newInv := inv
	newInv.ShopID = shop.ID
	newInv.ProductID = p.ID
	newInv.Qty -= qty
	op := domain.Operation{
		ShopID: shop.ID, Type: domain.OpSale, ProductID: pidPtr(p.ID),
		Qty: qty, UnitPrice: p.SellPrice, Amount: revenue,
		Counterparty: counterparty, Day: day, Note: "продажа",
	}
	return Mutation{Operation: op, Shop: &newShop, Inventory: &newInv}, nil
}

// PlanWithdrawal moves money from the shop to the player's personal wallet.
func PlanWithdrawal(shop domain.Shop, game domain.Game, amount int64, day int) (Mutation, error) {
	if amount <= 0 {
		return Mutation{}, newErr(CodeInvalidAmount, "сумма должна быть положительной, получено %d", amount)
	}
	if shop.Money < amount {
		return Mutation{}, withDetails(
			newErr(CodeInsufficientFunds, "недостаточно денег в магазине: нужно %d, есть %d", amount, shop.Money),
			map[string]any{"need": amount, "have": shop.Money},
		)
	}
	newShop := shop
	newShop.Money -= amount
	newGame := game
	newGame.PlayerMoney += amount
	op := domain.Operation{
		ShopID: shop.ID, Type: domain.OpWithdrawal,
		Amount: -amount, Day: day, Note: "забрано себе",
	}
	return Mutation{Operation: op, Shop: &newShop, Game: &newGame}, nil
}

// PlanExpense records a recurring cost paid by the shop.
func PlanExpense(shop domain.Shop, amount int64, day int, note string) (Mutation, error) {
	if amount <= 0 {
		return Mutation{}, newErr(CodeInvalidAmount, "сумма должна быть положительной, получено %d", amount)
	}
	if shop.Money < amount {
		return Mutation{}, withDetails(
			newErr(CodeInsufficientFunds, "недостаточно денег для расхода: нужно %d, есть %d", amount, shop.Money),
			map[string]any{"need": amount, "have": shop.Money},
		)
	}
	newShop := shop
	newShop.Money -= amount
	op := domain.Operation{
		ShopID: shop.ID, Type: domain.OpExpense, Amount: -amount, Day: day, Note: note,
	}
	return Mutation{Operation: op, Shop: &newShop}, nil
}
