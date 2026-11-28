// Package pr: Purchase Request, revision, dan item (FR-PR-*).
//
// Model: purchase_requests menyimpan identitas dan status; isi (judul, item) ada di pr_revisions.
// Revision draft boleh diedit; submit membekukannya (trigger database). Pengajuan ulang setelah
// penolakan membuat revision baru dan dikerjakan bersama modul Workflow.
package pr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/modules/approval"
	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
	"github.com/procura/procura/backend/internal/platform/docnum"
)

var (
	ErrNotFound     = errors.New("data tidak ditemukan")
	ErrForbidden    = errors.New("hanya pemohon yang dapat mengubah PR ini")
	ErrInvalidInput = errors.New("input tidak valid")
	ErrInvalidState = errors.New("status PR tidak mengizinkan aksi ini")
)

const (
	StatusDraft      = "draft"
	StatusInApproval = "in_approval"
	StatusApproved   = "approved"
	StatusRejected   = "rejected"
	StatusCancelled  = "cancelled"

	maxItems = 200
)

// Permissions dipenuhi oleh *access.Service.
type Permissions interface {
	Has(ctx context.Context, p auth.Principal, code string) (bool, error)
}

type Service struct {
	db        *pgxpool.Pool
	perms     Permissions
	approvals *approval.Service
	now       func() time.Time
}

func NewService(db *pgxpool.Pool, perms Permissions, approvals *approval.Service) *Service {
	return &Service{db: db, perms: perms, approvals: approvals, now: time.Now}
}

