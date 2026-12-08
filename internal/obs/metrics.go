// Package obs holds the observability primitives: JSON logging, request IDs
// and a dependency-free Prometheus metrics registry.
package obs

import (
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// CounterVec is a monotonically increasing counter with a fixed label set.
type CounterVec struct {
	name   string
	help   string
	labels []string
	mu     sync.Mutex
	vals   map[string]uint64
}

// NewCounterVec creates a counter with the given label names.
func NewCounterVec(name, help string, labels ...string) *CounterVec {
	return &CounterVec{name: name, help: help, labels: labels, vals: map[string]uint64{}}
}

// Inc adds one to the series identified by values.
func (c *CounterVec) Inc(values ...string) { c.Add(1, values...) }

// Add adds n to the series identified by values.
func (c *CounterVec) Add(n uint64, values ...string) {
	if n == 0 {
		return
	}
	c.mu.Lock()
	c.vals[seriesKey(values)] += n
	c.mu.Unlock()
}

// Value returns the current value of a series (used in tests).
func (c *CounterVec) Value(values ...string) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.vals[seriesKey(values)]
}

func (c *CounterVec) write(w io.Writer) {
	_, _ = fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s counter\n", c.name, c.help, c.name)
	c.mu.Lock()
	keys := sortedKeys(c.vals)
	for _, k := range keys {
		_, _ = fmt.Fprintf(w, "%s%s %d\n", c.name, renderLabels(c.labels, splitKey(k)), c.vals[k])
	}
	c.mu.Unlock()
}

// HistogramVec is a histogram with a fixed label set and explicit buckets.
type HistogramVec struct {
	name    string
	help    string
	labels  []string
	buckets []float64
	mu      sync.Mutex
	series  map[string]*histSeries
}

type histSeries struct {
	counts []uint64
	sum    float64
	count  uint64
}

// DefaultBuckets are latency buckets suitable for an HTTP API (seconds).
var DefaultBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

// NewHistogramVec creates a histogram with the default buckets.
func NewHistogramVec(name, help string, labels ...string) *HistogramVec {
	return &HistogramVec{
		name: name, help: help, labels: labels,
		buckets: append([]float64(nil), DefaultBuckets...),
		series:  map[string]*histSeries{},
	}
}

// Observe records one measurement in the series identified by values.
func (h *HistogramVec) Observe(v float64, values ...string) {
	if v < 0 {
		v = 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	key := seriesKey(values)
	s := h.series[key]
	if s == nil {
		s = &histSeries{counts: make([]uint64, len(h.buckets))}
		h.series[key] = s
	}
	for i, b := range h.buckets {
		if v <= b {
			s.counts[i]++
		}
	}
	s.sum += v
	s.count++
}

// Series returns the total observation count of a series (used in tests).
func (h *HistogramVec) Series(values ...string) (count uint64, sum float64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.series[seriesKey(values)]
	if s == nil {
		return 0, 0
	}
	return s.count, s.sum
}

func (h *HistogramVec) write(w io.Writer) {
	_, _ = fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s histogram\n", h.name, h.help, h.name)
	h.mu.Lock()
	keys := sortedKeys(h.series)
	for _, k := range keys {
		s := h.series[k]
		values := splitKey(k)
		for i, b := range h.buckets {
			_, _ = fmt.Fprintf(w, "%s_bucket%s %d\n", h.name,
				renderLabels(h.labels, values, "le", formatFloat(b)), s.counts[i])
		}
		_, _ = fmt.Fprintf(w, "%s_bucket%s %d\n", h.name,
			renderLabels(h.labels, values, "le", "+Inf"), s.count)
		_, _ = fmt.Fprintf(w, "%s_sum%s %g\n", h.name, renderLabels(h.labels, values), s.sum)
		_, _ = fmt.Fprintf(w, "%s_count%s %d\n", h.name, renderLabels(h.labels, values), s.count)
	}
	h.mu.Unlock()
}

// Registry renders all registered metrics in the Prometheus text format.
type Registry struct {
	counters   []*CounterVec
	histograms []*HistogramVec
}

// Render writes all metrics in the Prometheus text exposition format.
func (r *Registry) Render(w io.Writer) {
	for _, c := range r.counters {
		c.write(w)
	}
	for _, h := range r.histograms {
		h.write(w)
	}
}

// Metrics bundles the game's counters and histograms.
type Metrics struct {
	Registry      *Registry
	HTTPRequests  *CounterVec
	HTTPDuration  *HistogramVec
	Operations    *CounterVec
	Errors        *CounterVec
	SimulatedDays *CounterVec
	Events        *CounterVec
}

// NewMetrics creates the default metric set.
func NewMetrics() *Metrics {
	m := &Metrics{
		HTTPRequests: NewCounterVec("shop_http_requests_total",
			"HTTP requests by method, route and status code", "method", "route", "status"),
		HTTPDuration: NewHistogramVec("shop_http_request_duration_seconds",
			"HTTP request latency in seconds", "method", "route"),
		Operations: NewCounterVec("shop_operations_total",
			"Business operations by type", "type"),
		Errors: NewCounterVec("shop_errors_total",
			"Business errors by code", "code"),
		SimulatedDays: NewCounterVec("shop_simulated_days_total",
			"Simulated game days"),
		Events: NewCounterVec("shop_events_total",
			"Business events by kind", "event"),
	}
	m.Registry = &Registry{
		counters:   []*CounterVec{m.HTTPRequests, m.Operations, m.Errors, m.SimulatedDays, m.Events},
		histograms: []*HistogramVec{m.HTTPDuration},
	}
	return m
}

// Handler serves /metrics in the Prometheus text format.
func (m *Metrics) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		m.Registry.Render(w)
	})
}

// --- helpers ---------------------------------------------------------------

func seriesKey(values []string) string { return strings.Join(values, "\x00") }

func splitKey(key string) []string {
	if key == "" {
		return nil
	}
	return strings.Split(key, "\x00")
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func renderLabels(names, values []string, extra ...string) string {
	type pair struct{ name, value string }
	pairs := make([]pair, 0, len(names)+len(extra)/2)
	for i, n := range names {
		v := ""
		if i < len(values) {
			v = values[i]
		}
		pairs = append(pairs, pair{n, v})
	}
	for i := 0; i+1 < len(extra); i += 2 {
		pairs = append(pairs, pair{extra[i], extra[i+1]})
	}
	if len(pairs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteByte('{')
	for i, p := range pairs {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(p.name)
		b.WriteString("=\"")
		b.WriteString(escapeLabel(p.value))
		b.WriteByte('"')
	}
	b.WriteByte('}')
	return b.String()
}

func escapeLabel(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return s
}

func formatFloat(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }
