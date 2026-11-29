package httpx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestInternalMapsErrors(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cases := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"unknown", errors.New("rahasia: password=abc"), 500, "internal_error"},
		{"deadline", fmt.Errorf("query: %w", context.DeadlineExceeded), 503, "timeout"},
		{"statement_timeout", fmt.Errorf("x: %w", &pgconn.PgError{Code: "57014"}), 503, "timeout"},
		{"lock_timeout", &pgconn.PgError{Code: "55P03"}, 503, "timeout"},
		{"canceled", context.Canceled, 503, "canceled"},
		{"other_pg", &pgconn.PgError{Code: "23505"}, 500, "internal_error"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			Internal(rec, httptest.NewRequest(http.MethodGet, "/", nil), log, "x_error", c.err)
			if rec.Code != c.status || !strings.Contains(rec.Body.String(), `"`+c.code+`"`) {
				t.Fatalf("got %d %s", rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "rahasia") {
				t.Fatal("detail internal bocor ke klien")
			}
			if c.code == "timeout" && rec.Header().Get("Retry-After") == "" {
				t.Fatal("timeout harus menyertakan Retry-After")
			}
		})
	}
}
