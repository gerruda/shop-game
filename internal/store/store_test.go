package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"shopgame/internal/domain"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestSeedCreatesInitialWorld(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	game, err := s.GetGame(ctx)
	if err != nil {
		t.Fatalf("get game: %v", err)
	}
	if game.Stage != domain.StageStall || game.Day != 1 || game.PlayerMoney != 0 {
		t.Errorf("unexpected game: %+v", game)
	}

	shops, err := s.ListShops(ctx)
	if err != nil {
		t.Fatalf("list shops: %v", err)
	}
	if len(shops) != 1 || shops[0].Money != 5000 || shops[0].Kind != domain.KindStall {
		t.Errorf("unexpected shops: %+v", shops)
	}

	products, err := s.ListProducts(ctx)
	if err != nil {
		t.Fatalf("list products: %v", err)
	}
	if len(products) != 6 {
		t.Errorf("want 6 products, got %d", len(products))
	}

	inv, err := s.ListInventory(ctx, shops[0].ID)
	if err != nil {
		t.Fatalf("list inventory: %v", err)
	}
	if len(inv) != 6 {
		t.Errorf("want 6 inventory rows, got %d", len(inv))
	}

	demand, err := s.ListDemandModels(ctx)
	if err != nil {
		t.Fatalf("list demand: %v", err)
	}
	if len(demand) != 6 {
		t.Errorf("want 6 demand models, got %d", len(demand))
	}
	for _, d := range demand {
		if d.Weight != 1.0 {
			t.Errorf("product %d: initial weight = %v, want 1", d.ProductID, d.Weight)
		}
	}
}

func TestSeedIsIdempotent(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")

	s1, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	_ = s1.Close()

	s2, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("second open: %v", err)
	}
	defer func() { _ = s2.Close() }()

	products, err := s2.ListProducts(ctx)
	if err != nil {
		t.Fatalf("list products: %v", err)
	}
	if len(products) != 6 {
		t.Errorf("seed duplicated: got %d products", len(products))
	}
}

