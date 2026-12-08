package engine

import "shopgame/internal/domain"

// Reconcile computes the shop's money from a starting balance and a full ledger.
func Reconcile(startingMoney int64, ops []domain.Operation) int64 {
	money := startingMoney
	for _, op := range ops {
		money += op.Amount
	}
	return money
}

// ReconcileOK compares the computed and reported money, returning both.
func ReconcileOK(startingMoney, currentMoney int64, ops []domain.Operation) (bool, int64) {
	computed := Reconcile(startingMoney, ops)
	return computed == currentMoney, computed
}

// SumByType aggregates signed amounts per operation type.
func SumByType(ops []domain.Operation) map[domain.OperationType]int64 {
	out := make(map[domain.OperationType]int64)
	for _, op := range ops {
		out[op.Type] += op.Amount
	}
	return out
}
