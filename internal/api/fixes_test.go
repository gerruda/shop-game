package api_test

import (
	"context"
	"sync"
	"testing"

	"shopgame/internal/domain"
	"shopgame/internal/engine"
)

func TestSupplyReturnsPersistedOperation(t *testing.T) {
	_, h := newTestAPI(t)
	rr := doJSON(h, "POST", "/api/shops/1/supply", map[string]any{"product_id": 1, "qty": 3})
	if rr.Code != 200 {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	resp := decode[struct {
		Operation domain.Operation `json:"operation"`
	}](t, rr)
	if resp.Operation.ID <= 0 {
		t.Errorf("operation id = %d, want persisted id", resp.Operation.ID)
	}
	if resp.Operation.CreatedAt.IsZero() {
		t.Error("operation created_at is zero")
	}

	rr = doJSON(h, "GET", "/api/shops/1/operations", nil)
	ops := decode[struct {
		Items []domain.Operation `json:"items"`
	}](t, rr)
	if len(ops.Items) != 1 || ops.Items[0].ID != resp.Operation.ID {
		t.Errorf("response operation not persisted: %+v", ops.Items)
	}
}

func TestRuleReferencedEntitiesMustExist(t *testing.T) {
	_, h := newTestAPI(t)

	rr := doJSON(h, "POST", "/api/automation-rules", map[string]any{
		"shop_id": 999, "product_id": 1, "min_stock": 5, "order_qty": 10,
	})
	if rr.Code != 404 {
		t.Errorf("missing shop status = %d, want 404", rr.Code)
	}
	rr = doJSON(h, "POST", "/api/automation-rules", map[string]any{
		"shop_id": 1, "product_id": 999, "min_stock": 5, "order_qty": 10,
	})
	if rr.Code != 404 {
		t.Errorf("missing product status = %d, want 404", rr.Code)
	}
	rr = doJSON(h, "DELETE", "/api/automation-rules/9999", nil)
	if rr.Code != 404 {
		t.Errorf("delete missing rule status = %d, want 404", rr.Code)
	}
}

func TestAdvanceDayRejectsOutOfRangeDays(t *testing.T) {
	_, h := newTestAPI(t)
	for _, days := range []int{0, -1, 1000} {
		rr := doJSON(h, "POST", "/api/game/advance-day", map[string]any{"days": days})
		if rr.Code != 400 {
			t.Errorf("days=%d status = %d, want 400", days, rr.Code)
		}
	}
}

func TestHugeQuantityRejected(t *testing.T) {
	_, h := newTestAPI(t)
	rr := doJSON(h, "POST", "/api/shops/1/supply", map[string]any{"product_id": 1, "qty": 1 << 40})
	if rr.Code != 400 {
		t.Errorf("status = %d, want 400", rr.Code)
	}
}

func TestOperationsPagingNormalized(t *testing.T) {
	_, h := newTestAPI(t)
	rr := doJSON(h, "GET", "/api/shops/1/operations?page=0&limit=0", nil)
	if rr.Code != 200 {
		t.Fatalf("status = %d", rr.Code)
	}
	resp := decode[struct {
		Page  int `json:"page"`
		Limit int `json:"limit"`
	}](t, rr)
	if resp.Page != 1 || resp.Limit != 20 {
		t.Errorf("page/limit = %d/%d, want 1/20", resp.Page, resp.Limit)
	}
}

func TestParallelSupplyKeepsReconciliation(t *testing.T) {
	_, h := newTestAPI(t)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			doJSON(h, "POST", "/api/shops/1/supply", map[string]any{"product_id": 2, "qty": 1})
		}()
	}
	wg.Wait()

	rr := doJSON(h, "GET", "/api/reports/period?shop_id=1", nil)
	rep := decode[struct {
		Reconciled bool `json:"reconciled"`
	}](t, rr)
	if !rep.Reconciled {
		t.Fatal("reconciliation broken after concurrent supplies")
	}
}

func TestAdvanceDayAggregatesDemandAcrossShops(t *testing.T) {
	st, h := newTestAPI(t)
	ctx := context.Background()

	game, err := st.GetGame(ctx)
	if err != nil {
		t.Fatal(err)
	}
	game.Stage = domain.StageNetwork
	game.Day = 30
	if err := st.UpdateGame(ctx, game); err != nil {
		t.Fatal(err)
	}
	second := &domain.Shop{Name: "Второй магазин", Kind: domain.KindStore, OpenedDay: 30, Money: 10000, InitialMoney: 10000}
	if _, err := st.InsertShop(ctx, second); err != nil {
		t.Fatal(err)
	}
	products, err := st.ListProducts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	shops, err := st.ListShops(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, sh := range shops {
		for _, p := range products {
			if err := st.UpsertInventory(ctx, &domain.Inventory{ShopID: sh.ID, ProductID: p.ID, Qty: 100}); err != nil {
				t.Fatal(err)
			}
		}
	}

	rr := doJSON(h, "POST", "/api/game/advance-day", map[string]any{"days": 2, "seed": 1})
	if rr.Code != 200 {
		t.Fatalf("advance-day status = %d body=%s", rr.Code, rr.Body.String())
	}

	// One demand-history row per product per simulated day across both shops.
	for _, p := range products {
		history, err := st.ListDemandHistory(ctx, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		byDay := map[int]int{}
		for _, row := range history {
			byDay[row.Day]++
		}
		for day, count := range byDay {
			if count > 1 {
				t.Fatalf("product %d day %d: %d demand history rows, want <= 1", p.ID, day, count)
			}
		}
	}

	// Both shops must stay reconciled.
	for _, sh := range shops {
		shop, err := st.GetShop(ctx, sh.ID)
		if err != nil {
			t.Fatal(err)
		}
		ops, err := st.AllOperations(ctx, sh.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got := engine.Reconcile(shop.InitialMoney, ops); got != shop.Money {
			t.Fatalf("shop %d not reconciled: computed %d, actual %d", sh.ID, got, shop.Money)
		}
	}
}
