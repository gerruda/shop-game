package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"shopgame/internal/api"
	"shopgame/internal/domain"
	"shopgame/internal/obs"
	"shopgame/internal/store"
)

func newTestAPI(t *testing.T) (*store.Store, http.Handler) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "api.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st, api.New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), obs.NewMetrics())
}

func doJSON(h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	var reader io.Reader = http.NoBody
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func doRaw(h http.Handler, method, path, raw string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewReader([]byte(raw)))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func decode[T any](t *testing.T, rr *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rr.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %T: %v; body=%s", v, err, rr.Body.String())
	}
	return v
}

func errCode(t *testing.T, rr *httptest.ResponseRecorder) string {
	t.Helper()
	var e struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &e); err != nil {
		t.Fatalf("decode error: %v; body=%s", err, rr.Body.String())
	}
	return e.Error
}

func TestHealth(t *testing.T) {
	_, h := newTestAPI(t)
	rr := doJSON(h, "GET", "/healthz", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
}

func TestState(t *testing.T) {
	_, h := newTestAPI(t)
	rr := doJSON(h, "GET", "/api/state", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	resp := decode[struct {
		Game     domain.Game      `json:"game"`
		Shops    []domain.Shop    `json:"shops"`
		Products []domain.Product `json:"products"`
		Upgrade  *struct {
			Can bool `json:"can"`
		} `json:"upgrade"`
	}](t, rr)
	if resp.Game.Stage != domain.StageStall {
		t.Errorf("stage = %q", resp.Game.Stage)
	}
	if len(resp.Shops) != 1 || resp.Shops[0].Money != 5000 {
		t.Errorf("shops = %+v", resp.Shops)
	}
	if len(resp.Products) != 6 {
		t.Errorf("products = %d", len(resp.Products))
	}
	if resp.Upgrade == nil || resp.Upgrade.Can {
		t.Errorf("upgrade = %+v, want not ready", resp.Upgrade)
	}
}

func TestProducts(t *testing.T) {
	_, h := newTestAPI(t)
	rr := doJSON(h, "GET", "/api/products", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	products := decode[[]domain.Product](t, rr)
	if len(products) != 6 {
		t.Errorf("products = %d", len(products))
	}
}

func TestInventory(t *testing.T) {
	_, h := newTestAPI(t)
	rr := doJSON(h, "GET", "/api/shops/1/inventory", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	items := decode[[]struct {
		ProductID int64 `json:"product_id"`
		Qty       int   `json:"qty"`
		Name      string
	}](t, rr)
	if len(items) != 6 {
		t.Fatalf("items = %d", len(items))
	}
}

func TestSupply(t *testing.T) {
	_, h := newTestAPI(t)
	rr := doJSON(h, "POST", "/api/shops/1/supply", map[string]any{"product_id": 1, "qty": 5})
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	resp := decode[struct {
		Shop      domain.Shop      `json:"shop"`
		Inventory domain.Inventory `json:"inventory"`
		Operation domain.Operation `json:"operation"`
	}](t, rr)
	if resp.Shop.Money != 4850 {
		t.Errorf("money = %d, want 4850", resp.Shop.Money)
	}
	if resp.Inventory.Qty != 20 {
		t.Errorf("qty = %d, want 20", resp.Inventory.Qty)
	}
	if resp.Operation.Type != domain.OpSupply || resp.Operation.Amount != -150 {
		t.Errorf("operation = %+v", resp.Operation)
	}
}

func TestSupplyInsufficientFunds(t *testing.T) {
	_, h := newTestAPI(t)
	rr := doJSON(h, "POST", "/api/shops/1/supply", map[string]any{"product_id": 1, "qty": 100000})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rr.Code)
	}
	if code := errCode(t, rr); code != "insufficient_funds" {
		t.Errorf("code = %q", code)
	}
}

func TestSale(t *testing.T) {
	_, h := newTestAPI(t)
	rr := doJSON(h, "POST", "/api/shops/1/sale", map[string]any{"product_id": 1, "qty": 2})
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	resp := decode[struct {
		Shop      domain.Shop      `json:"shop"`
		Inventory domain.Inventory `json:"inventory"`
	}](t, rr)
	if resp.Shop.Money != 5120 {
		t.Errorf("money = %d, want 5120", resp.Shop.Money)
	}
	if resp.Inventory.Qty != 13 {
		t.Errorf("qty = %d, want 13", resp.Inventory.Qty)
	}

	// Selling more than available must fail with insufficient_stock.
	rr = doJSON(h, "POST", "/api/shops/1/sale", map[string]any{"product_id": 1, "qty": 100})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rr.Code)
	}
	if code := errCode(t, rr); code != "insufficient_stock" {
		t.Errorf("code = %q", code)
	}
}

