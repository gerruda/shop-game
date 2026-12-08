package obs

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCounterVecRender(t *testing.T) {
	c := NewCounterVec("test_total", "help text", "type")
	c.Inc("sale")
	c.Inc("sale")
	c.Add(3, "supply")

	var buf bytes.Buffer
	(&Registry{counters: []*CounterVec{c}}).Render(&buf)
	out := buf.String()

	for _, want := range []string{
		"# HELP test_total help text",
		"# TYPE test_total counter",
		`test_total{type="sale"} 2`,
		`test_total{type="supply"} 3`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if got := c.Value("sale"); got != 2 {
		t.Errorf("Value(sale) = %d, want 2", got)
	}
}

func TestHistogramRender(t *testing.T) {
	h := NewHistogramVec("lat_seconds", "latency", "route")
	h.Observe(0.01, "/x")
	h.Observe(0.4, "/x")

	var buf bytes.Buffer
	(&Registry{histograms: []*HistogramVec{h}}).Render(&buf)
	out := buf.String()

	for _, want := range []string{
		"# TYPE lat_seconds histogram",
		`lat_seconds_bucket{route="/x",le="0.005"} 0`,
		`lat_seconds_bucket{route="/x",le="0.5"} 2`,
		`lat_seconds_bucket{route="/x",le="+Inf"} 2`,
		`lat_seconds_count{route="/x"} 2`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	count, _ := h.Series("/x")
	if count != 2 {
		t.Errorf("Series count = %d, want 2", count)
	}
}

func TestMiddlewareSetsRequestIDAndMetrics(t *testing.T) {
	metrics := NewMetrics()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := Middleware(logger, metrics, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Header().Get("X-Request-ID") == "" {
		t.Error("X-Request-ID header is missing")
	}
	if got := metrics.HTTPRequests.Value(http.MethodGet, "unmatched", "201"); got != 1 {
		t.Errorf("HTTPRequests = %d, want 1", got)
	}
	count, _ := metrics.HTTPDuration.Series(http.MethodGet, "unmatched")
	if count != 1 {
		t.Errorf("HTTPDuration count = %d, want 1", count)
	}
}

func TestRequestIDHelpers(t *testing.T) {
	if RequestID(context.Background()) != "" {
		t.Error("empty context should have no request id")
	}
	ctx := WithRequestID(context.Background(), "abc")
	if got := RequestID(ctx); got != "abc" {
		t.Errorf("RequestID = %q, want abc", got)
	}
	first, second := NewRequestID(), NewRequestID()
	if first == second {
		t.Error("request ids should differ")
	}
}
