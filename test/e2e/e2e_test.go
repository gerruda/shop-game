// Package e2e_test drives the whole stack over real HTTP: store, engine and API.
package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"shopgame/internal/api"
	"shopgame/internal/obs"
	"shopgame/internal/store"
)

type client struct {
	t    *testing.T
	base string
	hc   *http.Client
}

func newClient(t *testing.T) *client {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "e2e.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	metrics := obs.NewMetrics()
	apiHandler := api.New(st, logger, metrics)

	root := http.NewServeMux()
	root.Handle("/api/", apiHandler)
	root.Handle("/healthz", apiHandler)
	root.Handle("/metrics", metrics.Handler())

	srv := httptest.NewServer(obs.Middleware(logger, metrics, root))
	t.Cleanup(srv.Close)
	return &client{t: t, base: srv.URL, hc: srv.Client()}
}

func TestMetricsAndRequestID(t *testing.T) {
	c := newClient(t)
	c.must("POST", "/api/shops/1/supply", map[string]any{"product_id": 1, "qty": 2}, nil)

	// Every response carries a request id.
	req, err := http.NewRequest("GET", c.base+"/api/state", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	requestID := resp.Header.Get("X-Request-ID")
	_ = resp.Body.Close()
	if requestID == "" {
		t.Error("X-Request-ID header is missing")
	}

	// Prometheus exposition includes HTTP and business metrics.
	code, body := c.do("GET", "/metrics", nil)
	if code != http.StatusOK {
		t.Fatalf("/metrics status = %d", code)
	}
	text := string(body)
	for _, want := range []string{
		"# TYPE shop_http_requests_total counter",
		"shop_http_request_duration_seconds_bucket",
		`shop_operations_total{type="supply"} 1`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("/metrics is missing %q", want)
		}
	}

	// Simulated days are counted too.
	c.must("POST", "/api/game/advance-day", map[string]any{"days": 2, "seed": 1}, nil)
	_, body = c.do("GET", "/metrics", nil)
	if !strings.Contains(string(body), "shop_simulated_days_total 2") {
		t.Errorf("/metrics is missing simulated days counter")
	}
}

func (c *client) do(method, path string, body any) (int, []byte) {
	c.t.Helper()
	var reader io.Reader = http.NoBody
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		c.t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data
}

func (c *client) must(method, path string, body any, out any) {
	c.t.Helper()
	code, data := c.do(method, path, body)
	if code != http.StatusOK && code != http.StatusCreated {
		c.t.Fatalf("%s %s -> %d: %s", method, path, code, data)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			c.t.Fatalf("decode %s %s: %v: %s", method, path, err, data)
		}
	}
}

type state struct {
	Game  gameState  `json:"game"`
	Shops []shopJSON `json:"shops"`
}

type gameState struct {
	Stage       string `json:"stage"`
	Day         int    `json:"day"`
	PlayerMoney int64  `json:"player_money"`
}

type shopJSON struct {
	ID    int64 `json:"id"`
	Money int64 `json:"money"`
}

