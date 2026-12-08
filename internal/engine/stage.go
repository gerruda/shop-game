package engine

import "shopgame/internal/domain"

// EvaluateStage returns the new stage and whether a transition happened.
// stall -> store requires enough shop money; store -> network also needs days.
func EvaluateStage(current domain.Stage, shopMoney int64, day int) (domain.Stage, bool) {
	next, ok := current.Next()
	if !ok {
		return current, false
	}
	needMoney, minDay, ok := domain.UpgradeRequirement(next)
	if !ok {
		return current, false
	}
	if shopMoney >= needMoney && day >= minDay {
		return next, true
	}
	return current, false
}

// StageRent is the daily rent paid at each stage.
func StageRent(stage domain.Stage) int64 {
	switch stage {
	case domain.StageStore:
		return 300
	case domain.StageNetwork:
		return 800
	default:
		return 0
	}
}
