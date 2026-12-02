// Package dashboard: ringkasan agregat untuk halaman beranda (PRD 9.2). Hanya baca; setiap bagian hanya
// dihitung dan dikirim bila pemanggil berhak atas data sumbernya (pr.read/read_all, pr.approve, po.read, budget.read).
package dashboard

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/httpx"
)

// Permissions diimplementasikan access.Service.
type Permissions interface {
	Resolve(ctx context.Context, orgID, membershipID string) (map[string]bool, error)
}

type Service struct {
	db    *pgxpool.Pool
	perms Permissions
}

func NewService(db *pgxpool.Pool, perms Permissions) *Service { return &Service{db: db, perms: perms} }

type PRSummary struct {
	Scope    string         `json:"scope"` // "all" (pr.read_all) atau "mine" (hanya PR sendiri)
	Total    int            `json:"total"`
	ByStatus map[string]int `json:"by_status"`
}

type ApprovalSummary struct {
	Pending int `json:"pending"`
}

type POSummary struct {
	Total        int            `json:"total"`
	ByStatus     map[string]int `json:"by_status"`
	IssuedAmount string         `json:"issued_amount"` // nilai PO terbit pada tahun berjalan
}

type BudgetLine struct {
	DepartmentID   *string `json:"department_id"`
	DepartmentName *string `json:"department_name"`
	Amount         string  `json:"amount"`
	Reserved       string  `json:"reserved_amount"`
	Used           string  `json:"used_amount"`
	Available      string  `json:"available_amount"`
}

type BudgetSummary struct {
	Amount       string       `json:"amount"` // jumlah budget departemen (budget organisasi dilaporkan terpisah)
	Reserved     string       `json:"reserved_amount"`
	Used         string       `json:"used_amount"`
	Available    string       `json:"available_amount"`
	Departments  []BudgetLine `json:"departments"`
	Organization *BudgetLine  `json:"organization"`
}

type Summary struct {
	FiscalYear int              `json:"fiscal_year"`
	PR         *PRSummary       `json:"pr,omitempty"`
	Approvals  *ApprovalSummary `json:"approvals,omitempty"`
	PO         *POSummary       `json:"po,omitempty"`
	Budget     *BudgetSummary   `json:"budget,omitempty"`
}

var (
	prStatuses = []string{"draft", "in_approval", "approved", "rejected", "cancelled"}
	poStatuses = []string{"draft", "issued", "cancelled"}
)

func zeroed(keys []string) map[string]int {
	m := make(map[string]int, len(keys))
	for _, k := range keys {
		m[k] = 0
	}
	return m
}

func (s *Service) Summary(ctx context.Context, p auth.Principal, year int) (*Summary, error) {
	perms, err := s.perms.Resolve(ctx, p.OrgID, p.MembershipID)
	if err != nil {
		return nil, err
	}
	out := &Summary{FiscalYear: year}

	if perms["pr.read_all"] || perms["pr.read"] || perms["pr.create"] {
		sum := &PRSummary{Scope: "mine", ByStatus: zeroed(prStatuses)}
		q := `SELECT status, count(*) FROM purchase_requests WHERE organization_id=$1`
		args := []any{p.OrgID}
		if perms["pr.read_all"] {
			sum.Scope = "all"
		} else {
			q += ` AND requester_membership_id=$2`
			args = append(args, p.MembershipID)
		}
		rows, err := s.db.Query(ctx, q+` GROUP BY status`, args...)
		if err != nil {
			return nil, err
		}
		if err := scanCounts(rows, sum.ByStatus, &sum.Total); err != nil {
			return nil, err
		}
		out.PR = sum
	}

	if perms["pr.approve"] {
		var n int
		// sama dengan definisi inbox approval: tugas pending pada tahap aktif di cycle yang berjalan
		if err := s.db.QueryRow(ctx, `SELECT count(*) FROM approval_tasks t
			JOIN approval_cycles c ON c.organization_id=t.organization_id AND c.id=t.cycle_id AND c.status='in_progress'
			JOIN approval_cycle_stages s ON s.organization_id=t.organization_id AND s.id=t.stage_id AND s.status='active'
			WHERE t.organization_id=$1 AND t.membership_id=$2 AND t.status='pending'`, p.OrgID, p.MembershipID).Scan(&n); err != nil {
			return nil, err
		}
		out.Approvals = &ApprovalSummary{Pending: n}
	}

	if perms["po.read"] || perms["po.manage"] {
		sum := &POSummary{ByStatus: zeroed(poStatuses)}
		rows, err := s.db.Query(ctx, `SELECT status, count(*) FROM purchase_orders WHERE organization_id=$1 GROUP BY status`, p.OrgID)
		if err != nil {
			return nil, err
		}
		if err := scanCounts(rows, sum.ByStatus, &sum.Total); err != nil {
			return nil, err
		}
		startUTC := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
		endUTC := time.Date(year+1, time.January, 1, 0, 0, 0, 0, time.UTC)
		if err := s.db.QueryRow(ctx, `SELECT COALESCE(SUM(ROUND(i.quantity*i.unit_price,2)),0)::text
			FROM purchase_orders o JOIN po_items i ON i.organization_id=o.organization_id AND i.purchase_order_id=o.id
			WHERE o.organization_id=$1 AND o.status='issued' AND o.issued_at>=$2 AND o.issued_at<$3`,
			p.OrgID, startUTC, endUTC).Scan(&sum.IssuedAmount); err != nil {
			return nil, err
		}
		out.PO = sum
	}

	if perms["budget.read"] || perms["budget.manage"] {
		b, err := s.budget(ctx, p.OrgID, year)
		if err != nil {
			return nil, err
		}
		out.Budget = b
	}
	return out, nil
}

