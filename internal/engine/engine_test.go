package engine

import (
	"errors"
	"math/rand"
	"testing"

	"shopgame/internal/domain"
)

func mkProduct(id int64, name string, buy, sell int64) domain.Product {
	return domain.Product{
		ID: id, Name: name, Unit: "шт", BuyPrice: buy, SellPrice: sell,
		AvailableFromStage: domain.StageStall,
	}
}

func mkShop(money int64) domain.Shop {
	return domain.Shop{ID: 1, Name: "Ларёк", Kind: domain.KindStall, OpenedDay: 1, Money: money}
}

func mkGame(playerMoney int64) domain.Game {
	return domain.Game{ID: 1, Stage: domain.StageStall, Day: 1, PlayerMoney: playerMoney}
}

func assertCode(t *testing.T, err error, code string) {
	t.Helper()
	var oe *OpError
	if !errors.As(err, &oe) {
		t.Fatalf("expected *OpError, got %T: %v", err, err)
	}
	if oe.Code != code {
		t.Errorf("error code = %q, want %q", oe.Code, code)
	}
}

func TestPlanSupply(t *testing.T) {
	p := mkProduct(3, "Кофе", 30, 60)
	shop := mkShop(1000)
	inv := domain.Inventory{ShopID: 1, ProductID: 3, Qty: 5}

	m, err := PlanSupply(shop, inv, p, 10, 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.Shop.Money != 700 {
		t.Errorf("shop money = %d, want 700", m.Shop.Money)
	}
	if m.Inventory.Qty != 15 {
		t.Errorf("inventory = %d, want 15", m.Inventory.Qty)
	}
	if m.Operation.Type != domain.OpSupply || m.Operation.Amount != -300 {
		t.Errorf("unexpected operation: %+v", m.Operation)
	}
	if m.Operation.ProductID == nil || *m.Operation.ProductID != 3 {
		t.Errorf("product id not set: %+v", m.Operation.ProductID)
	}
	if m.Operation.Qty != 10 || m.Operation.UnitPrice != 30 {
		t.Errorf("unexpected op qty/price: %+v", m.Operation)
	}
}

func TestPlanSupplyInsufficientFunds(t *testing.T) {
	p := mkProduct(1, "Кофе", 30, 60)
	_, err := PlanSupply(mkShop(100), domain.Inventory{}, p, 10, 1)
	if err == nil {
		t.Fatal("expected error")
	}
	assertCode(t, err, CodeInsufficientFunds)
	var oe *OpError
	_ = errors.As(err, &oe)
	if oe.Details["need"] != int64(300) || oe.Details["have"] != int64(100) {
		t.Errorf("unexpected details: %+v", oe.Details)
	}
}

func TestPlanSupplyInvalidQuantity(t *testing.T) {
	p := mkProduct(1, "Кофе", 30, 60)
	for _, qty := range []int{0, -1} {
		if _, err := PlanSupply(mkShop(1000), domain.Inventory{}, p, qty, 1); err == nil {
			t.Errorf("qty=%d: expected error", qty)
		} else {
			assertCode(t, err, CodeInvalidQuantity)
		}
	}
}

func TestPlanAutoOrder(t *testing.T) {
	p := mkProduct(1, "Кофе", 30, 60)
	m, err := PlanAutoOrder(mkShop(1000), domain.Inventory{}, p, 5, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.Operation.Type != domain.OpAutoOrder {
		t.Errorf("type = %q, want auto_order", m.Operation.Type)
	}
	if m.Operation.Note != "автозаказ" {
		t.Errorf("note = %q", m.Operation.Note)
	}
}

func TestPlanSale(t *testing.T) {
	p := mkProduct(2, "Булочка", 25, 55)
	shop := mkShop(1000)
	inv := domain.Inventory{ShopID: 1, ProductID: 2, Qty: 10}

	m, err := PlanSale(shop, inv, p, 3, 1, "Ольга")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.Shop.Money != 1165 {
		t.Errorf("shop money = %d, want 1165", m.Shop.Money)
	}
	if m.Inventory.Qty != 7 {
		t.Errorf("inventory = %d, want 7", m.Inventory.Qty)
	}
	if m.Operation.Type != domain.OpSale || m.Operation.Amount != 165 {
		t.Errorf("unexpected operation: %+v", m.Operation)
	}
	if m.Operation.Counterparty != "Ольга" {
		t.Errorf("counterparty = %q", m.Operation.Counterparty)
	}
}

func TestPlanSaleInsufficientStock(t *testing.T) {
	p := mkProduct(1, "Кофе", 30, 60)
	_, err := PlanSale(mkShop(0), domain.Inventory{ShopID: 1, ProductID: 1, Qty: 2}, p, 5, 1, "")
	if err == nil {
		t.Fatal("expected error")
	}
	assertCode(t, err, CodeInsufficientStock)
}

func TestPlanSaleInvalidQuantity(t *testing.T) {
	p := mkProduct(1, "Кофе", 30, 60)
	if _, err := PlanSale(mkShop(0), domain.Inventory{Qty: 5}, p, 0, 1, ""); err == nil {
		t.Error("expected error")
	}
}

func TestPlanWithdrawal(t *testing.T) {
	m, err := PlanWithdrawal(mkShop(1000), mkGame(50), 200, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.Shop.Money != 800 {
		t.Errorf("shop money = %d, want 800", m.Shop.Money)
	}
	if m.Game.PlayerMoney != 250 {
		t.Errorf("player money = %d, want 250", m.Game.PlayerMoney)
	}
	if m.Operation.Type != domain.OpWithdrawal || m.Operation.Amount != -200 {
		t.Errorf("unexpected operation: %+v", m.Operation)
	}
}

func TestPlanWithdrawalInsufficient(t *testing.T) {
	_, err := PlanWithdrawal(mkShop(100), mkGame(0), 200, 1)
	assertCode(t, err, CodeInsufficientFunds)
	_, err = PlanWithdrawal(mkShop(500), mkGame(0), 0, 1)
	assertCode(t, err, CodeInvalidAmount)
}

func TestPlanExpense(t *testing.T) {
	m, err := PlanExpense(mkShop(500), 100, 2, "аренда")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.Shop.Money != 400 || m.Operation.Type != domain.OpExpense || m.Operation.Amount != -100 {
		t.Errorf("unexpected mutation: %+v", m)
	}
	if m.Operation.Note != "аренда" {
		t.Errorf("note = %q", m.Operation.Note)
	}
}

func TestPlanExpenseInsufficient(t *testing.T) {
	_, err := PlanExpense(mkShop(50), 100, 1, "аренда")
	assertCode(t, err, CodeInsufficientFunds)
	_, err = PlanExpense(mkShop(500), -1, 1, "аренда")
	assertCode(t, err, CodeInvalidAmount)
}

func TestReconcile(t *testing.T) {
	ops := []domain.Operation{
		{Type: domain.OpSale, Amount: 60},
		{Type: domain.OpSupply, Amount: -30},
		{Type: domain.OpExpense, Amount: -10},
		{Type: domain.OpWithdrawal, Amount: -20},
	}
	if got := Reconcile(100, ops); got != 100 {
		t.Errorf("Reconcile = %d, want 100", got)
	}
	if got := Reconcile(100, nil); got != 100 {
		t.Errorf("Reconcile empty = %d, want 100", got)
	}

	ok, computed := ReconcileOK(100, 100, ops)
	if !ok || computed != 100 {
		t.Errorf("ReconcileOK = %v,%d", ok, computed)
	}
	ok, computed = ReconcileOK(100, 999, ops)
	if ok || computed != 100 {
		t.Errorf("ReconcileOK mismatch = %v,%d", ok, computed)
	}

	sums := SumByType(ops)
	if sums[domain.OpSale] != 60 || sums[domain.OpSupply] != -30 {
		t.Errorf("unexpected sums: %+v", sums)
	}
}

func TestEvaluateStage(t *testing.T) {
	cases := []struct {
		name  string
		stage domain.Stage
		money int64
		day   int
		want  domain.Stage
		ok    bool
	}{
		{"stall to store at threshold", domain.StageStall, domain.StoreUpgradeMoney, 1, domain.StageStore, true},
		{"stall below threshold", domain.StageStall, domain.StoreUpgradeMoney - 1, 1, domain.StageStall, false},
		{"store to network at threshold", domain.StageStore, domain.NetworkUpgradeMoney, domain.NetworkMinDay, domain.StageNetwork, true},
		{"store too few days", domain.StageStore, domain.NetworkUpgradeMoney, domain.NetworkMinDay - 1, domain.StageStore, false},
		{"store too little money", domain.StageStore, domain.NetworkUpgradeMoney - 1, domain.NetworkMinDay, domain.StageStore, false},
		{"network is final", domain.StageNetwork, 1_000_000, 365, domain.StageNetwork, false},
		{"invalid stage", "bogus", 1_000_000, 365, "bogus", false},
	}
	for _, c := range cases {
		got, ok := EvaluateStage(c.stage, c.money, c.day)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: got (%q,%v), want (%q,%v)", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestStageRent(t *testing.T) {
	if StageRent(domain.StageStall) != 0 {
		t.Error("stall rent should be 0")
	}
	if StageRent(domain.StageStore) != 300 {
		t.Error("store rent should be 300")
	}
	if StageRent(domain.StageNetwork) != 800 {
		t.Error("network rent should be 800")
	}
	if StageRent("x") != 0 {
		t.Error("unknown stage rent should be 0")
	}
}

func TestDemandMath(t *testing.T) {
	if got := ExpectedDemand(10, 1.5); got != 15 {
		t.Errorf("ExpectedDemand = %v, want 15", got)
	}
	if got := ExpectedDemand(0, 1); got != 0 {
		t.Errorf("ExpectedDemand zero base = %v", got)
	}
	if got := ExpectedDemand(10, 0); got != 0 {
		t.Errorf("ExpectedDemand zero weight = %v", got)
	}

	if ClampWeight(0.1) != 0.2 || ClampWeight(10) != 5 || ClampWeight(2) != 2 {
		t.Error("ClampWeight wrong")
	}

	if got := UpdateWeight(1, 10, 10, 0.3); got != 1 {
		t.Errorf("weight ratio 1 = %v, want 1", got)
	}
	if got := UpdateWeight(1, 15, 10, 0.3); got != 1.15 {
		t.Errorf("weight ratio 1.5 = %v, want 1.15", got)
	}
	if got := UpdateWeight(1, 10, 0, 0.3); got != 1 {
		t.Errorf("zero expected = %v, want 1", got)
	}
	if got := UpdateWeight(1, 1000, 10, 0.3); got != 5 {
		t.Errorf("extreme weight = %v, want clamp 5", got)
	}
}

func TestUpdateDemand(t *testing.T) {
	d := domain.DemandModel{ProductID: 7, BaseDemand: 10, Weight: 1, UpdatedDay: 1}
	updated, hist := UpdateDemand(d, 20, 3, 0.3)
	if updated.ProductID != 7 || updated.UpdatedDay != 3 {
		t.Errorf("updated model wrong: %+v", updated)
	}
	if hist.ProductID != 7 || hist.Day != 3 || hist.SoldQty != 20 {
		t.Errorf("history wrong: %+v", hist)
	}
	if hist.WeightBefore != 1 || hist.WeightAfter != updated.Weight {
		t.Errorf("history weights wrong: %+v", hist)
	}
}

func TestSimulateDay(t *testing.T) {
	products := []domain.Product{
		mkProduct(1, "Кофе", 30, 60),
		mkProduct(2, "Булочка", 25, 55),
	}
	st := DayState{
		Game:      mkGame(0),
		Shop:      mkShop(5000),
		Products:  products,
		Stock:     map[int64]int{1: 50, 2: 50},
		Demands:   map[int64]domain.DemandModel{1: {ProductID: 1, BaseDemand: 5, Weight: 1, UpdatedDay: 1}, 2: {ProductID: 2, BaseDemand: 4, Weight: 1, UpdatedDay: 1}},
		Customers: []string{"Ольга", "Дмитрий"},
	}
	rng := rand.New(rand.NewSource(42))
	res := SimulateDay(st, rng)

	if res.Game.Day != 2 {
		t.Errorf("day = %d, want 2", res.Game.Day)
	}
	if len(res.Want) != 2 || len(res.Sold) != 2 {
		t.Errorf("demand aggregates: want=%d sold=%d", len(res.Want), len(res.Sold))
	}
	if len(res.Mutations) == 0 {
		t.Fatal("expected at least one sale")
	}

	// Core invariant: shop money equals start + sum of applied amounts.
	var sum int64
	for _, m := range res.Mutations {
		sum += m.Operation.Amount
	}
	if want := st.Shop.Money + sum; res.Shop.Money != want {
		t.Errorf("shop money = %d, want %d", res.Shop.Money, want)
	}
	if res.Stock[1] > st.Stock[1] || res.Stock[2] > st.Stock[2] {
		t.Errorf("stock grew without supply: %+v", res.Stock)
	}
}

func TestSimulateDayAutoOrder(t *testing.T) {
	product := mkProduct(1, "Кофе", 30, 60)
	st := DayState{
		Game:     mkGame(0),
		Shop:     mkShop(10000),
		Products: []domain.Product{product},
		Stock:    map[int64]int{1: 0},
		Demands:  map[int64]domain.DemandModel{1: {ProductID: 1, BaseDemand: 0, Weight: 1, UpdatedDay: 1}},
		Rules:    []domain.AutomationRule{{ID: 1, ShopID: 1, ProductID: 1, MinStock: 5, OrderQty: 10, Enabled: true}},
	}
	rng := rand.New(rand.NewSource(1))
	res := SimulateDay(st, rng)

	var autoOrder *Mutation
	for i := range res.Mutations {
		if res.Mutations[i].Operation.Type == domain.OpAutoOrder {
			autoOrder = &res.Mutations[i]
		}
	}
	if autoOrder == nil {
		t.Fatal("expected auto order mutation")
	}
	if res.Stock[1] != 10 {
		t.Errorf("stock after auto order = %d, want 10", res.Stock[1])
	}
	if len(res.Rules) != 1 || res.Rules[0].LastTriggeredDay == nil || *res.Rules[0].LastTriggeredDay != 1 {
		t.Errorf("rule not marked as triggered: %+v", res.Rules)
	}
	if autoOrder.Rule == nil {
		t.Error("auto order mutation should carry the rule")
	}
}

func TestSimulateDayAutoOrderNoMoney(t *testing.T) {
	product := mkProduct(1, "Кофе", 30, 60)
	st := DayState{
		Game:     mkGame(0),
		Shop:     mkShop(0),
		Products: []domain.Product{product},
		Stock:    map[int64]int{1: 0},
		Demands:  map[int64]domain.DemandModel{1: {ProductID: 1, BaseDemand: 0, Weight: 1, UpdatedDay: 1}},
		Rules:    []domain.AutomationRule{{ID: 1, ShopID: 1, ProductID: 1, MinStock: 5, OrderQty: 10, Enabled: true}},
	}
	res := SimulateDay(st, rand.New(rand.NewSource(1)))
	for _, m := range res.Mutations {
		if m.Operation.Type == domain.OpAutoOrder {
			t.Fatal("auto order should not happen without money")
		}
	}
	if len(res.Events) == 0 {
		t.Error("expected an explanatory event")
	}
}

func TestSimulateDayRent(t *testing.T) {
	st := DayState{
		Game:  mkGame(0),
		Shop:  mkShop(1000),
		Rules: nil,
	}
	st.Game.Stage = domain.StageStore
	res := SimulateDay(st, rand.New(rand.NewSource(1)))
	var rent *Mutation
	for i := range res.Mutations {
		if res.Mutations[i].Operation.Type == domain.OpExpense {
			rent = &res.Mutations[i]
		}
	}
	if rent == nil {
		t.Fatal("expected rent expense at store stage")
	}
	if rent.Operation.Amount != -300 {
		t.Errorf("rent amount = %d, want -300", rent.Operation.Amount)
	}

	st.Game.Stage = domain.StageStall
	res = SimulateDay(st, rand.New(rand.NewSource(1)))
	for _, m := range res.Mutations {
		if m.Operation.Type == domain.OpExpense {
			t.Error("stall should not pay rent")
		}
	}
}

func TestSimulateDays(t *testing.T) {
	st := DayState{
		Game:      mkGame(0),
		Shop:      mkShop(5000),
		Products:  []domain.Product{mkProduct(1, "Кофе", 30, 60)},
		Stock:     map[int64]int{1: 100},
		Demands:   map[int64]domain.DemandModel{1: {ProductID: 1, BaseDemand: 5, Weight: 1, UpdatedDay: 1}},
		Customers: []string{"Ольга"},
	}
	res := SimulateDays(st, 3, rand.New(rand.NewSource(7)))
	if len(res) != 3 {
		t.Fatalf("days = %d, want 3", len(res))
	}
	if res[2].Game.Day != 4 {
		t.Errorf("final day = %d, want 4", res[2].Game.Day)
	}
}

func TestAdaptDemandSkipsStockCappedDays(t *testing.T) {
	demands := map[int64]domain.DemandModel{
		1: {ProductID: 1, BaseDemand: 10, Weight: 1, UpdatedDay: 1},
	}
	// Wanted 7 but only 1 was sold: capped by stock, weight must stay untouched.
	updated, history := AdaptDemand(demands, map[int64]int{1: 1}, map[int64]int{1: 7}, 1, domain.DefaultDemandAlpha)
	if len(updated) != 0 || len(history) != 0 {
		t.Fatalf("stock-capped day must not adapt: %+v", updated)
	}
	// When everything asked for was sold, demand adapts.
	updated, history = AdaptDemand(demands, map[int64]int{1: 5}, map[int64]int{1: 5}, 2, domain.DefaultDemandAlpha)
	if len(updated) != 1 || len(history) != 1 {
		t.Fatalf("unconstrained day should adapt: %+v", updated)
	}
}

func TestPlanSupplyRejectsHugeQuantity(t *testing.T) {
	p := mkProduct(1, "Кофе", 30, 60)
	if _, err := PlanSupply(mkShop(1_000_000), domain.Inventory{}, p, MaxQuantity+1, 1); err == nil {
		t.Fatal("expected quantity rejection")
	}
}

func TestDrawDemandBounds(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	for i := 0; i < 200; i++ {
		got := drawDemand(10, rng)
		if got < 5 || got > 15 {
			t.Fatalf("drawDemand(10) = %d, out of [5,15]", got)
		}
	}
	if drawDemand(0, rng) != 0 {
		t.Error("drawDemand(0) should be 0")
	}
	if got := drawDemand(0.2, rng); got < 0 || got > 1 {
		t.Errorf("drawDemand(0.2) = %d", got)
	}
}

func TestRandomCustomer(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	if got := randomCustomer(rng, nil); got != "Покупатель" {
		t.Errorf("empty customer = %q", got)
	}
	names := []string{"Ольга", "Дмитрий"}
	got := randomCustomer(rng, names)
	if got != "Ольга" && got != "Дмитрий" {
		t.Errorf("unexpected customer %q", got)
	}
}

func TestHelpers(t *testing.T) {
	if minInt(3, 5) != 3 || minInt(5, 3) != 3 || minInt(4, 4) != 4 {
		t.Error("minInt wrong")
	}
	products := []domain.Product{mkProduct(1, "A", 1, 2), mkProduct(2, "B", 3, 4)}
	if p, ok := findProduct(products, 2); !ok || p.Name != "B" {
		t.Error("findProduct failed")
	}
	if _, ok := findProduct(products, 9); ok {
		t.Error("findProduct found missing id")
	}
}