func TestGameUpdate(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	g, err := s.GetGame(ctx)
	if err != nil {
		t.Fatal(err)
	}
	g.Stage = domain.StageStore
	g.Day = 12
	g.PlayerMoney = 777
	if err := s.UpdateGame(ctx, g); err != nil {
		t.Fatalf("update game: %v", err)
	}
	got, err := s.GetGame(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Stage != domain.StageStore || got.Day != 12 || got.PlayerMoney != 777 {
		t.Errorf("game not updated: %+v", got)
	}
}

func TestShopCRUD(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	sh := domain.Shop{Name: "Второй ларёк", Kind: domain.KindStall, OpenedDay: 3, Money: 1000}
	id, err := s.InsertShop(ctx, &sh)
	if err != nil {
		t.Fatalf("insert shop: %v", err)
	}
	if id == 0 || sh.ID != id {
		t.Fatalf("bad id: %d %d", id, sh.ID)
	}

	got, err := s.GetShop(ctx, id)
	if err != nil {
		t.Fatalf("get shop: %v", err)
	}
	if got.Name != "Второй ларёк" || got.Money != 1000 {
		t.Errorf("unexpected shop: %+v", got)
	}

	got.Money = 2500
	if err := s.UpdateShop(ctx, got); err != nil {
		t.Fatalf("update shop: %v", err)
	}
	got2, _ := s.GetShop(ctx, id)
	if got2.Money != 2500 {
		t.Errorf("money not updated: %d", got2.Money)
	}

	if _, err := s.GetShop(ctx, 9999); err != ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestProductInsertAndValidation(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	p := domain.Product{Name: "Пирожок", Unit: "шт", BuyPrice: 20, SellPrice: 45, Category: "Выпечка", AvailableFromStage: domain.StageStall}
	id, err := s.InsertProduct(ctx, &p)
	if err != nil {
		t.Fatalf("insert product: %v", err)
	}
	if id == 0 {
		t.Fatal("zero id")
	}
	got, err := s.GetProduct(ctx, id)
	if err != nil {
		t.Fatalf("get product: %v", err)
	}
	if got.Name != "Пирожок" || got.SellPrice != 45 {
		t.Errorf("unexpected product: %+v", got)
	}

	if _, err := s.InsertProduct(ctx, &domain.Product{Name: "Bad", Unit: "шт", BuyPrice: 1}); err == nil {
		t.Error("expected validation error for zero sell price")
	}
	if _, err := s.GetProduct(ctx, 9999); err != ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestInventoryUpsert(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	shops, _ := s.ListShops(ctx)
	shopID := shops[0].ID

	inv := domain.Inventory{ShopID: shopID, ProductID: 1, Qty: 42}
	if err := s.UpsertInventory(ctx, &inv); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	got, err := s.GetInventory(ctx, shopID, 1)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Qty != 42 {
		t.Errorf("qty = %d, want 42", got.Qty)
	}

	inv.Qty = 7
	if err := s.UpsertInventory(ctx, &inv); err != nil {
		t.Fatalf("upsert 2: %v", err)
	}
	got, _ = s.GetInventory(ctx, shopID, 1)
	if got.Qty != 7 {
		t.Errorf("qty = %d, want 7", got.Qty)
	}

	if _, err := s.GetInventory(ctx, shopID, 9999); err != ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestOperationsListFilterAndPaging(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	shops, _ := s.ListShops(ctx)
	shopID := shops[0].ID
	pid := int64(1)

	seed := []domain.Operation{
		{ShopID: shopID, Type: domain.OpSupply, ProductID: &pid, Qty: 5, UnitPrice: 30, Amount: -150, Counterparty: `ООО "КофеОпт"`, Day: 1},
		{ShopID: shopID, Type: domain.OpSale, ProductID: &pid, Qty: 2, UnitPrice: 60, Amount: 120, Counterparty: "Ольга", Day: 1},
		{ShopID: shopID, Type: domain.OpSale, ProductID: &pid, Qty: 1, UnitPrice: 60, Amount: 60, Counterparty: "Дмитрий", Day: 2},
		{ShopID: shopID, Type: domain.OpExpense, Amount: -100, Counterparty: "Аренда", Day: 2},
	}
	for i := range seed {
		if _, err := s.InsertOperation(ctx, &seed[i]); err != nil {
			t.Fatalf("insert op: %v", err)
		}
	}

	all, total, err := s.ListOperations(ctx, shopID, OperationFilter{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 4 || len(all) != 4 {
		t.Fatalf("total=%d len=%d, want 4", total, len(all))
	}

	sales, total, err := s.ListOperations(ctx, shopID, OperationFilter{Type: domain.OpSale})
	if err != nil {
		t.Fatalf("filter type: %v", err)
	}
	if total != 2 || len(sales) != 2 {
		t.Errorf("sales total=%d len=%d, want 2", total, len(sales))
	}

	byQuery, total, err := s.ListOperations(ctx, shopID, OperationFilter{Query: "Ольга"})
	if err != nil {
		t.Fatalf("filter query: %v", err)
	}
	if total != 1 || len(byQuery) != 1 || byQuery[0].Counterparty != "Ольга" {
		t.Errorf("query filter wrong: total=%d %+v", total, byQuery)
	}

	byProduct, total, err := s.ListOperations(ctx, shopID, OperationFilter{ProductID: &pid})
	if err != nil {
		t.Fatalf("filter product: %v", err)
	}
	if total != 3 || len(byProduct) != 3 {
		t.Errorf("product filter total=%d len=%d, want 3", total, len(byProduct))
	}

	page1, total, err := s.ListOperations(ctx, shopID, OperationFilter{Page: 1, Limit: 2})
	if err != nil {
		t.Fatalf("page: %v", err)
	}
	if total != 4 || len(page1) != 2 {
		t.Errorf("paging total=%d len=%d", total, len(page1))
	}
	page2, _, err := s.ListOperations(ctx, shopID, OperationFilter{Page: 2, Limit: 2})
	if err != nil {
		t.Fatalf("page 2: %v", err)
	}
	if len(page2) != 2 {
		t.Errorf("page2 len=%d", len(page2))
	}
	if page1[0].ID == page2[0].ID {
		t.Error("pages overlap")
	}
}

func TestSumAmounts(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	shops, _ := s.ListShops(ctx)
	shopID := shops[0].ID
	pid := int64(1)
	for _, op := range []domain.Operation{
		{ShopID: shopID, Type: domain.OpSupply, ProductID: &pid, Qty: 5, Amount: -150, Day: 1},
		{ShopID: shopID, Type: domain.OpSale, ProductID: &pid, Qty: 2, Amount: 120, Day: 1},
		{ShopID: shopID, Type: domain.OpSale, ProductID: &pid, Qty: 1, Amount: 60, Day: 3},
	} {
		o := op
		if _, err := s.InsertOperation(ctx, &o); err != nil {
			t.Fatal(err)
		}
	}
	sums, err := s.SumAmounts(ctx, shopID, 1, 2)
	if err != nil {
		t.Fatalf("sum: %v", err)
	}
	if sums[domain.OpSale] != 120 {
		t.Errorf("sales sum = %d, want 120", sums[domain.OpSale])
	}
	if sums[domain.OpSupply] != -150 {
		t.Errorf("supply sum = %d, want -150", sums[domain.OpSupply])
	}
}

func TestRuleCRUD(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	shops, _ := s.ListShops(ctx)

	r := domain.AutomationRule{ShopID: shops[0].ID, ProductID: 1, MinStock: 5, OrderQty: 20, Enabled: true}
	id, err := s.InsertRule(ctx, &r)
	if err != nil {
		t.Fatalf("insert rule: %v", err)
	}
	if id == 0 {
		t.Fatal("zero id")
	}

	got, err := s.GetRule(ctx, id)
	if err != nil {
		t.Fatalf("get rule: %v", err)
	}
	if !got.Enabled || got.OrderQty != 20 {
		t.Errorf("unexpected rule: %+v", got)
	}

	day := 5
	now := time.Now()
	got.Enabled = false
	got.LastTriggeredDay = &day
	got.LastTriggeredAt = &now
	if err := s.UpdateRule(ctx, got); err != nil {
		t.Fatalf("update rule: %v", err)
	}
	got2, _ := s.GetRule(ctx, id)
	if got2.Enabled || got2.LastTriggeredDay == nil || *got2.LastTriggeredDay != 5 {
		t.Errorf("rule not updated: %+v", got2)
	}

	list, err := s.ListRules(ctx, shops[0].ID)
	if err != nil || len(list) != 1 {
		t.Errorf("list rules: len=%d err=%v", len(list), err)
	}

	if err := s.DeleteRule(ctx, id); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := s.GetRule(ctx, id); err != ErrNotFound {
		t.Errorf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestRuleValidation(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	shops, _ := s.ListShops(ctx)
	if _, err := s.InsertRule(ctx, &domain.AutomationRule{ShopID: shops[0].ID, ProductID: 1, MinStock: 0, OrderQty: 0}); err == nil {
		t.Error("expected validation error for zero order qty")
	}
}

func TestDemandModelAndReset(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	d, err := s.GetDemandModel(ctx, 1)
	if err != nil {
		t.Fatalf("get demand: %v", err)
	}
	d.Weight = 1.8
	d.UpdatedDay = 4
	if err := s.UpsertDemandModel(ctx, d); err != nil {
		t.Fatalf("upsert demand: %v", err)
	}
	if err := s.InsertDemandHistory(ctx, &domain.DemandHistoryEntry{
		ProductID: 1, Day: 3, SoldQty: 7, WeightBefore: 1.0, WeightAfter: 1.4,
	}); err != nil {
		t.Fatalf("insert history: %v", err)
	}
	hist, err := s.ListDemandHistory(ctx, 1)
	if err != nil || len(hist) != 1 {
		t.Fatalf("history len=%d err=%v", len(hist), err)
	}

	if err := s.ResetDemand(ctx); err != nil {
		t.Fatalf("reset: %v", err)
	}
	d2, _ := s.GetDemandModel(ctx, 1)
	if d2.Weight != 1.0 {
		t.Errorf("weight after reset = %v, want 1", d2.Weight)
	}
	hist2, _ := s.ListDemandHistory(ctx, 1)
	if len(hist2) != 0 {
		t.Errorf("history after reset len=%d, want 0", len(hist2))
	}
}

func TestApplyAtomic(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	shops, _ := s.ListShops(ctx)
	shopID := shops[0].ID
	shop, _ := s.GetShop(ctx, shopID)
	inv, _ := s.GetInventory(ctx, shopID, 1)
	pid := int64(1)

	newShop := *shop
	newShop.Money -= 150
	newInv := *inv
	newInv.Qty += 5
	op := domain.Operation{
		ShopID: shopID, Type: domain.OpSupply, ProductID: &pid,
		Qty: 5, UnitPrice: 30, Amount: -150, Day: 1,
	}
	opID, err := s.Apply(ctx, Plan{Operation: op, Shop: &newShop, Inventory: &newInv})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if opID == 0 {
		t.Fatal("zero operation id")
	}

	gotShop, _ := s.GetShop(ctx, shopID)
	if gotShop.Money != shop.Money-150 {
		t.Errorf("shop money = %d, want %d", gotShop.Money, shop.Money-150)
	}
	gotInv, _ := s.GetInventory(ctx, shopID, 1)
	if gotInv.Qty != inv.Qty+5 {
		t.Errorf("inventory = %d, want %d", gotInv.Qty, inv.Qty+5)
	}
	ops, total, _ := s.ListOperations(ctx, shopID, OperationFilter{})
	if total != 1 || len(ops) != 1 || ops[0].ID != opID {
		t.Errorf("operation not persisted: total=%d %+v", total, ops)
	}
}

func TestResetGame(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	pid := int64(1)
	shops, _ := s.ListShops(ctx)
	if _, err := s.InsertOperation(ctx, &domain.Operation{
		ShopID: shops[0].ID, Type: domain.OpSale, ProductID: &pid, Qty: 1, Amount: 60, Day: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.ResetGame(ctx); err != nil {
		t.Fatalf("reset game: %v", err)
	}
	ops, total, _ := s.ListOperations(ctx, shops[0].ID, OperationFilter{})
	if total != 0 || len(ops) != 0 {
		t.Errorf("operations survived reset: total=%d", total)
	}
	products, _ := s.ListProducts(ctx)
	if len(products) != 6 {
		t.Errorf("products after reset = %d, want 6", len(products))
	}
}

func TestParseTime(t *testing.T) {
	cases := []struct {
		in   sql.NullString
		want bool // zero or not
	}{
		{sql.NullString{}, true},
		{sql.NullString{String: "", Valid: true}, true},
		{sql.NullString{String: "2024-01-02 15:04:05", Valid: true}, false},
		{sql.NullString{String: "2024-01-02T15:04:05Z", Valid: true}, false},
		{sql.NullString{String: "garbage", Valid: true}, true},
	}
	for i, c := range cases {
		got := parseTime(c.in)
		if got.IsZero() != c.want {
			t.Errorf("case %d: zero=%v want %v", i, got.IsZero(), c.want)
		}
	}
}