func scanCounts(rows pgx.Rows, into map[string]int, total *int) error {
	defer rows.Close()
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return err
		}
		into[st] = n
		*total += n
	}
	return rows.Err()
}

func (s *Service) budget(ctx context.Context, orgID string, year int) (*BudgetSummary, error) {
	rows, err := s.db.Query(ctx, `SELECT b.department_id, d.name, b.amount::text, b.reserved_amount::text, b.used_amount::text,
			(b.amount-b.reserved_amount-b.used_amount)::text
		FROM budgets b LEFT JOIN departments d ON d.organization_id=b.organization_id AND d.id=b.department_id
		WHERE b.organization_id=$1 AND b.fiscal_year=$2
		ORDER BY (b.department_id IS NULL), (b.reserved_amount+b.used_amount) DESC, d.name`, orgID, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &BudgetSummary{Departments: []BudgetLine{}}
	for rows.Next() {
		var l BudgetLine
		if err := rows.Scan(&l.DepartmentID, &l.DepartmentName, &l.Amount, &l.Reserved, &l.Used, &l.Available); err != nil {
			return nil, err
		}
		if l.DepartmentID == nil {
			l := l
			out.Organization = &l
			continue
		}
		out.Departments = append(out.Departments, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// total dihitung di database (numeric) agar tidak ada pembulatan float
	err = s.db.QueryRow(ctx, `SELECT COALESCE(SUM(amount),0)::text, COALESCE(SUM(reserved_amount),0)::text,
			COALESCE(SUM(used_amount),0)::text, COALESCE(SUM(amount-reserved_amount-used_amount),0)::text
		FROM budgets WHERE organization_id=$1 AND fiscal_year=$2 AND department_id IS NOT NULL`, orgID, year).
		Scan(&out.Amount, &out.Reserved, &out.Used, &out.Available)
	return out, err
}

type Handler struct {
	svc *Service
	log *slog.Logger
}

func NewHandler(svc *Service, log *slog.Logger) *Handler { return &Handler{svc: svc, log: log} }

// Mount: hanya butuh autentikasi; isi dibatasi per bagian oleh permission efektif pemanggil.
func (h *Handler) Mount(r chi.Router, authn func(http.Handler) http.Handler) {
	r.Group(func(g chi.Router) {
		g.Use(authn)
		g.Get("/dashboard", h.get)
	})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	year := time.Now().UTC().Year()
	if v := r.URL.Query().Get("fiscal_year"); v != "" {
		y, err := strconv.Atoi(v)
		if err != nil || y < 2000 || y > 2100 {
			httpx.Error(w, r, http.StatusUnprocessableEntity, "invalid_input", "fiscal_year tidak valid")
			return
		}
		year = y
	}
	sum, err := h.svc.Summary(r.Context(), p, year)
	if err != nil {
		httpx.Internal(w, r, h.log, "dashboard_error", err)
		return
	}
	httpx.JSON(w, http.StatusOK, sum)
}
