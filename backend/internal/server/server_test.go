package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/procura/procura/backend/internal/platform/httpx"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func newTestRouter(db Pinger) http.Handler {
	return NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
}

func TestHealthz(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestRouter(fakeDB{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("X-Request-ID kosong")
	}
}

func TestReadyz(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"db up", nil, http.StatusOK},
		{"db down", errors.New("boom"), http.StatusServiceUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			newTestRouter(fakeDB{c.err}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
			if rec.Code != c.want {
				t.Fatalf("status = %d, want %d", rec.Code, c.want)
			}
		})
	}
}

func TestNotFoundUsesStandardError(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestRouter(fakeDB{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

// ---------- hardening ----------

func hardenedRouter(opts Options) http.Handler {
	ok := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }
	return NewRouterWith(opts, slog.New(slog.NewTextHandler(io.Discard, nil)), fakeDB{}, func(r chi.Router) {
		r.Post("/auth/login", ok)
		r.Post("/invitations/accept", ok)
		r.Post("/invitations", ok) // privat: bukan endpoint publik auth
		r.Get("/me", ok)
		r.Get("/deadline", func(w http.ResponseWriter, r *http.Request) {
			if _, has := r.Context().Deadline(); has {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
		})
	})
}

func call(h http.Handler, method, path, ip string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	req.RemoteAddr = ip + ":4000"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSecurityHeadersOnEveryResponse(t *testing.T) {
	h := hardenedRouter(Options{HSTS: true})
	for _, path := range []string{"/healthz", "/api/v1/me", "/tidak-ada"} {
		rec := call(h, "GET", path, "1.1.1.1")
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Cache-Control") != "no-store" ||
			rec.Header().Get("Strict-Transport-Security") == "" {
			t.Fatalf("%s tanpa header keamanan: %v", path, rec.Header())
		}
	}
}

func TestAuthEndpointsAreRateLimitedPerIP(t *testing.T) {
	h := hardenedRouter(Options{AuthLimiter: httpx.NewLimiter(60, 3)})
	for i := 0; i < 3; i++ {
		if rec := call(h, "POST", "/api/v1/auth/login", "9.9.9.9"); rec.Code != http.StatusNoContent {
			t.Fatalf("burst ke-%d: %d", i+1, rec.Code)
		}
	}
	rec := call(h, "POST", "/api/v1/auth/login", "9.9.9.9")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("login harus dibatasi: %d %v", rec.Code, rec.Header())
	}
	// endpoint publik lain berbagi bucket yang sama; IP lain tidak terpengaruh
	if rec := call(h, "POST", "/api/v1/invitations/accept", "9.9.9.9"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("accept harus berbagi batas: %d", rec.Code)
	}
	if rec := call(h, "POST", "/api/v1/auth/login", "8.8.8.8"); rec.Code != http.StatusNoContent {
		t.Fatalf("IP lain: %d", rec.Code)
	}
	// endpoint privat tidak terkena batas auth
	for i := 0; i < 10; i++ {
		if rec := call(h, "GET", "/api/v1/me", "9.9.9.9"); rec.Code != http.StatusNoContent {
			t.Fatalf("/me tidak boleh dibatasi batas auth: %d", rec.Code)
		}
		if rec := call(h, "POST", "/api/v1/invitations", "9.9.9.9"); rec.Code != http.StatusNoContent {
			t.Fatalf("/invitations (privat) tidak boleh dibatasi batas auth: %d", rec.Code)
		}
	}
	// health check tidak pernah dibatasi
	for i := 0; i < 10; i++ {
		if rec := call(h, "GET", "/healthz", "9.9.9.9"); rec.Code != http.StatusOK {
			t.Fatalf("healthz: %d", rec.Code)
		}
	}
}

func TestGlobalAPILimiterAndProxyAwareIP(t *testing.T) {
	h := hardenedRouter(Options{APILimiter: httpx.NewLimiter(60, 2), TrustedProxies: 1})
	send := func(xff string) int {
		req := httptest.NewRequest("GET", "/api/v1/me", nil)
		req.RemoteAddr = "10.0.0.1:1"
		req.Header.Set("X-Forwarded-For", xff)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	// klien yang memalsukan entri kiri tidak mendapatkan bucket baru
	for i, spoof := range []string{"1.2.3.4, 203.0.113.7", "5.6.7.8, 203.0.113.7"} {
		if send(spoof) != http.StatusNoContent {
			t.Fatalf("request %d seharusnya lolos", i+1)
		}
	}
	if got := send("9.9.9.9, 203.0.113.7"); got != http.StatusTooManyRequests {
		t.Fatalf("IP asli yang sama harus berbagi bucket walau entri kiri berganti: %d", got)
	}
	if got := send("203.0.113.99"); got != http.StatusNoContent {
		t.Fatalf("IP lain: %d", got)
	}
}

func TestRequestTimeoutAndCORS(t *testing.T) {
	h := hardenedRouter(Options{RequestTimeout: 5 * time.Second, CORSOrigins: []string{"https://app.procura.id"}})
	if rec := call(h, "GET", "/api/v1/deadline", "1.1.1.1"); rec.Code != http.StatusNoContent {
		t.Fatalf("context harus memiliki deadline: %d", rec.Code)
	}
	req := httptest.NewRequest("OPTIONS", "/api/v1/me", nil)
	req.Header.Set("Origin", "https://app.procura.id")
	req.Header.Set("Access-Control-Request-Method", "GET")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != "https://app.procura.id" {
		t.Fatalf("preflight: %d %v", rec.Code, rec.Header())
	}
	req = httptest.NewRequest("GET", "/api/v1/me", nil)
	req.Header.Set("Origin", "https://evil.test")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("origin asing tidak boleh mendapat ACAO")
	}
}
