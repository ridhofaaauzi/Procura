package audit

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
	"github.com/procura/procura/backend/internal/platform/httpx"
)

var ErrInvalidInput = errors.New("parameter tidak valid")

type Log struct {
	ID          string         `json:"id"`
	Action      string         `json:"action"`
	EntityType  string         `json:"entity_type"`
	EntityID    *string        `json:"entity_id"`
	ActorUserID *string        `json:"actor_user_id"`
	ActorName   *string        `json:"actor_name"`
	Metadata    map[string]any `json:"metadata"`
	IP          *string        `json:"ip"`
	RequestID   *string        `json:"request_id"`
	CreatedAt   time.Time      `json:"created_at"`
}

type Filter struct {
	Action, EntityType, EntityID, ActorUserID string
	From, To                                  *time.Time
	Limit                                     int
	Cursor                                    string
}

type Page struct {
	Items      []Log  `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

type Service struct{ db *pgxpool.Pool }

func NewService(db *pgxpool.Pool) *Service { return &Service{db: db} }

func encodeCursor(t time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(t.UTC().Format(time.RFC3339Nano) + "|" + id))
}

func decodeCursor(c string) (time.Time, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return time.Time{}, "", ErrInvalidInput
	}
	ts, id, ok := strings.Cut(string(raw), "|")
	if !ok {
		return time.Time{}, "", ErrInvalidInput
	}
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil || id == "" {
		return time.Time{}, "", ErrInvalidInput
	}
	return t, id, nil
}

// List mengembalikan audit log organisasi, terbaru lebih dulu, dengan keyset pagination.
func (s *Service) List(ctx context.Context, orgID string, f Filter) (*Page, error) {
	if f.Limit <= 0 {
		f.Limit = 50
	}
	if f.Limit > 100 {
		f.Limit = 100
	}
	where := []string{"a.organization_id=$1"}
	args := []any{orgID}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.Action != "" {
		add("a.action=$%d", f.Action)
	}
	if f.EntityType != "" {
		add("a.entity_type=$%d", f.EntityType)
	}
	if f.EntityID != "" {
		add("a.entity_id=$%d", f.EntityID)
	}
	if f.ActorUserID != "" {
		if !dbx.IsUUID(f.ActorUserID) {
			return &Page{Items: []Log{}}, nil
		}
		add("a.actor_user_id=$%d::uuid", f.ActorUserID)
	}
	if f.From != nil {
		add("a.created_at>=$%d", *f.From)
	}
	if f.To != nil {
		add("a.created_at<$%d", *f.To)
	}
	if f.Cursor != "" {
		t, id, err := decodeCursor(f.Cursor)
		if err != nil {
			return nil, err
		}
		args = append(args, t, id)
		where = append(where, fmt.Sprintf("(a.created_at, a.id) < ($%d, $%d::uuid)", len(args)-1, len(args)))
	}
	args = append(args, f.Limit+1)
	q := fmt.Sprintf(`SELECT a.id, a.action, a.entity_type, a.entity_id, a.actor_user_id, u.full_name,
		a.metadata, host(a.ip), a.request_id, a.created_at
		FROM audit_logs a LEFT JOIN users u ON u.id=a.actor_user_id
		WHERE %s ORDER BY a.created_at DESC, a.id DESC LIMIT $%d`, strings.Join(where, " AND "), len(args))
	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := &Page{Items: []Log{}}
	for rows.Next() {
		var l Log
		if err := rows.Scan(&l.ID, &l.Action, &l.EntityType, &l.EntityID, &l.ActorUserID, &l.ActorName,
			&l.Metadata, &l.IP, &l.RequestID, &l.CreatedAt); err != nil {
			return nil, err
		}
		page.Items = append(page.Items, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(page.Items) > f.Limit {
		page.Items = page.Items[:f.Limit]
		last := page.Items[f.Limit-1]
		page.NextCursor = encodeCursor(last.CreatedAt, last.ID)
	}
	return page, nil
}

type Handler struct {
	svc *Service
	log *slog.Logger
}

func NewHandler(svc *Service, log *slog.Logger) *Handler { return &Handler{svc: svc, log: log} }

// Mount: GET /audit-logs & /audit-logs/export.csv, butuh permission audit.read.
func (h *Handler) Mount(r chi.Router, authn func(http.Handler) http.Handler, require func(code string) func(http.Handler) http.Handler) {
	r.Group(func(g chi.Router) {
		g.Use(authn, require("audit.read"))
		g.Get("/audit-logs", h.list)
		g.Get("/audit-logs/export.csv", h.export)
	})
}

func (h *Handler) parseFilter(w http.ResponseWriter, r *http.Request) (Filter, bool) {
	qv := r.URL.Query()
	f := Filter{
		Action: qv.Get("action"), EntityType: qv.Get("entity_type"), EntityID: qv.Get("entity_id"),
		ActorUserID: qv.Get("actor_user_id"), Cursor: qv.Get("cursor"),
	}
	if v := qv.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			httpx.Error(w, r, http.StatusUnprocessableEntity, "invalid_input", "limit tidak valid")
			return f, false
		}
		f.Limit = n
	}
	for key, dst := range map[string]**time.Time{"from": &f.From, "to": &f.To} {
		if v := qv.Get(key); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				httpx.Error(w, r, http.StatusUnprocessableEntity, "invalid_input", key+" harus berformat RFC3339")
				return f, false
			}
			*dst = &t
		}
	}
	return f, true
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	f, ok := h.parseFilter(w, r)
	if !ok {
		return
	}
	page, err := h.svc.List(r.Context(), p.OrgID, f)
	if errors.Is(err, ErrInvalidInput) {
		httpx.Error(w, r, http.StatusUnprocessableEntity, "invalid_input", err.Error())
		return
	}
	if err != nil {
		h.log.Error("audit_list_error", "error", err, "request_id", w.Header().Get("X-Request-ID"))
		httpx.Error(w, r, http.StatusInternalServerError, "internal_error", "terjadi kesalahan pada server")
		return
	}
	httpx.JSON(w, http.StatusOK, page)
}