func TestWithdraw(t *testing.T) {
	_, h := newTestAPI(t)
	rr := doJSON(h, "POST", "/api/shops/1/withdraw", map[string]any{"amount": 100})
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	resp := decode[struct {
		Shop domain.Shop `json:"shop"`
		Game domain.Game `json:"game"`
	}](t, rr)
	if resp.Shop.Money != 4900 {
		t.Errorf("money = %d, want 4900", resp.Shop.Money)
	}
	if resp.Game.PlayerMoney != 100 {
		t.Errorf("player money = %d, want 100", resp.Game.PlayerMoney)
	}
}

func TestOperations(t *testing.T) {
	_, h := newTestAPI(t)
	doJSON(h, "POST", "/api/shops/1/supply", map[string]any{"product_id": 1, "qty": 5})
	doJSON(h, "POST", "/api/shops/1/sale", map[string]any{"product_id": 1, "qty": 2})

	rr := doJSON(h, "GET", "/api/shops/1/operations", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	resp := decode[struct {
		Items []domain.Operation `json:"items"`
		Total int                `json:"total"`
	}](t, rr)
	if resp.Total != 2 || len(resp.Items) != 2 {
		t.Fatalf("total=%d len=%d", resp.Total, len(resp.Items))
	}
	if resp.Items[0].Type != domain.OpSale {
		t.Errorf("newest op = %q, want sale", resp.Items[0].Type)
	}

	rr = doJSON(h, "GET", "/api/shops/1/operations?type=sale", nil)
	resp = decode[struct {
		Items []domain.Operation `json:"items"`
		Total int                `json:"total"`
	}](t, rr)
	if resp.Total != 1 {
		t.Errorf("filtered total = %d, want 1", resp.Total)
	}
}

func TestAdvanceDay(t *testing.T) {
	_, h := newTestAPI(t)
	rr := doJSON(h, "POST", "/api/game/advance-day", map[string]any{"days": 2, "seed": 1})
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	resp := decode[struct {
		Days       int `json:"days"`
		Day        int `json:"day"`
		Operations int `json:"operations"`
	}](t, rr)
	if resp.Days != 2 || resp.Day != 3 {
		t.Errorf("days=%d day=%d", resp.Days, resp.Day)
	}
	if resp.Operations == 0 {
		t.Error("expected some simulated operations")
	}
}

func TestUpgrade(t *testing.T) {
	st, h := newTestAPI(t)
	ctx := context.Background()

	rr := doJSON(h, "POST", "/api/game/upgrade", nil)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("not ready status = %d", rr.Code)
	}
	if code := errCode(t, rr); code != "not_ready" {
		t.Errorf("code = %q", code)
	}

	shops, err := st.ListShops(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sh := shops[0]
	sh.Money = 20000
	if err := st.UpdateShop(ctx, &sh); err != nil {
		t.Fatal(err)
	}

	rr = doJSON(h, "POST", "/api/game/upgrade", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("upgrade status = %d body=%s", rr.Code, rr.Body.String())
	}
	resp := decode[struct {
		Game       domain.Game `json:"game"`
		StageLabel string      `json:"stage_label"`
	}](t, rr)
	if resp.Game.Stage != domain.StageStore || resp.StageLabel != "Магазин" {
		t.Errorf("stage=%q label=%q", resp.Game.Stage, resp.StageLabel)
	}
}

func TestRulesCRUD(t *testing.T) {
	_, h := newTestAPI(t)
	rr := doJSON(h, "POST", "/api/automation-rules", map[string]any{
		"shop_id": 1, "product_id": 1, "min_stock": 5, "order_qty": 10, "enabled": true,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", rr.Code, rr.Body.String())
	}
	created := decode[struct {
		ID   int64                 `json:"id"`
		Rule domain.AutomationRule `json:"rule"`
	}](t, rr)
	if created.ID == 0 {
		t.Fatal("zero id")
	}

	rr = doJSON(h, "GET", "/api/automation-rules?shop_id=1", nil)
	rules := decode[[]domain.AutomationRule](t, rr)
	if len(rules) != 1 {
		t.Fatalf("rules = %d", len(rules))
	}

	rr = doJSON(h, "PUT", "/api/automation-rules/"+jsonInt(created.ID), map[string]any{
		"shop_id": 1, "product_id": 1, "min_stock": 5, "order_qty": 10, "enabled": false,
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("update status = %d", rr.Code)
	}
	rr = doJSON(h, "GET", "/api/automation-rules?shop_id=1", nil)
	rules = decode[[]domain.AutomationRule](t, rr)
	if len(rules) != 1 || rules[0].Enabled {
		t.Errorf("rules after update = %+v", rules)
	}

	rr = doJSON(h, "DELETE", "/api/automation-rules/"+jsonInt(created.ID), nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("delete status = %d", rr.Code)
	}
	rr = doJSON(h, "GET", "/api/automation-rules?shop_id=1", nil)
	rules = decode[[]domain.AutomationRule](t, rr)
	if len(rules) != 0 {
		t.Errorf("rules after delete = %d", len(rules))
	}
}

func TestAdaptationReset(t *testing.T) {
	st, h := newTestAPI(t)
	ctx := context.Background()

	d, err := st.GetDemandModel(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	d.Weight = 2.5
	if err := st.UpsertDemandModel(ctx, d); err != nil {
		t.Fatal(err)
	}

	rr := doJSON(h, "GET", "/api/adaptation", nil)
	items := decode[[]struct {
		ProductID int64   `json:"product_id"`
		Weight    float64 `json:"weight"`
	}](t, rr)
	found := false
	for _, it := range items {
		if it.ProductID == 1 && it.Weight == 2.5 {
			found = true
		}
	}
	if !found {
		t.Errorf("weight 2.5 not found: %+v", items)
	}

	rr = doJSON(h, "POST", "/api/adaptation/reset", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("reset status = %d", rr.Code)
	}
	d2, _ := st.GetDemandModel(ctx, 1)
	if d2.Weight != 1.0 {
		t.Errorf("weight after reset = %v", d2.Weight)
	}
}

func TestReportReconciled(t *testing.T) {
	_, h := newTestAPI(t)
	doJSON(h, "POST", "/api/shops/1/supply", map[string]any{"product_id": 1, "qty": 5})
	doJSON(h, "POST", "/api/shops/1/sale", map[string]any{"product_id": 1, "qty": 2})

	rr := doJSON(h, "GET", "/api/reports/period?shop_id=1", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	rep := decode[struct {
		Sales         int64 `json:"sales"`
		Supplies      int64 `json:"supplies"`
		Net           int64 `json:"net"`
		StartingMoney int64 `json:"starting_money"`
		CurrentMoney  int64 `json:"current_money"`
		ComputedMoney int64 `json:"computed_money"`
		Reconciled    bool  `json:"reconciled"`
	}](t, rr)
	if rep.StartingMoney != 5000 || rep.CurrentMoney != 4970 {
		t.Errorf("money start=%d current=%d", rep.StartingMoney, rep.CurrentMoney)
	}
	if rep.Sales != 120 || rep.Supplies != -150 || rep.Net != -30 {
		t.Errorf("sums sales=%d supplies=%d net=%d", rep.Sales, rep.Supplies, rep.Net)
	}
	if !rep.Reconciled || rep.ComputedMoney != rep.CurrentMoney {
		t.Errorf("reconciliation failed: computed=%d current=%d", rep.ComputedMoney, rep.CurrentMoney)
	}
}

func TestOpenShopLocked(t *testing.T) {
	_, h := newTestAPI(t)
	rr := doJSON(h, "POST", "/api/shops", map[string]any{"name": "Второй"})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rr.Code)
	}
	if code := errCode(t, rr); code != "stage_locked" {
		t.Errorf("code = %q", code)
	}
}

func TestBadRequests(t *testing.T) {
	_, h := newTestAPI(t)

	rr := doRaw(h, "POST", "/api/shops/1/supply", "{bad json")
	if rr.Code != http.StatusBadRequest {
		t.Errorf("bad json status = %d", rr.Code)
	}

	rr = doJSON(h, "GET", "/api/shops/abc/inventory", nil)
	if rr.Code != http.StatusBadRequest {
		t.Errorf("bad id status = %d", rr.Code)
	}

	rr = doJSON(h, "GET", "/api/shops/999/inventory", nil)
	if rr.Code != http.StatusNotFound {
		t.Errorf("missing shop status = %d", rr.Code)
	}

	rr = doJSON(h, "POST", "/api/shops/1/supply", map[string]any{"product_id": 999, "qty": 1})
	if rr.Code != http.StatusNotFound {
		t.Errorf("missing product status = %d", rr.Code)
	}
}

func jsonInt(v int64) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}
