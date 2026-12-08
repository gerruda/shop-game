package api

import (
	"context"
	"errors"
	"math/rand"
	"net/http"
	"time"

	"shopgame/internal/domain"
	"shopgame/internal/engine"
	"shopgame/internal/obs"
	"shopgame/internal/store"
)

// --- state & catalog -------------------------------------------------------

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	game, err := s.store.GetGame(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	shops, err := s.store.ListShops(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	products, err := s.store.ListProducts(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	resp := stateResponse{
		Game:       *game,
		Shops:      shops,
		Products:   products,
		StageLabel: game.Stage.Label(),
	}
	var total int64
	for _, sh := range shops {
		total += sh.Money
	}
	if next, ok := game.Stage.Next(); ok {
		needMoney, needDay, _ := domain.UpgradeRequirement(next)
		resp.Upgrade = &upgradeInfo{
			NextStage: string(next),
			NextLabel: next.Label(),
			NeedMoney: needMoney,
			HaveMoney: total,
			NeedDay:   needDay,
			Day:       game.Day,
			Can:       total >= needMoney && game.Day >= needDay,
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleProducts(w http.ResponseWriter, r *http.Request) {
	products, err := s.store.ListProducts(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, products)
}

func (s *Server) handleInventory(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	shopID, err := pathID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_id", err.Error(), nil)
		return
	}
	if _, err := s.store.GetShop(ctx, shopID); err != nil {
		s.fail(w, err)
		return
	}
	products, err := s.store.ListProducts(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	inv, err := s.store.ListInventory(ctx, shopID)
	if err != nil {
		s.fail(w, err)
		return
	}
	byID := make(map[int64]domain.Product, len(products))
	for _, p := range products {
		byID[p.ID] = p
	}
	items := make([]inventoryItem, 0, len(inv))
	for _, i := range inv {
		p := byID[i.ProductID]
		items = append(items, inventoryItem{
			ProductID: i.ProductID, Name: p.Name, Unit: p.Unit,
			Qty: i.Qty, BuyPrice: p.BuyPrice, SellPrice: p.SellPrice,
		})
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleOperations(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	shopID, err := pathID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_id", err.Error(), nil)
		return
	}
	if _, err := s.store.GetShop(ctx, shopID); err != nil {
		s.fail(w, err)
		return
	}
	page := queryInt(r, "page", 1)
	if page < 1 {
		page = 1
	}
	limit := queryInt(r, "limit", 50)
	if limit < 1 {
		limit = 20
	}
	if limit > 500 {
		limit = 500
	}
	filter := store.OperationFilter{
		Type:  domain.OperationType(r.URL.Query().Get("type")),
		Query: r.URL.Query().Get("q"),
		Page:  page,
		Limit: limit,
	}
	if pid, ok := queryInt64(r, "product"); ok {
		filter.ProductID = &pid
	}
	if from, ok := queryInt64(r, "from"); ok {
		filter.FromDay = int(from)
	}
	if to, ok := queryInt64(r, "to"); ok {
		filter.ToDay = int(to)
	}
	ops, total, err := s.store.ListOperations(ctx, shopID, filter)
	if err != nil {
		s.fail(w, err)
		return
	}
	if ops == nil {
		ops = []domain.Operation{}
	}
	writeJSON(w, http.StatusOK, operationsResponse{
		Items: ops, Total: total, Page: filter.Page, Limit: filter.Limit,
	})
}

// --- shop actions ----------------------------------------------------------

type quantityRequest struct {
	ProductID int64 `json:"product_id"`
	Qty       int   `json:"qty"`
}

func (s *Server) handleSupply(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s.mu.Lock()
	defer s.mu.Unlock()

	shopID, err := pathID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_id", err.Error(), nil)
		return
	}
	var req quantityRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error(), nil)
		return
	}
	shop, err := s.store.GetShop(ctx, shopID)
	if err != nil {
		s.fail(w, err)
		return
	}
	product, err := s.store.GetProduct(ctx, req.ProductID)
	if err != nil {
		s.fail(w, err)
		return
	}
	game, err := s.store.GetGame(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	inv, err := s.store.GetInventory(ctx, shopID, req.ProductID)
	if errors.Is(err, store.ErrNotFound) {
		inv = &domain.Inventory{ShopID: shopID, ProductID: req.ProductID}
	} else if err != nil {
		s.fail(w, err)
		return
	}
	m, err := engine.PlanSupply(*shop, *inv, *product, req.Qty, game.Day)
	if err != nil {
		s.fail(w, err)
		return
	}
	opID, err := s.store.Apply(ctx, store.Plan{Operation: m.Operation, Shop: m.Shop, Inventory: m.Inventory})
	if err != nil {
		s.fail(w, err)
		return
	}
	m.Operation.ID = opID
	m.Operation.CreatedAt = time.Now().UTC()
	s.metrics.Operations.Inc(string(m.Operation.Type))
	s.log.InfoContext(ctx, "operation applied",
		"request_id", obs.RequestID(ctx),
		"type", string(m.Operation.Type),
		"shop_id", m.Operation.ShopID,
		"product_id", req.ProductID,
		"qty", req.Qty,
		"amount", m.Operation.Amount,
	)
	writeJSON(w, http.StatusOK, mutationResponse{Shop: *m.Shop, Inventory: m.Inventory, Operation: m.Operation})
}

func (s *Server) handleSale(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s.mu.Lock()
	defer s.mu.Unlock()

	shopID, err := pathID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_id", err.Error(), nil)
		return
	}
	var req struct {
		ProductID    int64  `json:"product_id"`
		Qty          int    `json:"qty"`
		Counterparty string `json:"counterparty"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error(), nil)
		return
	}
	shop, err := s.store.GetShop(ctx, shopID)
	if err != nil {
		s.fail(w, err)
		return
	}
	product, err := s.store.GetProduct(ctx, req.ProductID)
	if err != nil {
		s.fail(w, err)
		return
	}
	game, err := s.store.GetGame(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	inv, err := s.store.GetInventory(ctx, shopID, req.ProductID)
	if errors.Is(err, store.ErrNotFound) {
		inv = &domain.Inventory{ShopID: shopID, ProductID: req.ProductID}
	} else if err != nil {
		s.fail(w, err)
		return
	}
	counterparty := req.Counterparty
	if counterparty == "" {
		counterparty = "Покупатель"
	}
	m, err := engine.PlanSale(*shop, *inv, *product, req.Qty, game.Day, counterparty)
	if err != nil {
		s.fail(w, err)
		return
	}
	opID, err := s.store.Apply(ctx, store.Plan{Operation: m.Operation, Shop: m.Shop, Inventory: m.Inventory})
	if err != nil {
		s.fail(w, err)
		return
	}
	m.Operation.ID = opID
	m.Operation.CreatedAt = time.Now().UTC()
	s.metrics.Operations.Inc(string(m.Operation.Type))
	s.log.InfoContext(ctx, "operation applied",
		"request_id", obs.RequestID(ctx),
		"type", string(m.Operation.Type),
		"shop_id", m.Operation.ShopID,
		"product_id", req.ProductID,
		"qty", req.Qty,
		"amount", m.Operation.Amount,
	)
	writeJSON(w, http.StatusOK, mutationResponse{Shop: *m.Shop, Inventory: m.Inventory, Operation: m.Operation})
}

func (s *Server) handleWithdraw(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s.mu.Lock()
	defer s.mu.Unlock()

	shopID, err := pathID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_id", err.Error(), nil)
		return
	}
	var req struct {
		Amount int64 `json:"amount"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error(), nil)
		return
	}
	shop, err := s.store.GetShop(ctx, shopID)
	if err != nil {
		s.fail(w, err)
		return
	}
	game, err := s.store.GetGame(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	m, err := engine.PlanWithdrawal(*shop, *game, req.Amount, game.Day)
	if err != nil {
		s.fail(w, err)
		return
	}
	opID, err := s.store.Apply(ctx, store.Plan{Operation: m.Operation, Shop: m.Shop, Game: m.Game})
	if err != nil {
		s.fail(w, err)
		return
	}
	m.Operation.ID = opID
	m.Operation.CreatedAt = time.Now().UTC()
	s.metrics.Operations.Inc(string(m.Operation.Type))
	s.log.InfoContext(ctx, "operation applied",
		"request_id", obs.RequestID(ctx),
		"type", string(m.Operation.Type),
		"shop_id", m.Operation.ShopID,
		"amount", m.Operation.Amount,
	)
	writeJSON(w, http.StatusOK, mutationResponse{Shop: *m.Shop, Game: m.Game, Operation: m.Operation})
}

func (s *Server) handleOpenShop(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s.mu.Lock()
	defer s.mu.Unlock()

	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error(), nil)
		return
	}
	if req.Name == "" {
		req.Name = "Новый магазин"
	}
	game, err := s.store.GetGame(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	if game.Stage != domain.StageNetwork {
		writeErr(w, http.StatusBadRequest, "stage_locked", "открывать магазины можно только на этапе «Сеть»", nil)
		return
	}
	const setupCost int64 = 5000
	if game.PlayerMoney < setupCost {
		writeErr(w, http.StatusBadRequest, "insufficient_funds",
			"для открытия магазина нужно 5000 личных денег", map[string]any{"need": setupCost, "have": game.PlayerMoney})
		return
	}
	game.PlayerMoney -= setupCost
	shop := &domain.Shop{
		Name: req.Name, Kind: domain.KindStore, OpenedDay: game.Day,
		Money: setupCost, InitialMoney: setupCost,
	}
	if err := s.store.OpenShop(ctx, shop, game); err != nil {
		s.fail(w, err)
		return
	}
	s.metrics.Events.Inc("open_shop")
	s.log.InfoContext(ctx, "shop opened", "request_id", obs.RequestID(ctx),
		"shop_id", shop.ID, "name", shop.Name)
	writeJSON(w, http.StatusCreated, map[string]any{"shop": shop, "game": game})
}

// --- game progression ------------------------------------------------------

func (s *Server) handleAdvanceDay(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s.mu.Lock()
	defer s.mu.Unlock()

	req := struct {
		Days int   `json:"days"`
		Seed int64 `json:"seed"`
	}{Days: 1}
	if err := decodeOptionalJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error(), nil)
		return
	}
	if req.Days < 1 {
		writeErr(w, http.StatusBadRequest, "bad_request", "days должно быть >= 1", nil)
		return
	}
	if req.Days > 365 {
		writeErr(w, http.StatusBadRequest, "bad_request", "days должно быть <= 365", nil)
		return
	}
	var rng *rand.Rand
	if req.Seed != 0 {
		rng = rand.New(rand.NewSource(req.Seed)) //nolint:gosec // game simulation, crypto strength not needed
	} else {
		rng = rand.New(rand.NewSource(time.Now().UnixNano())) //nolint:gosec // game simulation, crypto strength not needed
	}
	customers, err := s.store.ListCustomers(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}

	events := make([]string, 0, 32)
	totalOps := 0
	for d := 0; d < req.Days; d++ {
		game, err := s.store.GetGame(ctx)
		if err != nil {
			s.fail(w, err)
			return
		}
		shops, err := s.store.ListShops(ctx)
		if err != nil {
			s.fail(w, err)
			return
		}
		soldAgg := make(map[int64]int, len(shops))
		wantAgg := make(map[int64]int, len(shops))
		for _, shop := range shops {
			res, plans, err := s.simulateShopDay(ctx, *game, shop, rng, customers)
			if err != nil {
				s.fail(w, err)
				return
			}
			if len(plans) > 0 {
				if err := s.store.ApplyAll(ctx, plans); err != nil {
					s.fail(w, err)
					return
				}
			}
			totalOps += len(res.Mutations)
			for id, q := range res.Sold {
				soldAgg[id] += q
			}
			for id, q := range res.Want {
				wantAgg[id] += q
			}
			for _, e := range res.Events {
				if len(events) < 200 {
					events = append(events, e)
				}
			}
		}

		// Demand adaptation happens once per day and per product across all shops.
		if err := s.adaptDemand(ctx, soldAgg, wantAgg, game.Day); err != nil {
			s.fail(w, err)
			return
		}

		game.Day++
		if err := s.store.UpdateGame(ctx, game); err != nil {
			s.fail(w, err)
			return
		}
	}
	final, err := s.store.GetGame(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.metrics.SimulatedDays.Add(uint64(req.Days))
	s.log.InfoContext(ctx, "simulation finished",
		"request_id", obs.RequestID(ctx),
		"days", req.Days,
		"operations", totalOps,
		"day", final.Day,
	)
	writeJSON(w, http.StatusOK, advanceDayResponse{
		Days: req.Days, Day: final.Day, Operations: totalOps, Events: events,
	})
}

func (s *Server) simulateShopDay(
	ctx context.Context,
	game domain.Game,
	shop domain.Shop,
	rng *rand.Rand,
	customers []string,
) (engine.DayResult, []store.Plan, error) {
	products, err := s.store.ListProducts(ctx)
	if err != nil {
		return engine.DayResult{}, nil, err
	}
	inv, err := s.store.ListInventory(ctx, shop.ID)
	if err != nil {
		return engine.DayResult{}, nil, err
	}
	stock := make(map[int64]int, len(inv))
	for _, i := range inv {
		stock[i.ProductID] = i.Qty
	}
	demands, err := s.store.ListDemandModels(ctx)
	if err != nil {
		return engine.DayResult{}, nil, err
	}
	demandMap := make(map[int64]domain.DemandModel, len(demands))
	for _, d := range demands {
		demandMap[d.ProductID] = d
	}
	rules, err := s.store.ListRules(ctx, shop.ID)
	if err != nil {
		return engine.DayResult{}, nil, err
	}
	res := engine.SimulateDay(engine.DayState{
		Game: game, Shop: shop, Products: products,
		Stock: stock, Demands: demandMap, Rules: rules, Customers: customers,
	}, rng)

	plans := make([]store.Plan, 0, len(res.Mutations)+1)
	for _, m := range res.Mutations {
		plans = append(plans, store.Plan{
			Operation: m.Operation, Shop: m.Shop, Inventory: m.Inventory, Game: m.Game, Rule: m.Rule,
		})
	}
	plans = append(plans, store.Plan{Shop: &res.Shop})
	return res, plans, nil
}

// adaptDemand persists one demand adaptation for the whole day.
func (s *Server) adaptDemand(ctx context.Context, sold, want map[int64]int, day int) error {
	demands, err := s.store.ListDemandModels(ctx)
	if err != nil {
		return err
	}
	demandMap := make(map[int64]domain.DemandModel, len(demands))
	for _, d := range demands {
		demandMap[d.ProductID] = d
	}
	updated, history := engine.AdaptDemand(demandMap, sold, want, day, domain.DefaultDemandAlpha)
	if len(updated) == 0 {
		return nil
	}
	plans := make([]store.Plan, 0, len(updated))
	for i := range updated {
		demand := updated[i]
		hist := history[i]
		plans = append(plans, store.Plan{Demand: &demand, DemandHistory: &hist})
	}
	return s.store.ApplyAll(ctx, plans)
}

func (s *Server) handleUpgrade(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s.mu.Lock()
	defer s.mu.Unlock()

	game, err := s.store.GetGame(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	shops, err := s.store.ListShops(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	var total int64
	for _, sh := range shops {
		total += sh.Money
	}
	newStage, ok := engine.EvaluateStage(game.Stage, total, game.Day)
	if !ok {
		next, hasNext := game.Stage.Next()
		if !hasNext {
			writeErr(w, http.StatusBadRequest, "max_stage", "предприятие уже на максимальном этапе", nil)
			return
		}
		needMoney, needDay, _ := domain.UpgradeRequirement(next)
		writeErr(w, http.StatusBadRequest, "not_ready", "условия перехода не выполнены", map[string]any{
			"next_stage": string(next), "need_money": needMoney, "have_money": total,
			"need_day": needDay, "day": game.Day,
		})
		return
	}
	game.Stage = newStage
	if err := s.store.UpdateGame(ctx, game); err != nil {
		s.fail(w, err)
		return
	}
	s.metrics.Events.Inc("upgrade")
	s.log.InfoContext(ctx, "stage upgraded", "request_id", obs.RequestID(ctx),
		"stage", string(newStage), "day", game.Day)
	writeJSON(w, http.StatusOK, map[string]any{"game": game, "stage_label": newStage.Label()})
}

// --- automation ------------------------------------------------------------

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	shopID, ok := queryInt64(r, "shop_id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad_request", "требуется параметр shop_id", nil)
		return
	}
	rules, err := s.store.ListRules(r.Context(), shopID)
	if err != nil {
		s.fail(w, err)
		return
	}
	if rules == nil {
		rules = []domain.AutomationRule{}
	}
	writeJSON(w, http.StatusOK, rules)
}

func (s *Server) handleCreateRule(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s.mu.Lock()
	defer s.mu.Unlock()

	var req struct {
		ShopID    int64 `json:"shop_id"`
		ProductID int64 `json:"product_id"`
		MinStock  int   `json:"min_stock"`
		OrderQty  int   `json:"order_qty"`
		Enabled   *bool `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error(), nil)
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	rule := &domain.AutomationRule{
		ShopID: req.ShopID, ProductID: req.ProductID,
		MinStock: req.MinStock, OrderQty: req.OrderQty, Enabled: enabled,
	}
	if err := rule.Validate(); err != nil {
		s.fail(w, err)
		return
	}
	// Referenced entities must exist, otherwise SQLite reports an opaque FK error.
	if _, err := s.store.GetShop(ctx, rule.ShopID); err != nil {
		s.fail(w, err)
		return
	}
	if _, err := s.store.GetProduct(ctx, rule.ProductID); err != nil {
		s.fail(w, err)
		return
	}
	id, err := s.store.InsertRule(ctx, rule)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.metrics.Events.Inc("rule_created")
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "rule": rule})
}

func (s *Server) handleUpdateRule(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s.mu.Lock()
	defer s.mu.Unlock()

	id, err := pathID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_id", err.Error(), nil)
		return
	}
	var req struct {
		ShopID    int64 `json:"shop_id"`
		ProductID int64 `json:"product_id"`
		MinStock  int   `json:"min_stock"`
		OrderQty  int   `json:"order_qty"`
		Enabled   bool  `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error(), nil)
		return
	}
	rule, err := s.store.GetRule(ctx, id)
	if err != nil {
		s.fail(w, err)
		return
	}
	rule.ShopID = req.ShopID
	rule.ProductID = req.ProductID
	rule.MinStock = req.MinStock
	rule.OrderQty = req.OrderQty
	rule.Enabled = req.Enabled
	if _, err := s.store.GetShop(ctx, rule.ShopID); err != nil {
		s.fail(w, err)
		return
	}
	if _, err := s.store.GetProduct(ctx, rule.ProductID); err != nil {
		s.fail(w, err)
		return
	}
	if err := s.store.UpdateRule(ctx, rule); err != nil {
		s.fail(w, err)
		return
	}
	s.metrics.Events.Inc("rule_updated")
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) handleDeleteRule(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s.mu.Lock()
	defer s.mu.Unlock()

	id, err := pathID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_id", err.Error(), nil)
		return
	}
	if _, err := s.store.GetRule(ctx, id); err != nil {
		s.fail(w, err)
		return
	}
	if err := s.store.DeleteRule(ctx, id); err != nil {
		s.fail(w, err)
		return
	}
	s.metrics.Events.Inc("rule_deleted")
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// --- adaptation ------------------------------------------------------------

