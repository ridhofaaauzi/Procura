// Package httpx berisi helper HTTP bersama: response JSON, error terstandar,
// middleware request-id, logging, dan recover.
package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id,omitempty"`
}

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Decode membaca body JSON (maks 1 MiB) ke dst; menulis 400 dan mengembalikan false jika gagal.
func Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		Error(w, r, http.StatusBadRequest, "bad_request", "body JSON tidak valid")
		return false
	}
	return true
}

func Error(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	JSON(w, status, ErrorBody{Error: ErrorDetail{
		Code:      code,
		Message:   message,
		RequestID: w.Header().Get("X-Request-ID"),
	}})
}

func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			b := make([]byte, 8)
			_, _ = rand.Read(b)
			id = hex.EncodeToString(b)
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func Logging(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(sw, r)
			log.Info("http_request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", sw.status,
				"duration_ms", time.Since(start).Milliseconds(),
				"request_id", w.Header().Get("X-Request-ID"),
			)
		})
	}
}

func Recover(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					log.Error("panic", "error", rec, "request_id", w.Header().Get("X-Request-ID"))
					Error(w, r, http.StatusInternalServerError, "internal_error", "terjadi kesalahan pada server")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// Internal menangani error tak terduga tanpa membocorkan detail ke klien. Deadline terlampaui
// (timeout request atau statement_timeout database) menjadi 503 yang bisa dicoba ulang, bukan 500;
// pembatalan oleh klien dicatat sebagai debug karena bukan kesalahan server.
func Internal(w http.ResponseWriter, r *http.Request, log *slog.Logger, scope string, err error) {
	rid := w.Header().Get("X-Request-ID")
	switch {
	case errors.Is(err, context.DeadlineExceeded) || isQueryTimeout(err):
		log.Warn(scope+"_timeout", "error", err, "request_id", rid)
		w.Header().Set("Retry-After", "1")
		Error(w, r, http.StatusServiceUnavailable, "timeout", "permintaan melewati batas waktu, coba lagi")
	case errors.Is(err, context.Canceled):
		log.Debug(scope+"_canceled", "request_id", rid)
		Error(w, r, http.StatusServiceUnavailable, "canceled", "permintaan dibatalkan")
	default:
		log.Error(scope, "error", err, "request_id", rid)
		Error(w, r, http.StatusInternalServerError, "internal_error", "terjadi kesalahan pada server")
	}
}

// isQueryTimeout mengenali SQLSTATE 57014 (query_canceled: statement_timeout) dan 55P03 (lock_not_available: lock_timeout).
func isQueryTimeout(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && (pg.Code == "57014" || pg.Code == "55P03")
}

// ParseLimit membaca parameter ?limit=. Kosong -> (0, true) agar service memakai default;
// bukan bilangan bulat >= 1 -> (0, false) dan pemanggil menjawab invalid_input. Batas atas ditegakkan service (dbx.ClampLimit).
func ParseLimit(v string) (int, bool) {
	if v == "" {
		return 0, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, false
	}
	return n, true
}
