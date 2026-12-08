package engine

import (
	"sort"

	"shopgame/internal/domain"
)

// ExpectedDemand is the number of units expected to sell on a day.
func ExpectedDemand(base, weight float64) float64 {
	if base <= 0 || weight <= 0 {
		return 0
	}
	return base * weight
}

// ClampWeight keeps the adaptive multiplier within sane bounds.
func ClampWeight(w float64) float64 {
	switch {
	case w < 0.2:
		return 0.2
	case w > 5:
		return 5
	default:
		return w
	}
}

// UpdateWeight applies exponential smoothing to the demand multiplier.
// weight' = weight*(1-alpha) + alpha*(sold/expected), clamped to [0.2, 5].
func UpdateWeight(weight, sold, expected, alpha float64) float64 {
	if expected <= 0 {
		return ClampWeight(weight)
	}
	if alpha <= 0 || alpha > 1 {
		alpha = domain.DefaultDemandAlpha
	}
	ratio := sold / expected
	return ClampWeight(weight*(1-alpha) + alpha*ratio)
}

// UpdateDemand returns the updated model and the history entry explaining the change.
func UpdateDemand(d domain.DemandModel, sold int, day int, alpha float64) (domain.DemandModel, domain.DemandHistoryEntry) {
	expected := ExpectedDemand(d.BaseDemand, d.Weight)
	newWeight := UpdateWeight(d.Weight, float64(sold), expected, alpha)
	updated := d
	updated.Weight = newWeight
	updated.UpdatedDay = day
	hist := domain.DemandHistoryEntry{
		ProductID:    d.ProductID,
		Day:          day,
		SoldQty:      sold,
		WeightBefore: d.Weight,
		WeightAfter:  newWeight,
	}
	return updated, hist
}

// AdaptDemand updates demand weights once per product for a whole game day.
//
// Sales and wanted quantities are aggregated across all shops, so a multi-shop
// game gets exactly one history row per product per day. Products whose demand
// exceeded available stock are skipped: an empty shelf must not look like
// falling demand.
func AdaptDemand(
	demands map[int64]domain.DemandModel,
	sold, want map[int64]int,
	day int,
	alpha float64,
) (updated []domain.DemandModel, history []domain.DemandHistoryEntry) {
	ids := make([]int64, 0, len(demands))
	for id := range demands {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	updated = make([]domain.DemandModel, 0, len(ids))
	history = make([]domain.DemandHistoryEntry, 0, len(ids))
	for _, id := range ids {
		d := demands[id]
		if want[id] > sold[id] {
			continue // capped by stock, not by demand
		}
		u, h := UpdateDemand(d, sold[id], day, alpha)
		updated = append(updated, u)
		history = append(history, h)
	}
	return updated, history
}
