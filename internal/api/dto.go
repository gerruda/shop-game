package api

import "shopgame/internal/domain"

type stateResponse struct {
	Game       domain.Game      `json:"game"`
	Shops      []domain.Shop    `json:"shops"`
	Products   []domain.Product `json:"products"`
	StageLabel string           `json:"stage_label"`
	Upgrade    *upgradeInfo     `json:"upgrade,omitempty"`
}

type upgradeInfo struct {
	NextStage string `json:"next_stage"`
	NextLabel string `json:"next_label"`
	NeedMoney int64  `json:"need_money"`
	HaveMoney int64  `json:"have_money"`
	NeedDay   int    `json:"need_day"`
	Day       int    `json:"day"`
	Can       bool   `json:"can"`
}

type inventoryItem struct {
	ProductID int64  `json:"product_id"`
	Name      string `json:"name"`
	Unit      string `json:"unit"`
	Qty       int    `json:"qty"`
	BuyPrice  int64  `json:"buy_price"`
	SellPrice int64  `json:"sell_price"`
}

type operationsResponse struct {
	Items []domain.Operation `json:"items"`
	Total int                `json:"total"`
	Page  int                `json:"page"`
	Limit int                `json:"limit"`
}

type mutationResponse struct {
	Shop      domain.Shop       `json:"shop"`
	Inventory *domain.Inventory `json:"inventory,omitempty"`
	Game      *domain.Game      `json:"game,omitempty"`
	Operation domain.Operation  `json:"operation"`
}

type advanceDayResponse struct {
	Days       int      `json:"days"`
	Day        int      `json:"day"`
	Operations int      `json:"operations"`
	Events     []string `json:"events"`
}

type adaptationItem struct {
	ProductID  int64   `json:"product_id"`
	Name       string  `json:"name"`
	BaseDemand float64 `json:"base_demand"`
	Weight     float64 `json:"weight"`
	UpdatedDay int     `json:"updated_day"`
}

type reportResponse struct {
	ShopID        int64            `json:"shop_id"`
	From          int              `json:"from"`
	To            int              `json:"to"`
	Sales         int64            `json:"sales"`
	Supplies      int64            `json:"supplies"`
	AutoOrders    int64            `json:"auto_orders"`
	Expenses      int64            `json:"expenses"`
	Withdrawals   int64            `json:"withdrawals"`
	Net           int64            `json:"net"`
	StartingMoney int64            `json:"starting_money"`
	CurrentMoney  int64            `json:"current_money"`
	ComputedMoney int64            `json:"computed_money"`
	Reconciled    bool             `json:"reconciled"`
	ByType        map[string]int64 `json:"by_type"`
}
