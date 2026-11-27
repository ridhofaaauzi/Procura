// Package server merakit router HTTP. Modul domain (identity, procurement, dst.)
// mendaftarkan route-nya di sini seiring tahap implementasi.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/platform/httpx"
)

// Pinger dipenuhi oleh *pgxpool.Pool.
type Pinger interface {
	Ping(ctx context.Context) error
}

// mounts mendaftarkan route modul pada /api/v1.
func NewRouter(log *slog.Logger, db Pinger, mounts ...func(chi.Router)) http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.RequestID, audit.Middleware, httpx.Recover(log), httpx.Logging(log))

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

	r.Route("/api/v1", func(api chi.Router) {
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