type PR struct {
	ID                    string     `json:"id"`
	Number                *string    `json:"number"`
	Status                string     `json:"status"`
	DepartmentID          string     `json:"department_id"`
	DepartmentName        string     `json:"department_name"`
	RequesterMembershipID string     `json:"requester_membership_id"`
	RequesterName         string     `json:"requester_name"`
	CurrentRevisionNo     int        `json:"current_revision_no"`
	Title                 string     `json:"title"`
	NeededBy              *string    `json:"needed_by"`
	TotalAmount           string     `json:"total_amount"`
	SubmittedAt           *time.Time `json:"submitted_at"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

type Item struct {
	ID          string  `json:"id"`
	LineNo      int     `json:"line_no"`
	Description string  `json:"description"`
	Quantity    string  `json:"quantity"`
	Unit        string  `json:"unit"`
	UnitPrice   string  `json:"unit_price"`
	LineTotal   string  `json:"line_total"`
	Notes       *string `json:"notes"`
}

type Revision struct {
	RevisionNo    int        `json:"revision_no"`
	Title         string     `json:"title"`
	Justification *string    `json:"justification"`
	NeededBy      *string    `json:"needed_by"`
	SubmittedAt   *time.Time `json:"submitted_at"`
	TotalAmount   string     `json:"total_amount"`
	Items         []Item     `json:"items"`
}

type RevisionSummary struct {
	RevisionNo  int        `json:"revision_no"`
	SubmittedAt *time.Time `json:"submitted_at"`
	TotalAmount string     `json:"total_amount"`
}

type Detail struct {
	PR
	Revision  Revision          `json:"revision"` // revision aktif
	Revisions []RevisionSummary `json:"revisions"`
}

type TimelineEvent struct {
	Action    string         `json:"action"`
	ActorName *string        `json:"actor_name"`
	Metadata  map[string]any `json:"metadata"`
	CreatedAt time.Time      `json:"created_at"`
}

type ItemInput struct {
	Description string      `json:"description"`
	Quantity    json.Number `json:"quantity"`
	Unit        string      `json:"unit"`
	UnitPrice   json.Number `json:"unit_price"`
	Notes       *string     `json:"notes"`
}

type CreateInput struct {
	DepartmentID  string      `json:"department_id"`
	Title         string      `json:"title"`
	Justification *string     `json:"justification"`
	NeededBy      *string     `json:"needed_by"`
	Items         []ItemInput `json:"items"`
}

// UpdateInput: field yang tidak dikirim tidak diubah; string kosong mengosongkan justification/needed_by.
type UpdateInput struct {
	DepartmentID  *string `json:"department_id"`
	Title         *string `json:"title"`
	Justification *string `json:"justification"`
	NeededBy      *string `json:"needed_by"`
}

type Filter struct {
	Status, DepartmentID, Q string
	Mine                    bool
	Limit                   int
	Cursor                  string
}

type Page struct {
	Items      []PR   `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

// ---------- baca ----------

const prCols = `p.id, p.number, p.status, p.department_id, d.name, p.requester_membership_id, u.full_name,
	p.current_revision_no, r.title, r.needed_by::text,
	COALESCE((SELECT SUM(ROUND(i.quantity*i.unit_price,2)) FROM pr_items i WHERE i.revision_id=r.id),0)::text,
	p.submitted_at, p.created_at, p.updated_at`
const prFrom = ` FROM purchase_requests p
	JOIN departments d ON d.organization_id=p.organization_id AND d.id=p.department_id
	JOIN memberships m ON m.organization_id=p.organization_id AND m.id=p.requester_membership_id
	JOIN users u ON u.id=m.user_id
	JOIN pr_revisions r ON r.organization_id=p.organization_id AND r.purchase_request_id=p.id AND r.revision_no=p.current_revision_no`

func scanPR(row pgx.Row) (*PR, error) {
	var p PR
	err := row.Scan(&p.ID, &p.Number, &p.Status, &p.DepartmentID, &p.DepartmentName, &p.RequesterMembershipID, &p.RequesterName,
		&p.CurrentRevisionNo, &p.Title, &p.NeededBy, &p.TotalAmount, &p.SubmittedAt, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Service) seeAll(ctx context.Context, p auth.Principal) (bool, error) {
	return s.perms.Has(ctx, p, "pr.read_all")
}

func (s *Service) List(ctx context.Context, p auth.Principal, f Filter) (*Page, error) {
	if f.Status != "" && !validStatus(f.Status) {
		return nil, ErrInvalidInput
	}
	if f.DepartmentID != "" && !dbx.IsUUID(f.DepartmentID) {
		return nil, ErrInvalidInput
	}
	all, err := s.seeAll(ctx, p)
	if err != nil {
		return nil, err
	}
	limit := dbx.ClampLimit(f.Limit)
	where := []string{"p.organization_id=$1"}
	args := []any{p.OrgID}
	// add menambahkan kondisi; setiap %d pada cond diisi nomor parameter dari nilai v secara berurutan.
	add := func(cond string, v ...any) {
		idx := make([]any, len(v))
		for i, x := range v {
			args = append(args, x)
			idx[i] = len(args)
		}
		where = append(where, fmt.Sprintf(cond, idx...))
	}
	// Tanpa pr.read_all hanya PR sendiri; "mine" mempersempit untuk yang punya pr.read_all.
	if f.Mine || !all {
		add("p.requester_membership_id=$%d", p.MembershipID)
	}
	if f.Status != "" {
		add("p.status=$%d", f.Status)
	}
	if f.DepartmentID != "" {
		add("p.department_id=$%d", f.DepartmentID)
	}
	if q := escapeLike(f.Q); q != "" {
		add("(r.title ILIKE '%%'||$%[1]d||'%%' OR p.number ILIKE '%%'||$%[1]d||'%%')", q)
	}
	if f.Cursor != "" {
		parts, ok := dbx.DecodeCursor(f.Cursor, 2)
		ts, perr := time.Parse(time.RFC3339Nano, firstOr(parts, ""))
		if !ok || perr != nil || !dbx.IsUUID(parts[1]) {
			return nil, ErrInvalidInput
		}
		add("(p.created_at, p.id) < ($%d, $%d::uuid)", ts, parts[1])
	}
	q := `SELECT ` + prCols + prFrom + ` WHERE ` + strings.Join(where, " AND ") +
		` ORDER BY p.created_at DESC, p.id DESC LIMIT ` + strconv.Itoa(limit+1)
	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := &Page{Items: []PR{}}
	for rows.Next() {
		item, err := scanPR(rows)
		if err != nil {
			return nil, err
		}
		page.Items = append(page.Items, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		page.NextCursor = dbx.EncodeCursor(last.CreatedAt.UTC().Format(time.RFC3339Nano), last.ID)
	}
	return page, nil
}

func firstOr(p []string, def string) string {
	if len(p) > 0 {
		return p[0]
	}
	return def
}

// header memuat PR beserta pengecekan visibilitas: PR milik orang lain tanpa pr.read_all = tidak ditemukan.
func (s *Service) header(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, p auth.Principal, id string) (*PR, error) {
	if !dbx.IsUUID(id) {
		return nil, ErrNotFound
	}
	pr, err := scanPR(q.QueryRow(ctx, `SELECT `+prCols+prFrom+` WHERE p.id=$1 AND p.organization_id=$2`, id, p.OrgID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if pr.RequesterMembershipID != p.MembershipID {
		ok, err := s.canViewOthers(ctx, p, id)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrNotFound
		}
	}
	return pr, nil
}

// canViewOthers: PR milik orang lain boleh dibaca oleh pemegang pr.read_all dan oleh pihak yang
// memiliki task approval pada PR tersebut (W14).
func (s *Service) canViewOthers(ctx context.Context, p auth.Principal, prID string) (bool, error) {
	all, err := s.seeAll(ctx, p)
	if err != nil || all {
		return all, err
	}
	var involved bool
	err = s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM approval_tasks t JOIN approval_cycles c
		ON c.organization_id=t.organization_id AND c.id=t.cycle_id
		WHERE c.purchase_request_id=$1 AND t.membership_id=$2 AND t.organization_id=$3)`, prID, p.MembershipID, p.OrgID).Scan(&involved)
	return involved, err
}

func (s *Service) revision(ctx context.Context, orgID, prID string, no int) (*Revision, error) {
	var rev Revision
	var revID string
	err := s.db.QueryRow(ctx, `SELECT id, revision_no, title, justification, needed_by::text, submitted_at
		FROM pr_revisions WHERE organization_id=$1 AND purchase_request_id=$2 AND revision_no=$3`, orgID, prID, no).
		Scan(&revID, &rev.RevisionNo, &rev.Title, &rev.Justification, &rev.NeededBy, &rev.SubmittedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT id, line_no, description, quantity::text, unit, unit_price::text,
		ROUND(quantity*unit_price,2)::text, notes FROM pr_items WHERE revision_id=$1 ORDER BY line_no`, revID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rev.Items = []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.LineNo, &it.Description, &it.Quantity, &it.Unit, &it.UnitPrice, &it.LineTotal, &it.Notes); err != nil {
			return nil, err
		}
		rev.Items = append(rev.Items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	err = s.db.QueryRow(ctx, `SELECT COALESCE(SUM(ROUND(quantity*unit_price,2)),0)::text FROM pr_items WHERE revision_id=$1`, revID).Scan(&rev.TotalAmount)
	return &rev, err
}

func (s *Service) Get(ctx context.Context, p auth.Principal, id string) (*Detail, error) {
	head, err := s.header(ctx, s.db, p, id)
	if err != nil {
		return nil, err
	}
	rev, err := s.revision(ctx, p.OrgID, id, head.CurrentRevisionNo)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT r.revision_no, r.submitted_at,
		COALESCE((SELECT SUM(ROUND(i.quantity*i.unit_price,2)) FROM pr_items i WHERE i.revision_id=r.id),0)::text
		FROM pr_revisions r WHERE r.organization_id=$1 AND r.purchase_request_id=$2 ORDER BY r.revision_no`, p.OrgID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	d := &Detail{PR: *head, Revision: *rev, Revisions: []RevisionSummary{}}
	for rows.Next() {
		var rs RevisionSummary
		if err := rows.Scan(&rs.RevisionNo, &rs.SubmittedAt, &rs.TotalAmount); err != nil {
			return nil, err
		}
		d.Revisions = append(d.Revisions, rs)
	}
	return d, rows.Err()
}

func (s *Service) GetRevision(ctx context.Context, p auth.Principal, id string, no int) (*Revision, error) {
	if _, err := s.header(ctx, s.db, p, id); err != nil {
		return nil, err
	}
	return s.revision(ctx, p.OrgID, id, no)
}

func (s *Service) Timeline(ctx context.Context, p auth.Principal, id string) ([]TimelineEvent, error) {
	if _, err := s.header(ctx, s.db, p, id); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT a.action, u.full_name, a.metadata, a.created_at
		FROM audit_logs a LEFT JOIN users u ON u.id=a.actor_user_id
		WHERE a.organization_id=$1 AND a.entity_type='purchase_request' AND a.entity_id=$2
		ORDER BY a.created_at, a.id`, p.OrgID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TimelineEvent{}
	for rows.Next() {
		var e TimelineEvent
		if err := rows.Scan(&e.Action, &e.ActorName, &e.Metadata, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ---------- tulis ----------

type cleanItem struct {
	desc, qty, unit, price string
	notes                  *string
}

func validStatus(s string) bool {
	switch s {
	case StatusDraft, StatusInApproval, StatusApproved, StatusRejected, StatusCancelled:
		return true
	}
	return false
}

func between(s string, min, max int) bool {
	n := utf8.RuneCountInString(s)
	return n >= min && n <= max
}

func cleanOptional(in *string, max int) (*string, error) {
	if in == nil {
		return nil, nil
	}
	s := strings.TrimSpace(*in)
	if s == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(s) > max {
		return nil, ErrInvalidInput
	}
	return &s, nil
}

func cleanDate(in *string) (*string, error) {
	v, err := cleanOptional(in, 10)
	if err != nil || v == nil {
		return v, err
	}
	if _, perr := time.Parse("2006-01-02", *v); perr != nil {
		return nil, ErrInvalidInput
	}
	return v, nil
}

func cleanItems(in []ItemInput) ([]cleanItem, error) {
	if len(in) > maxItems {
		return nil, ErrInvalidInput
	}
	out := make([]cleanItem, 0, len(in))
	for _, it := range in {
		desc, unit := strings.TrimSpace(it.Description), strings.TrimSpace(it.Unit)
		if !between(desc, 1, 500) || !between(unit, 1, 32) {
			return nil, ErrInvalidInput
		}
		qty, zero, err := dbx.ParseDecimal(it.Quantity, 15, 3)
		if err != nil || zero {
			return nil, ErrInvalidInput
		}
		price, _, err := dbx.ParseDecimal(it.UnitPrice, 16, 2)
		if err != nil {
			return nil, ErrInvalidInput
		}
		notes, err := cleanOptional(it.Notes, 1000)
		if err != nil {
			return nil, err
		}
		out = append(out, cleanItem{desc, qty, unit, price, notes})
	}
	return out, nil
}

func insertItems(ctx context.Context, tx pgx.Tx, orgID, revID string, items []cleanItem) error {
	for i, it := range items {
		if _, err := tx.Exec(ctx, `INSERT INTO pr_items (organization_id, revision_id, line_no, description, quantity, unit, unit_price, notes)
			VALUES ($1,$2,$3,$4,$5::numeric,$6,$7::numeric,$8)`, orgID, revID, i+1, it.desc, it.qty, it.unit, it.price, it.notes); err != nil {
			return err
		}
	}
	return nil
}

// requireDepartment: departemen harus ada di organisasi, aktif, dan pemohon adalah anggotanya (P5).
func requireDepartment(ctx context.Context, tx pgx.Tx, p auth.Principal, deptID string) error {
	if !dbx.IsUUID(deptID) {
		return ErrInvalidInput
	}
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM departments d
		JOIN department_members dm ON dm.organization_id=d.organization_id AND dm.department_id=d.id
		WHERE d.id=$1 AND d.organization_id=$2 AND d.status='active' AND dm.membership_id=$3)`,
		deptID, p.OrgID, p.MembershipID).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return ErrInvalidInput
	}
	return nil
}

func (s *Service) Create(ctx context.Context, p auth.Principal, in CreateInput) (*Detail, error) {
	title := strings.TrimSpace(in.Title)
	if !between(title, 1, 200) {
		return nil, ErrInvalidInput
	}
	just, err := cleanOptional(in.Justification, 4000)
	if err != nil {
		return nil, err
	}
	needed, err := cleanDate(in.NeededBy)
	if err != nil {
		return nil, err
	}
	items, err := cleanItems(in.Items)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err := requireDepartment(ctx, tx, p, in.DepartmentID); err != nil {
		return nil, err
	}
	var id, revID string
	if err := tx.QueryRow(ctx, `INSERT INTO purchase_requests (organization_id, department_id, requester_membership_id)
		VALUES ($1,$2,$3) RETURNING id`, p.OrgID, in.DepartmentID, p.MembershipID).Scan(&id); err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `INSERT INTO pr_revisions (organization_id, purchase_request_id, revision_no, title, justification, needed_by)
		VALUES ($1,$2,1,$3,$4,$5::date) RETURNING id`, p.OrgID, id, title, just, needed).Scan(&revID); err != nil {
		return nil, err
	}
	if err := insertItems(ctx, tx, p.OrgID, revID, items); err != nil {
		return nil, err
	}
	if err := s.record(ctx, tx, p, "pr.create", id, map[string]any{"department_id": in.DepartmentID, "title": title, "items": len(items)}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.Get(ctx, p, id)
}

type locked struct {
	status       string
	revisionNo   int
	revisionID   string
	departmentID string
	number       *string
}

// lockOwned mengunci PR milik pemanggil. Orang lain: 403 bila boleh melihatnya, 404 bila tidak.
func (s *Service) lockOwned(ctx context.Context, tx pgx.Tx, p auth.Principal, id string) (*locked, error) {
	if !dbx.IsUUID(id) {
		return nil, ErrNotFound
	}
	var l locked
	var requester string
	err := tx.QueryRow(ctx, `SELECT p.status, p.current_revision_no, p.requester_membership_id, p.department_id, p.number
		FROM purchase_requests p WHERE p.id=$1 AND p.organization_id=$2 FOR UPDATE`, id, p.OrgID).
		Scan(&l.status, &l.revisionNo, &requester, &l.departmentID, &l.number)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if requester != p.MembershipID {
		ok, err := s.canViewOthers(ctx, p, id)
		if err != nil {
			return nil, err
		}
		if ok {
			return nil, ErrForbidden
		}
		return nil, ErrNotFound
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM pr_revisions WHERE organization_id=$1 AND purchase_request_id=$2 AND revision_no=$3`,
		p.OrgID, id, l.revisionNo).Scan(&l.revisionID); err != nil {
		return nil, err
	}
	return &l, nil
}

func (s *Service) Update(ctx context.Context, p auth.Principal, id string, in UpdateInput) (*Detail, error) {
	var title *string
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if !between(t, 1, 200) {
			return nil, ErrInvalidInput
		}
		title = &t
	}
	just, err := cleanOptional(in.Justification, 4000)
	if err != nil {
		return nil, err
	}
	needed, err := cleanDate(in.NeededBy)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	l, err := s.lockOwned(ctx, tx, p, id)
	if err != nil {
		return nil, err
	}
	if l.status != StatusDraft {
		return nil, ErrInvalidState
	}
	changed := []string{}
	if title != nil {
		if _, err := tx.Exec(ctx, `UPDATE pr_revisions SET title=$2 WHERE id=$1`, l.revisionID, *title); err != nil {
			return nil, err
		}
		changed = append(changed, "title")
	}
	if in.Justification != nil {
		if _, err := tx.Exec(ctx, `UPDATE pr_revisions SET justification=$2 WHERE id=$1`, l.revisionID, just); err != nil {
			return nil, err
		}
		changed = append(changed, "justification")
	}
	if in.NeededBy != nil {
		if _, err := tx.Exec(ctx, `UPDATE pr_revisions SET needed_by=$2::date WHERE id=$1`, l.revisionID, needed); err != nil {
			return nil, err
		}
		changed = append(changed, "needed_by")
	}
	if in.DepartmentID != nil && *in.DepartmentID != l.departmentID {
		if err := requireDepartment(ctx, tx, p, *in.DepartmentID); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE purchase_requests SET department_id=$2 WHERE id=$1`, id, *in.DepartmentID); err != nil {
			return nil, err
		}
		changed = append(changed, "department_id")
	}
	if len(changed) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE purchase_requests SET updated_at=now() WHERE id=$1`, id); err != nil {
			return nil, err
		}
		if err := s.record(ctx, tx, p, "pr.update", id, map[string]any{"fields": changed}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.Get(ctx, p, id)
}

// ReplaceItems mengganti seluruh item revision draft secara atomik.
func (s *Service) ReplaceItems(ctx context.Context, p auth.Principal, id string, in []ItemInput) (*Detail, error) {
	items, err := cleanItems(in)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	l, err := s.lockOwned(ctx, tx, p, id)
	if err != nil {
		return nil, err
	}
	if l.status != StatusDraft {
		return nil, ErrInvalidState
	}
	if _, err := tx.Exec(ctx, `DELETE FROM pr_items WHERE revision_id=$1`, l.revisionID); err != nil {
		return nil, err
	}
	if err := insertItems(ctx, tx, p.OrgID, l.revisionID, items); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE purchase_requests SET updated_at=now() WHERE id=$1`, id); err != nil {
		return nil, err
	}
	if err := s.record(ctx, tx, p, "pr.items_replace", id, map[string]any{"items": len(items)}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.Get(ctx, p, id)
}

// Submit membekukan revision aktif, memberi nomor pada submit pertama, dan memindahkan PR ke In Approval.
// Pembentukan approval cycle dikerjakan modul Workflow.
func (s *Service) Submit(ctx context.Context, p auth.Principal, id string) (*Detail, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	l, err := s.lockOwned(ctx, tx, p, id)
	if err != nil {
		return nil, err
	}
	if l.status != StatusDraft {
		return nil, ErrInvalidState
	}
	var count int
	var total string
	if err := tx.QueryRow(ctx, `SELECT count(*), COALESCE(SUM(ROUND(quantity*unit_price,2)),0)::text FROM pr_items WHERE revision_id=$1`,
		l.revisionID).Scan(&count, &total); err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, ErrInvalidInput
	}
	var active bool
	if err := tx.QueryRow(ctx, `SELECT status='active' FROM departments WHERE id=$1 AND organization_id=$2`, l.departmentID, p.OrgID).Scan(&active); err != nil {
		return nil, err
	}
	if !active {
		return nil, ErrInvalidInput
	}
	number := l.number
	if number == nil {
		n, err := docnum.Next(ctx, tx, p.OrgID, "PR", s.now().UTC().Year())
		if err != nil {
			return nil, err
		}
		number = &n
	}
	if _, err := tx.Exec(ctx, `UPDATE pr_revisions SET submitted_at=now() WHERE id=$1`, l.revisionID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE purchase_requests SET status='in_approval', number=$2,
		submitted_at=COALESCE(submitted_at, now()), updated_at=now() WHERE id=$1`, id, number); err != nil {
		return nil, err
	}
	if err := s.record(ctx, tx, p, "pr.submit", id, map[string]any{"number": *number, "revision_no": l.revisionNo, "total_amount": total}); err != nil {
		return nil, err
	}
	// Snapshot workflow dan buka approval cycle; gagal (tanpa workflow/approver) membatalkan seluruh submit,
	// termasuk nomor yang baru diambil.
	if err := s.approvals.Start(ctx, tx, p, approval.StartInput{PRID: id, RevisionID: l.revisionID, RevisionNo: l.revisionNo,
		DepartmentID: l.departmentID, RequesterMembershipID: p.MembershipID, FiscalYear: s.now().UTC().Year()}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.Get(ctx, p, id)
}

// Revise membuat revision berikutnya (salinan revision yang ditolak) agar dapat diedit lalu disubmit ulang
// (FR-PR-05/06). Nomor PR tetap; revision dan cycle sebelumnya tidak diubah.
func (s *Service) Revise(ctx context.Context, p auth.Principal, id string) (*Detail, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	l, err := s.lockOwned(ctx, tx, p, id)
	if err != nil {
		return nil, err
	}
	if l.status != StatusRejected {
		return nil, ErrInvalidState
	}
	next := l.revisionNo + 1
	var newID string
	if err := tx.QueryRow(ctx, `INSERT INTO pr_revisions (organization_id, purchase_request_id, revision_no, title, justification, needed_by)
		SELECT organization_id, purchase_request_id, $1::int, title, justification, needed_by FROM pr_revisions
		WHERE id=$2 AND organization_id=$3 RETURNING id`, next, l.revisionID, p.OrgID).Scan(&newID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO pr_items (organization_id, revision_id, line_no, description, quantity, unit, unit_price, notes)
		SELECT organization_id, $1, line_no, description, quantity, unit, unit_price, notes FROM pr_items WHERE revision_id=$2`,
		newID, l.revisionID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE purchase_requests SET status='draft', current_revision_no=$2, updated_at=now() WHERE id=$1`, id, next); err != nil {
		return nil, err
	}
	if err := s.record(ctx, tx, p, "pr.revise", id, map[string]any{"from_revision_no": l.revisionNo, "revision_no": next}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.Get(ctx, p, id)
}

// Approvals mengembalikan seluruh approval cycle PR (harus bisa dibaca pemanggil).
func (s *Service) Approvals(ctx context.Context, p auth.Principal, id string) ([]approval.Cycle, error) {
	if _, err := s.header(ctx, s.db, p, id); err != nil {
		return nil, err
	}
	return s.approvals.History(ctx, p.OrgID, id)
}

// Cancel boleh dari draft, in_approval, dan rejected. Pembatalan setelah approved belum diputuskan (TBD-04).
func (s *Service) Cancel(ctx context.Context, p auth.Principal, id, reason string) (*Detail, error) {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > 1000 {
		return nil, ErrInvalidInput
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	l, err := s.lockOwned(ctx, tx, p, id)
	if err != nil {
		return nil, err
	}
	if l.status != StatusDraft && l.status != StatusInApproval && l.status != StatusRejected {
		return nil, ErrInvalidState
	}
	if l.status == StatusInApproval {
		if err := s.approvals.CancelCycle(ctx, tx, p.OrgID, id); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE purchase_requests SET status='cancelled', updated_at=now() WHERE id=$1`, id); err != nil {
		return nil, err
	}
	meta := map[string]any{"from_status": l.status}
	if reason != "" {
		meta["reason"] = reason
	}
	if err := s.record(ctx, tx, p, "pr.cancel", id, meta); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.Get(ctx, p, id)
}

func (s *Service) record(ctx context.Context, tx pgx.Tx, p auth.Principal, action, id string, meta map[string]any) error {
	return audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: action, EntityType: "purchase_request", EntityID: id, Metadata: meta})
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(s))
}
