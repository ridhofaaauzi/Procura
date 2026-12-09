// Package server merakit router HTTP. Modul domain (identity, procurement, dst.)
// mendaftarkan route-nya di sini seiring tahap implementasi.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/platform/httpx"
)

// Pinger dipenuhi oleh *pgxpool.Pool.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Options mengatur lapisan pengaman HTTP. Nilai nol = fitur nonaktif (dipakai tes dan NewRouter).
type Options struct {
	HSTS           bool           // kirim Strict-Transport-Security (staging/produksi di belakang HTTPS)
	RequestTimeout time.Duration  // batas waktu context per request
	CORSOrigins    []string       // origin tepercaya; kosong = CORS nonaktif
	TrustedProxies int            // jumlah reverse proxy tepercaya di depan aplikasi (untuk IP klien)
	APILimiter     *httpx.Limiter // pembatas per IP untuk seluruh /api/v1
	AuthLimiter    *httpx.Limiter // pembatas per IP, lebih ketat, untuk endpoint publik autentikasi
	MetricsToken   string         // bearer token untuk GET /metrics (kosong = endpoint /metrics dinonaktifkan)
	MetricsProbe   MetricsProbe   // opsional: ambil metrik antrean DB untuk /metrics
}

// NewRouter membuat router tanpa pembatasan tambahan; lihat NewRouterWith untuk konfigurasi produksi.
func NewRouter(log *slog.Logger, db Pinger, mounts ...func(chi.Router)) http.Handler {
	return NewRouterWith(Options{}, log, db, mounts...)
}

// isStrictRateLimitPath: endpoint sensitif (autentikasi publik & mutasi billing/checkout) yang memakai batas laju lebih ketat.
func isStrictRateLimitPath(r *http.Request) bool {
	p := r.URL.Path
	return strings.HasPrefix(p, "/api/v1/auth/") ||
		p == "/api/v1/invitations/accept" ||
		p == "/api/v1/admin/auth/login" ||
		p == "/api/v1/billing/checkout" ||
		p == "/api/v1/billing/cancel"
}

// mounts mendaftarkan route modul pada /api/v1.
func NewRouterWith(opts Options, log *slog.Logger, db Pinger, mounts ...func(chi.Router)) http.Handler {
	r := chi.NewRouter()
	metrics := newMetricsCollector()
	// Urutan: IP klien dulu (dipakai audit dan pembatas), lalu id request, header, CORS, audit, recover, log, metrics, timeout.
	r.Use(httpx.RealIP(opts.TrustedProxies), httpx.RequestID, httpx.SecurityHeaders(opts.HSTS), httpx.CORS(opts.CORSOrigins),
		audit.Middleware, httpx.Recover(log), httpx.Logging(log), metrics.middleware, httpx.Timeout(opts.RequestTimeout))

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			httpx.Error(w, r, http.StatusServiceUnavailable, "db_unavailable", "database tidak tersedia")
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	if opts.MetricsToken != "" {
		r.Get("/metrics", metrics.handler(opts.MetricsToken, opts.MetricsProbe))
	}

	r.Route("/api/v1", func(api chi.Router) {
		api.Use(httpx.RateLimit(opts.APILimiter, nil), httpx.RateLimit(opts.AuthLimiter, isStrictRateLimitPath))
		// Semua route privat wajib melewati middleware authn + tenant context (NFR-01, NFR-02).
		for _, m := range mounts {
			m(api)
		}
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "resource tidak ditemukan")
	})
	return r
}
