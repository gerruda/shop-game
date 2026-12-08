// Package engine holds the pure business rules of the shop game.
//
// It depends only on internal/domain, never on SQL or HTTP, so every rule can
// be unit-tested in isolation. The API layer loads state, calls engine planning
// functions and persists the resulting mutations through internal/store.
package engine

import "fmt"

// Stable error codes surfaced to the API.
const (
	CodeInsufficientFunds = "insufficient_funds"
	CodeInsufficientStock = "insufficient_stock"
	CodeInvalidQuantity   = "invalid_quantity"
	CodeInvalidAmount     = "invalid_amount"
)

// OpError is a business-rule error with a stable code and machine-readable details.
type OpError struct {
	Code    string
	Message string
	Details map[string]any
}

func (e *OpError) Error() string { return e.Message }

func newErr(code, format string, args ...any) *OpError {
	return &OpError{Code: code, Message: fmt.Sprintf(format, args...)}
}

func withDetails(e *OpError, details map[string]any) *OpError {
	e.Details = details
	return e
}
