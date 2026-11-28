// Package audit: pencatatan aktivitas penting (FR-AUD-01..03). Record dipanggil dalam
// transaksi yang sama dengan perubahan datanya, sehingga keduanya commit atau gagal bersama.
package audit

import (
	"context"
	"encoding/json"
	"net"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
)

type Entry struct {
	OrgID             string // kosong = kejadian lintas organisasi
	ActorUserID       string
	ActorMembershipID string
	Action            string // pola: <entitas>.<aksi>, mis. membership.role_change
	EntityType        string
	EntityID          string
	Metadata          map[string]any
}

type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Meta adalah konteks request yang ikut tercatat.
type Meta struct{ IP, RequestID, UserAgent string }

type ctxKey struct{}

// Middleware menyimpan IP, request id, dan user agent ke context. Pasang setelah RequestID.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = ""
		}
		m := Meta{IP: host, RequestID: w.Header().Get("X-Request-ID"), UserAgent: r.UserAgent()}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, m)))
	})
}

func Record(ctx context.Context, q Execer, e Entry) error {
	m, _ := ctx.Value(ctxKey{}).(Meta)
	md := e.Metadata
	if md == nil {
		md = map[string]any{}
	}
	raw, err := json.Marshal(md)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `INSERT INTO audit_logs
		(organization_id, actor_user_id, actor_membership_id, action, entity_type, entity_id, metadata, ip, user_agent, request_id, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10, clock_timestamp())`,
		nilIfEmpty(e.OrgID), nilIfEmpty(e.ActorUserID), nilIfEmpty(e.ActorMembershipID),
		e.Action, e.EntityType, nilIfEmpty(e.EntityID), raw,
		nilIfEmpty(m.IP), nilIfEmpty(m.UserAgent), nilIfEmpty(m.RequestID))
	return err
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
