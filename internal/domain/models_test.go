package domain

import (
	"errors"
	"testing"
)

func TestStageValid(t *testing.T) {
	for _, s := range []Stage{StageStall, StageStore, StageNetwork} {
		if !s.Valid() {
			t.Errorf("%q should be valid", s)
		}
	}
	for _, s := range []Stage{"", "shop", "NETWORK"} {
		if s.Valid() {
			t.Errorf("%q should be invalid", s)
		}
	}
}

func TestStageNext(t *testing.T) {
	cases := []struct {
		in  Stage
		out Stage
		ok  bool
	}{
		{StageStall, StageStore, true},
		{StageStore, StageNetwork, true},
		{StageNetwork, StageNetwork, false},
		{"weird", "weird", false},
	}
	for _, c := range cases {
		out, ok := c.in.Next()
		if out != c.out || ok != c.ok {
			t.Errorf("Next(%q) = (%q,%v), want (%q,%v)", c.in, out, ok, c.out, c.ok)
		}
	}
}

func TestStageLabel(t *testing.T) {
	if got := StageStall.Label(); got != "Ларёк" {
		t.Errorf("stall label = %q", got)
	}
	if got := StageStore.Label(); got != "Магазин" {
		t.Errorf("store label = %q", got)
	}
	if got := StageNetwork.Label(); got != "Сеть" {
		t.Errorf("network label = %q", got)
	}
	if got := Stage("x").Label(); got != "x" {
		t.Errorf("fallback label = %q", got)
	}
}

func TestOperationType(t *testing.T) {
	valid := []OperationType{OpSupply, OpSale, OpExpense, OpWithdrawal, OpAutoOrder, OpTransfer}
	for _, o := range valid {
		if !o.Valid() {
			t.Errorf("%q should be valid", o)
		}
	}
	if OperationType("bogus").Valid() {
		t.Error("bogus type should be invalid")
	}
	if !OpSale.IsCredit() {
		t.Error("sale should be a credit")
	}
	if OpSupply.IsCredit() {
		t.Error("supply should not be a credit")
	}
	for _, o := range []OperationType{OpSupply, OpSale, OpAutoOrder} {
		if !o.IsCountable() {
			t.Errorf("%q should be countable", o)
		}
	}
	for _, o := range []OperationType{OpExpense, OpWithdrawal, OpTransfer} {
		if o.IsCountable() {
			t.Errorf("%q should not be countable", o)
		}
	}
}

func TestUpgradeRequirement(t *testing.T) {
	money, day, ok := UpgradeRequirement(StageStore)
	if !ok || money != StoreUpgradeMoney || day != 1 {
		t.Errorf("store upgrade = %d,%d,%v", money, day, ok)
	}
	money, day, ok = UpgradeRequirement(StageNetwork)
	if !ok || money != NetworkUpgradeMoney || day != NetworkMinDay {
		t.Errorf("network upgrade = %d,%d,%v", money, day, ok)
	}
	if _, _, ok := UpgradeRequirement(StageStall); ok {
		t.Error("stall upgrade should not be ok")
	}
}

func TestProductValidate(t *testing.T) {
	good := Product{Name: "Кофе", Unit: "стакан", BuyPrice: 30, SellPrice: 60, AvailableFromStage: StageStall}
	if err := good.Validate(); err != nil {
		t.Fatalf("valid product rejected: %v", err)
	}
	cases := []struct {
		name  string
		mut   func(*Product)
		field string
	}{
		{"no name", func(p *Product) { p.Name = "" }, "name"},
		{"no unit", func(p *Product) { p.Unit = "" }, "unit"},
		{"negative buy", func(p *Product) { p.BuyPrice = -1 }, "buy_price"},
		{"zero sell", func(p *Product) { p.SellPrice = 0 }, "sell_price"},
		{"bad stage", func(p *Product) { p.AvailableFromStage = "x" }, "available_from_stage"},
	}
	for _, c := range cases {
		p := good
		c.mut(&p)
		err := p.Validate()
		if err == nil {
			t.Fatalf("%s: expected error", c.name)
		}
		if !isFieldError(err, c.field) {
			t.Errorf("%s: expected field %q, got %v", c.name, c.field, err)
		}
	}
}

func TestShopValidate(t *testing.T) {
	good := Shop{Name: "Ларёк", Kind: KindStall, Money: 100}
	if err := good.Validate(); err != nil {
		t.Fatalf("valid shop rejected: %v", err)
	}
	cases := []struct {
		name  string
		mut   func(*Shop)
		field string
	}{
		{"no name", func(s *Shop) { s.Name = "" }, "name"},
		{"bad kind", func(s *Shop) { s.Kind = "kiosk" }, "kind"},
		{"negative money", func(s *Shop) { s.Money = -5 }, "money"},
	}
	for _, c := range cases {
		s := good
		c.mut(&s)
		if err := s.Validate(); err == nil || !isFieldError(err, c.field) {
			t.Errorf("%s: got %v", c.name, err)
		}
	}
}

func TestAutomationRuleValidate(t *testing.T) {
	good := AutomationRule{ShopID: 1, ProductID: 2, MinStock: 3, OrderQty: 10}
	if err := good.Validate(); err != nil {
		t.Fatalf("valid rule rejected: %v", err)
	}
	cases := []struct {
		name  string
		mut   func(*AutomationRule)
		field string
	}{
		{"no shop", func(r *AutomationRule) { r.ShopID = 0 }, "shop_id"},
		{"no product", func(r *AutomationRule) { r.ProductID = 0 }, "product_id"},
		{"negative min", func(r *AutomationRule) { r.MinStock = -1 }, "min_stock"},
		{"zero order qty", func(r *AutomationRule) { r.OrderQty = 0 }, "order_qty"},
	}
	for _, c := range cases {
		r := good
		c.mut(&r)
		if err := r.Validate(); err == nil || !isFieldError(err, c.field) {
			t.Errorf("%s: got %v", c.name, err)
		}
	}
}

func TestOperationValidate(t *testing.T) {
	pid := int64(1)
	sale := Operation{Type: OpSale, ProductID: &pid, Qty: 2, Amount: 120}
	if err := sale.Validate(); err != nil {
		t.Fatalf("valid sale rejected: %v", err)
	}
	supply := Operation{Type: OpSupply, ProductID: &pid, Qty: 5, Amount: -150}
	if err := supply.Validate(); err != nil {
		t.Fatalf("valid supply rejected: %v", err)
	}
	expense := Operation{Type: OpExpense, Qty: 0, Amount: -100}
	if err := expense.Validate(); err != nil {
		t.Fatalf("valid expense rejected: %v", err)
	}

	bad := []Operation{
		{Type: "bogus"},
		{Type: OpSale, ProductID: &pid, Qty: 1, Amount: -10},
		{Type: OpSupply, Qty: 1, Amount: -10},
		{Type: OpSale, Qty: 1, Amount: 10},
	}
	for i, o := range bad {
		if err := o.Validate(); err == nil {
			t.Errorf("case %d: expected validation error", i)
		}
	}
}

func TestErrValidationIsExported(t *testing.T) {
	if !errors.Is(ErrValidation, ErrValidation) {
		t.Fatal("sentinel error broken")
	}
}
