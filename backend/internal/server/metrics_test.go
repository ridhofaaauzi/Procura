package server_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/procura/procura/backend/internal/server"
)

type okPinger struct{}

func (okPinger) Ping(context.Context) error { return nil }

func TestMetricsEndpointSecurityAndFormat(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	// 1. Tanpa MetricsToken -> /metrics tidak diekspos (404, secure-by-default).
	rNoMetrics := server.NewRouterWith(server.Options{}, log, okPinger{})
	rec := httptest.NewRecorder()
	rNoMetrics.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when MetricsToken empty, got %d", rec.Code)
	}

	// 2. Dengan MetricsToken -> wajib Bearer token cocok.
	r := server.NewRouterWith(server.Options{
		MetricsToken: "secret-metrics-token",
		MetricsProbe: func(context.Context) (server.DBMetrics, error) {
			return server.DBMetrics{
				OutboundEmailsPending: 3,
				OutboundEmailsFailed:  1,
				SubscriptionsPastDue:  2,
				InvoicesOpen:          4,
			}, nil
		},
	}, log, okPinger{})

	// Hit /healthz sekali agar ada data counter & histogram.
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))

	// Tanpa header Authorization -> 401.
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// Token salah -> 401.
	reqBad := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reqBad.Header.Set("Authorization", "Bearer wrong-token")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, reqBad)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 with wrong token, got %d", rec.Code)
	}

	// Token benar -> 200 dengan format Prometheus 0.0.4.
	reqOK := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reqOK.Header.Set("Authorization", "Bearer secret-metrics-token")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, reqOK)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid token, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/plain") {
		t.Fatalf("unexpected content-type: %q", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`procura_http_requests_total{method="GET",route="/healthz",status_class="2xx"} 1`,
		`procura_http_request_duration_seconds_count{method="GET",route="/healthz"} 1`,
		`procura_outbound_emails_pending 3`,
		`procura_outbound_emails_failed 1`,
		`procura_subscriptions_past_due 2`,
		`procura_invoices_open 4`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics output missing %q\nbody:\n%s", want, body)
		}
	}
}