func (s *Server) handleAdaptation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	models, err := s.store.ListDemandModels(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	products, err := s.store.ListProducts(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	names := make(map[int64]string, len(products))
	for _, p := range products {
		names[p.ID] = p.Name
	}
	items := make([]adaptationItem, 0, len(models))
	for _, d := range models {
		items = append(items, adaptationItem{
			ProductID: d.ProductID, Name: names[d.ProductID],
			BaseDemand: d.BaseDemand, Weight: d.Weight, UpdatedDay: d.UpdatedDay,
		})
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleAdaptationHistory(w http.ResponseWriter, r *http.Request) {
	productID, err := pathID(r, "productID")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_id", err.Error(), nil)
		return
	}
	history, err := s.store.ListDemandHistory(r.Context(), productID)
	if err != nil {
		s.fail(w, err)
		return
	}
	if history == nil {
		history = []domain.DemandHistoryEntry{}
	}
	writeJSON(w, http.StatusOK, history)
}

func (s *Server) handleResetAdaptation(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.store.ResetDemand(r.Context()); err != nil {
		s.fail(w, err)
		return
	}
	s.metrics.Events.Inc("adaptation_reset")
	writeJSON(w, http.StatusOK, map[string]bool{"reset": true})
}

// --- reports ---------------------------------------------------------------

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s.mu.Lock()
	defer s.mu.Unlock()

	shopID, ok := queryInt64(r, "shop_id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad_request", "требуется параметр shop_id", nil)
		return
	}
	shop, err := s.store.GetShop(ctx, shopID)
	if err != nil {
		s.fail(w, err)
		return
	}
	game, err := s.store.GetGame(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	ops, err := s.store.AllOperations(ctx, shopID)
	if err != nil {
		s.fail(w, err)
		return
	}
	from := queryInt(r, "from", 1)
	to := queryInt(r, "to", game.Day)

	resp := reportResponse{ShopID: shopID, From: from, To: to, ByType: map[string]int64{}}
	for _, op := range ops {
		if op.Day < from || op.Day > to {
			continue
		}
		resp.ByType[string(op.Type)] += op.Amount
		resp.Net += op.Amount
		switch op.Type {
		case domain.OpSale:
			resp.Sales += op.Amount
		case domain.OpSupply:
			resp.Supplies += op.Amount
		case domain.OpAutoOrder:
			resp.AutoOrders += op.Amount
		case domain.OpExpense:
			resp.Expenses += op.Amount
		case domain.OpWithdrawal:
			resp.Withdrawals += op.Amount
		}
	}
	resp.StartingMoney = shop.InitialMoney
	resp.CurrentMoney = shop.Money
	resp.ComputedMoney = engine.Reconcile(shop.InitialMoney, ops)
	resp.Reconciled = resp.ComputedMoney == shop.Money
	writeJSON(w, http.StatusOK, resp)
}