func TestFullCustomerJourney(t *testing.T) {
	c := newClient(t)

	// 1. Fresh game: stall with 5000 money and starting stock.
	var st state
	c.must("GET", "/api/state", nil, &st)
	if st.Game.Stage != "stall" || st.Shops[0].Money != 5000 {
		t.Fatalf("unexpected start: %+v", st)
	}

	// 2. Accept a supply.
	var supply struct {
		Shop      shopJSON `json:"shop"`
		Inventory struct {
			Qty int `json:"qty"`
		} `json:"inventory"`
	}
	c.must("POST", "/api/shops/1/supply", map[string]any{"product_id": 1, "qty": 10}, &supply)
	if supply.Shop.Money != 4700 || supply.Inventory.Qty != 25 {
		t.Fatalf("supply wrong: %+v", supply)
	}

	// 3. Make a sale.
	var sale struct {
		Shop      shopJSON `json:"shop"`
		Inventory struct {
			Qty int `json:"qty"`
		} `json:"inventory"`
	}
	c.must("POST", "/api/shops/1/sale", map[string]any{"product_id": 1, "qty": 5}, &sale)
	if sale.Shop.Money != 5000 || sale.Inventory.Qty != 20 {
		t.Fatalf("sale wrong: %+v", sale)
	}

	// 4. Inventory reflects the stock.
	var inventory []struct {
		ProductID int64 `json:"product_id"`
		Qty       int   `json:"qty"`
	}
	c.must("GET", "/api/shops/1/inventory", nil, &inventory)
	if len(inventory) != 6 {
		t.Fatalf("inventory size = %d", len(inventory))
	}
	var stock int
	for _, item := range inventory {
		if item.ProductID == 1 {
			stock = item.Qty
		}
	}
	if stock != 20 {
		t.Fatalf("stock = %d, want 20", stock)
	}

	// 5. Operations and reconciliation.
	var ops struct {
		Total int `json:"total"`
	}
	c.must("GET", "/api/shops/1/operations", nil, &ops)
	if ops.Total != 2 {
		t.Fatalf("operations = %d, want 2", ops.Total)
	}
	report := readReport(t, c)
	if !report.Reconciled || report.Sales != 300 || report.Supplies != -300 || report.Net != 0 {
		t.Fatalf("report after trade: %+v", report)
	}

	// 6. Automation rule: stock 20 < 30 must trigger an auto order next day.
	c.must("POST", "/api/automation-rules", map[string]any{
		"shop_id": 1, "product_id": 1, "min_stock": 30, "order_qty": 10, "enabled": true,
	}, nil)
	var day struct {
		Day        int `json:"day"`
		Operations int `json:"operations"`
	}
	c.must("POST", "/api/game/advance-day", map[string]any{"days": 1, "seed": 5}, &day)
	if day.Day != 2 || day.Operations == 0 {
		t.Fatalf("advance-day wrong: %+v", day)
	}
	var autoOrders struct {
		Total int `json:"total"`
	}
	c.must("GET", "/api/shops/1/operations?type=auto_order", nil, &autoOrders)
	if autoOrders.Total == 0 {
		t.Fatal("automation rule did not trigger an auto order")
	}

	// 7. Generate a larger stream of operations and keep the books balanced.
	c.must("POST", "/api/game/advance-day", map[string]any{"days": 5, "seed": 9}, &day)
	if day.Day != 7 {
		t.Fatalf("day = %d, want 7", day.Day)
	}
	report = readReport(t, c)
	if !report.Reconciled {
		t.Fatalf("report not reconciled after simulation: %+v", report)
	}

	// 8. Player withdrawal is tracked separately from shop money.
	var withdraw struct {
		Shop shopJSON  `json:"shop"`
		Game gameState `json:"game"`
	}
	c.must("POST", "/api/shops/1/withdraw", map[string]any{"amount": 200}, &withdraw)
	if withdraw.Game.PlayerMoney != 200 {
		t.Fatalf("player money = %d, want 200", withdraw.Game.PlayerMoney)
	}
	c.must("GET", "/api/state", nil, &st)
	if st.Game.PlayerMoney != 200 {
		t.Fatalf("state player money = %d, want 200", st.Game.PlayerMoney)
	}
	report = readReport(t, c)
	if !report.Reconciled || report.Withdrawals != -200 {
		t.Fatalf("report after withdrawal: %+v", report)
	}

	// 9. Adaptation: weights change after days, reset restores them.
	var adaptation []struct {
		ProductID int64   `json:"product_id"`
		Weight    float64 `json:"weight"`
	}
	c.must("GET", "/api/adaptation", nil, &adaptation)
	if len(adaptation) != 6 {
		t.Fatalf("adaptation items = %d", len(adaptation))
	}
	c.must("POST", "/api/adaptation/reset", nil, nil)
	c.must("GET", "/api/adaptation", nil, &adaptation)
	for _, item := range adaptation {
		if item.Weight != 1.0 {
			t.Fatalf("weight after reset = %v for product %d", item.Weight, item.ProductID)
		}
	}

	// 10. Upgrade is locked until the money threshold is reached.
	code, _ := c.do("POST", "/api/game/upgrade", nil)
	if code != http.StatusBadRequest {
		t.Fatalf("upgrade status = %d, want 400", code)
	}
}

func readReport(t *testing.T, c *client) struct {
	Sales         int64 `json:"sales"`
	Supplies      int64 `json:"supplies"`
	Withdrawals   int64 `json:"withdrawals"`
	Net           int64 `json:"net"`
	StartingMoney int64 `json:"starting_money"`
	CurrentMoney  int64 `json:"current_money"`
	ComputedMoney int64 `json:"computed_money"`
	Reconciled    bool  `json:"reconciled"`
} {
	t.Helper()
	var rep struct {
		Sales         int64 `json:"sales"`
		Supplies      int64 `json:"supplies"`
		Withdrawals   int64 `json:"withdrawals"`
		Net           int64 `json:"net"`
		StartingMoney int64 `json:"starting_money"`
		CurrentMoney  int64 `json:"current_money"`
		ComputedMoney int64 `json:"computed_money"`
		Reconciled    bool  `json:"reconciled"`
	}
	c.must("GET", "/api/reports/period?shop_id=1", nil, &rep)
	return rep
}

func TestErrorsOverHTTP(t *testing.T) {
	c := newClient(t)

	code, _ := c.do("POST", "/api/shops/1/sale", map[string]any{"product_id": 1, "qty": 1000})
	if code != http.StatusBadRequest {
		t.Fatalf("oversell status = %d, want 400", code)
	}
	code, _ = c.do("GET", "/api/shops/999/inventory", nil)
	if code != http.StatusNotFound {
		t.Fatalf("missing shop status = %d, want 404", code)
	}
	code, _ = c.do("GET", "/healthz", nil)
	if code != http.StatusOK {
		t.Fatalf("health status = %d", code)
	}
}
