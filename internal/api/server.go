// Package api exposes the shop game over REST.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"shopgame/internal/domain"
	"shopgame/internal/engine"
	"shopgame/internal/store"
)

// Server wires HTTP routes to the store and engine.
//
// mu serialises read-compute-write mutations (supply, sale, withdrawal,
// simulation...). SQLite allows a single writer, and without the lock two
// concurrent requests could read the same money and produce a broken ledger.
type Server struct {
	store *store.Store
	log   *slog.Logger
	mu    sync.Mutex
}

// New builds the HTTP handler for the game. When logger is nil the default is used.
func New(st *store.Store, logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{store: st, log: logger}
	return s.withLogging(s.routes())
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)

	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/products", s.handleProducts)

	mux.HandleFunc("GET /api/shops/{id}/inventory", s.handleInventory)
	mux.HandleFunc("GET /api/shops/{id}/operations", s.handleOperations)
	mux.HandleFunc("POST /api/shops/{id}/supply", s.handleSupply)
	mux.HandleFunc("POST /api/shops/{id}/sale", s.handleSale)
	mux.HandleFunc("POST /api/shops/{id}/withdraw", s.handleWithdraw)
	mux.HandleFunc("POST /api/shops", s.handleOpenShop)

	mux.HandleFunc("POST /api/game/advance-day", s.handleAdvanceDay)
	mux.HandleFunc("POST /api/game/upgrade", s.handleUpgrade)

	mux.HandleFunc("GET /api/automation-rules", s.handleListRules)
	mux.HandleFunc("POST /api/automation-rules", s.handleCreateRule)
	mux.HandleFunc("PUT /api/automation-rules/{id}", s.handleUpdateRule)
	mux.HandleFunc("DELETE /api/automation-rules/{id}", s.handleDeleteRule)

	mux.HandleFunc("GET /api/adaptation", s.handleAdaptation)
	mux.HandleFunc("GET /api/adaptation/{productID}/history", s.handleAdaptationHistory)
	mux.HandleFunc("POST /api/adaptation/reset", s.handleResetAdaptation)

	mux.HandleFunc("GET /api/reports/period", s.handleReport)
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- helpers ---------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type apiError struct {
	Code    string `json:"error"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

func writeErr(w http.ResponseWriter, status int, code, message string, details any) {
	writeJSON(w, status, apiError{Code: code, Message: message, Details: details})
}

// fail maps domain/store errors to HTTP responses.
func (s *Server) fail(w http.ResponseWriter, err error) {
	var opErr *engine.OpError
	if errors.As(err, &opErr) {
		writeErr(w, http.StatusBadRequest, opErr.Code, opErr.Message, opErr.Details)
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not_found", "объект не найден", nil)
		return
	}
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		writeErr(w, http.StatusBadRequest, "validation", ve.Error(), nil)
		return
	}
	s.log.Error("request failed", "err", err)
	writeErr(w, http.StatusInternalServerError, "internal", "внутренняя ошибка сервера", nil)
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("некорректный JSON: %w", err)
	}
	return nil
}

// decodeOptionalJSON accepts an empty body (defaults stay as declared).
func decodeOptionalJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return fmt.Errorf("некорректный JSON: %w", err)
	}
	return nil
}

func pathID(r *http.Request, name string) (int64, error) {
	raw := r.PathValue(name)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("некорректный идентификатор %q", name)
	}
	return id, nil
}

func queryInt(r *http.Request, name string, def int) int {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return v
}

func queryInt64(r *http.Request, name string) (int64, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return 0, false
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func (s *Server) withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.log.Debug("http request",
			"method", r.Method, "path", r.URL.Path,
			"status", rec.status, "duration", time.Since(start).String())
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}
