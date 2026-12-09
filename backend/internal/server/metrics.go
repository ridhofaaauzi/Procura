package server

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net/http"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
)

// DBMetrics merangkum metrik operasional antrean & billing untuk observability produksi.
type DBMetrics struct {
	OutboundEmailsPending int64
	OutboundEmailsFailed  int64
	SubscriptionsPastDue  int64
	InvoicesOpen          int64
}

// MetricsProbe mengambil metrik operasional dari database dengan timeout singkat.
type MetricsProbe func(ctx context.Context) (DBMetrics, error)

var latencyBuckets = []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5}

type reqKey struct {
	method      string
	route       string
	statusClass string
}

type routeKey struct {
	method string
	route  string
}

type histData struct {
	buckets []uint64 // len(latencyBuckets) + 1 (+Inf)
	sum     float64
	count   uint64
}

type metricsCollector struct {
	startedAt time.Time
	inFlight  atomic.Int64

	mu       sync.Mutex
	requests map[reqKey]uint64
	latency  map[routeKey]*histData
}

func newMetricsCollector() *metricsCollector {
	return &metricsCollector{
		startedAt: time.Now(),
		requests:  make(map[reqKey]uint64),
		latency:   make(map[routeKey]*histData),
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func (m *metricsCollector) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}
		m.inFlight.Add(1)
		start := time.Now()
		sr := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			m.inFlight.Add(-1)
			dur := time.Since(start).Seconds()
			route := "unmatched"
			if rctx := chi.RouteContext(r.Context()); rctx != nil {
				if pat := rctx.RoutePattern(); pat != "" {
					route = pat
				}
			}
			m.observe(r.Method, route, sr.status, dur)
		}()
		next.ServeHTTP(sr, r)
	})
}

func (m *metricsCollector) observe(method, route string, status int, durSec float64) {
	sc := fmt.Sprintf("%dxx", status/100)
	rk := reqKey{method: method, route: route, statusClass: sc}
	lk := routeKey{method: method, route: route}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.requests[rk]++
	h, ok := m.latency[lk]
	if !ok {
		h = &histData{buckets: make([]uint64, len(latencyBuckets)+1)}
		m.latency[lk] = h
	}
	for i, bound := range latencyBuckets {
		if durSec <= bound {
			h.buckets[i]++
		}
	}
	h.buckets[len(latencyBuckets)]++ // +Inf
	h.sum += durSec
	h.count++
}

func (m *metricsCollector) handler(token string, probe MetricsProbe) http.HandlerFunc {
	expected := []byte("Bearer " + token)
	return func(w http.ResponseWriter, r *http.Request) {
		authz := []byte(r.Header.Get("Authorization"))
		if len(authz) != len(expected) || subtle.ConstantTimeCompare(authz, expected) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		var b strings.Builder
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)

		b.WriteString("# HELP procura_process_uptime_seconds Process uptime in seconds.\n")
		b.WriteString("# TYPE procura_process_uptime_seconds gauge\n")
		fmt.Fprintf(&b, "procura_process_uptime_seconds %.3f\n", time.Since(m.startedAt).Seconds())

		b.WriteString("# HELP procura_go_goroutines Number of active goroutines.\n")
		b.WriteString("# TYPE procura_go_goroutines gauge\n")
		fmt.Fprintf(&b, "procura_go_goroutines %d\n", runtime.NumGoroutine())

		b.WriteString("# HELP procura_go_mem_alloc_bytes Current heap allocation in bytes.\n")
		b.WriteString("# TYPE procura_go_mem_alloc_bytes gauge\n")
		fmt.Fprintf(&b, "procura_go_mem_alloc_bytes %d\n", ms.Alloc)

		b.WriteString("# HELP procura_http_requests_in_flight Current in-flight HTTP requests.\n")
		b.WriteString("# TYPE procura_http_requests_in_flight gauge\n")
		fmt.Fprintf(&b, "procura_http_requests_in_flight %d\n", m.inFlight.Load())

		m.mu.Lock()
		reqKeys := make([]reqKey, 0, len(m.requests))
		for k := range m.requests {
			reqKeys = append(reqKeys, k)
		}
		sort.Slice(reqKeys, func(i, j int) bool {
			if reqKeys[i].route != reqKeys[j].route {
				return reqKeys[i].route < reqKeys[j].route
			}
			if reqKeys[i].method != reqKeys[j].method {
				return reqKeys[i].method < reqKeys[j].method
			}
			return reqKeys[i].statusClass < reqKeys[j].statusClass
		})

		b.WriteString("# HELP procura_http_requests_total Total HTTP requests handled.\n")
		b.WriteString("# TYPE procura_http_requests_total counter\n")
		for _, k := range reqKeys {
			fmt.Fprintf(&b, "procura_http_requests_total{method=%q,route=%q,status_class=%q} %d\n",
				k.method, k.route, k.statusClass, m.requests[k])
		}

		latKeys := make([]routeKey, 0, len(m.latency))
		for k := range m.latency {
			latKeys = append(latKeys, k)
		}
		sort.Slice(latKeys, func(i, j int) bool {
			if latKeys[i].route != latKeys[j].route {
				return latKeys[i].route < latKeys[j].route
			}
			return latKeys[i].method < latKeys[j].method
		})

		b.WriteString("# HELP procura_http_request_duration_seconds HTTP request latency histogram.\n")
		b.WriteString("# TYPE procura_http_request_duration_seconds histogram\n")
		for _, k := range latKeys {
			h := m.latency[k]
			for i, bound := range latencyBuckets {
				fmt.Fprintf(&b, "procura_http_request_duration_seconds_bucket{method=%q,route=%q,le=%q} %d\n",
					k.method, k.route, strconv.FormatFloat(bound, 'f', -1, 64), h.buckets[i])
			}
			fmt.Fprintf(&b, "procura_http_request_duration_seconds_bucket{method=%q,route=%q,le=\"+Inf\"} %d\n",
				k.method, k.route, h.buckets[len(latencyBuckets)])
			fmt.Fprintf(&b, "procura_http_request_duration_seconds_sum{method=%q,route=%q} %.6f\n",
				k.method, k.route, h.sum)
			fmt.Fprintf(&b, "procura_http_request_duration_seconds_count{method=%q,route=%q} %d\n",
				k.method, k.route, h.count)
		}
		m.mu.Unlock()

		if probe != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			dm, err := probe(ctx)
			cancel()
			if err == nil {
				b.WriteString("# HELP procura_outbound_emails_pending Pending outbound emails in queue.\n")
				b.WriteString("# TYPE procura_outbound_emails_pending gauge\n")
				fmt.Fprintf(&b, "procura_outbound_emails_pending %d\n", dm.OutboundEmailsPending)

				b.WriteString("# HELP procura_outbound_emails_failed Failed outbound emails in queue.\n")
				b.WriteString("# TYPE procura_outbound_emails_failed gauge\n")
				fmt.Fprintf(&b, "procura_outbound_emails_failed %d\n", dm.OutboundEmailsFailed)

				b.WriteString("# HELP procura_subscriptions_past_due Organizations with past_due subscription status.\n")
				b.WriteString("# TYPE procura_subscriptions_past_due gauge\n")
				fmt.Fprintf(&b, "procura_subscriptions_past_due %d\n", dm.SubscriptionsPastDue)

				b.WriteString("# HELP procura_invoices_open Open subscription invoices awaiting payment.\n")
				b.WriteString("# TYPE procura_invoices_open gauge\n")
				fmt.Fprintf(&b, "procura_invoices_open %d\n", dm.InvoicesOpen)
			}
		}

		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(b.String()))
	}
}
