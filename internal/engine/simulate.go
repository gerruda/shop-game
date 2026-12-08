package engine

import (
	"fmt"
	"math"
	"math/rand"
	"sort"

	"shopgame/internal/domain"
)

// DayState is the in-memory snapshot required to simulate one game day.
type DayState struct {
	Game      domain.Game
	Shop      domain.Shop
	Products  []domain.Product
	Stock     map[int64]int
	Demands   map[int64]domain.DemandModel
	Rules     []domain.AutomationRule
	Customers []string
}

// DayResult is the outcome of one simulated day.
type DayResult struct {
	Mutations []Mutation
	Game      domain.Game
	Shop      domain.Shop
	Stock     map[int64]int
	Demands   []domain.DemandModel
	History   []domain.DemandHistoryEntry
	Rules     []domain.AutomationRule
	Events    []string
}

// SimulateDay advances one day: customer sales, auto-orders, rent and demand adaptation.
func SimulateDay(st DayState, rng *rand.Rand) DayResult {
	res := DayResult{
		Game:  st.Game,
		Shop:  st.Shop,
		Stock: cloneIntMap(st.Stock),
		Rules: append([]domain.AutomationRule(nil), st.Rules...),
	}
	products := append([]domain.Product(nil), st.Products...)
	sort.Slice(products, func(i, j int) bool { return products[i].ID < products[j].ID })

	sold := make(map[int64]int, len(products))
	// constrained marks products whose sales were capped by available stock.
	// Such days must not lower the demand weight: the customer wanted more.
	constrained := make(map[int64]bool, len(products))

	// 1. Customer sales driven by adaptive demand.
	for _, p := range products {
		d, ok := st.Demands[p.ID]
		if !ok {
			continue
		}
		want := drawDemand(ExpectedDemand(d.BaseDemand, d.Weight), rng)
		stock := res.Stock[p.ID]
		if want > stock {
			constrained[p.ID] = true
		}
		qty := minInt(want, stock)
		if qty <= 0 {
			continue
		}
		m, err := PlanSale(res.Shop, domain.Inventory{
			ShopID: st.Shop.ID, ProductID: p.ID, Qty: stock,
		}, p, qty, st.Game.Day, randomCustomer(rng, st.Customers))
		if err != nil {
			res.Events = append(res.Events, fmt.Sprintf("продажа «%s» не выполнена: %s", p.Name, err.Error()))
			continue
		}
		res.Mutations = append(res.Mutations, m)
		res.Shop = *m.Shop
		res.Stock[p.ID] = m.Inventory.Qty
		sold[p.ID] += qty
	}

	// 2. Automation rules: reorder when stock is below the threshold.
	for i := range res.Rules {
		r := &res.Rules[i]
		if !r.Enabled {
			continue
		}
		p, ok := findProduct(products, r.ProductID)
		if !ok {
			continue
		}
		if res.Stock[r.ProductID] >= r.MinStock {
			continue
		}
		m, err := PlanAutoOrder(res.Shop, domain.Inventory{
			ShopID: st.Shop.ID, ProductID: p.ID, Qty: res.Stock[p.ID],
		}, p, r.OrderQty, st.Game.Day)
		if err != nil {
			res.Events = append(res.Events, fmt.Sprintf("автозаказ «%s» пропущен: %s", p.Name, err.Error()))
			continue
		}
		triggeredDay := st.Game.Day
		r.LastTriggeredDay = &triggeredDay
		m.Rule = r
		res.Mutations = append(res.Mutations, m)
		res.Shop = *m.Shop
		res.Stock[p.ID] = m.Inventory.Qty
		res.Events = append(res.Events, fmt.Sprintf("автозаказ «%s»: +%d %s, −%d",
			p.Name, r.OrderQty, p.Unit, -m.Operation.Amount))
	}

	// 3. Daily rent grows with the stage.
	if rent := StageRent(st.Game.Stage); rent > 0 {
		m, err := PlanExpense(res.Shop, rent, st.Game.Day, "аренда")
		if err != nil {
			res.Events = append(res.Events, fmt.Sprintf("аренда не списана: %s", err.Error()))
		} else {
			res.Mutations = append(res.Mutations, m)
			res.Shop = *m.Shop
			res.Events = append(res.Events, fmt.Sprintf("аренда −%d", rent))
		}
	}

	// 4. Demand adaptation based on how the day actually sold. Days capped by
	// stock are skipped so an empty shelf never looks like falling demand.
	for _, p := range products {
		d, ok := st.Demands[p.ID]
		if !ok {
			continue
		}
		if constrained[p.ID] {
			continue
		}
		updated, hist := UpdateDemand(d, sold[p.ID], st.Game.Day, domain.DefaultDemandAlpha)
		res.Demands = append(res.Demands, updated)
		res.History = append(res.History, hist)
	}

	res.Game.Day = st.Game.Day + 1
	return res
}

// SimulateDays runs several days in a row, carrying state forward.
func SimulateDays(st DayState, days int, rng *rand.Rand) []DayResult {
	if days <= 0 {
		days = 1
	}
	out := make([]DayResult, 0, days)
	cur := st
	for i := 0; i < days; i++ {
		r := SimulateDay(cur, rng)
		out = append(out, r)
		cur = DayState{
			Game:      r.Game,
			Shop:      r.Shop,
			Products:  cur.Products,
			Stock:     r.Stock,
			Demands:   mergeDemands(cur.Demands, r.Demands),
			Rules:     r.Rules,
			Customers: cur.Customers,
		}
	}
	return out
}

func mergeDemands(base map[int64]domain.DemandModel, updated []domain.DemandModel) map[int64]domain.DemandModel {
	out := cloneDemandMap(base)
	for _, d := range updated {
		out[d.ProductID] = d
	}
	return out
}

func cloneDemandMap(in map[int64]domain.DemandModel) map[int64]domain.DemandModel {
	out := make(map[int64]domain.DemandModel, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cloneIntMap(in map[int64]int) map[int64]int {
	out := make(map[int64]int, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func findProduct(products []domain.Product, id int64) (domain.Product, bool) {
	for _, p := range products {
		if p.ID == id {
			return p, true
		}
	}
	return domain.Product{}, false
}

// drawDemand produces a jittered demand in roughly [0.5x, 1.5x] of expected.
func drawDemand(expected float64, rng *rand.Rand) int {
	if expected <= 0 {
		return 0
	}
	base := int(math.Round(expected))
	if base < 1 {
		base = 1
	}
	lo := base / 2
	hi := base + base/2
	if hi < lo {
		hi = lo
	}
	return lo + rng.Intn(hi-lo+1)
}

func randomCustomer(rng *rand.Rand, names []string) string {
	if len(names) == 0 {
		return "Покупатель"
	}
	return names[rng.Intn(len(names))]
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
