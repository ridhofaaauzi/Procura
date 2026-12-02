// Package quotation: penawaran vendor atas revision PR (FR-QUO-*). Quotation terikat pada satu revision
// PR yang sudah dibekukan; baris harga merujuk item revision itu. Satu quotation dapat ditandai terpilih
// per revision. Seluruh operasi tulis mengunci baris PR agar serial terhadap transisi status PR.
package quotation

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
)

var (
	ErrNotFound     = errors.New("data tidak ditemukan")
	ErrInvalidInput = errors.New("input tidak valid")
	ErrInvalidState = errors.New("status tidak mengizinkan aksi ini")
	ErrConflict     = errors.New("vendor ini sudah memiliki quotation aktif untuk revision PR tersebut")
)

const (
	StatusReceived  = "received"
	StatusSelected  = "selected"
	StatusWithdrawn = "withdrawn"
	maxItems        = 200
)

type Quotation struct {
	ID                string     `json:"id"`
	PurchaseRequestID string     `json:"purchase_request_id"`
	PRNumber          *string    `json:"pr_number"`
	RevisionNo        int        `json:"revision_no"`
	VendorID          string     `json:"vendor_id"`
	VendorName        string     `json:"vendor_name"`
	ReferenceNo       *string    `json:"reference_no"`
	ValidUntil        *string    `json:"valid_until"`
	Notes             *string    `json:"notes"`
	Status            string     `json:"status"`
	SelectionReason   *string    `json:"selection_reason"`
	SelectedAt        *time.Time `json:"selected_at"`
	TotalAmount       string     `json:"total_amount"`
	ItemCount         int        `json:"item_count"`
	PRItemCount       int        `json:"pr_item_count"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type Item struct {
	PRItemID       string  `json:"pr_item_id"`
	LineNo         int     `json:"line_no"`
	Description    string  `json:"description"`
	Quantity       string  `json:"quantity"`
	Unit           string  `json:"unit"`
	EstimatedPrice string  `json:"estimated_unit_price"`
	UnitPrice      string  `json:"unit_price"`
	LineTotal      string  `json:"line_total"`
	Notes          *string `json:"notes"`
}

type Detail struct {
	Quotation
	Items []Item `json:"items"`
}

type ItemInput struct {
	PRItemID  string      `json:"pr_item_id"`
	UnitPrice json.Number `json:"unit_price"`
	Notes     *string     `json:"notes"`
}

type CreateInput struct {
	VendorID    string      `json:"vendor_id"`
	ReferenceNo *string     `json:"reference_no"`
	ValidUntil  *string     `json:"valid_until"`
	Notes       *string     `json:"notes"`
	Items       []ItemInput `json:"items"`
}

// UpdateInput: field yang tidak dikirim tidak diubah; string kosong mengosongkan field opsional;
// Items (bila dikirim) mengganti seluruh baris.
type UpdateInput struct {
	ReferenceNo *string      `json:"reference_no"`
	ValidUntil  *string      `json:"valid_until"`
	Notes       *string      `json:"notes"`
	Items       *[]ItemInput `json:"items"`
}

type Filter struct {
	VendorID, Status, PRID string
	RevisionNo             *int
	Limit                  int
	Cursor                 string
}

type Page struct {
	Items      []Quotation `json:"items"`
	NextCursor string      `json:"next_cursor,omitempty"`
}

type Service struct{ db *pgxpool.Pool }

func NewService(db *pgxpool.Pool) *Service { return &Service{db: db} }

// ---------- baca ----------

const cols = `q.id, q.purchase_request_id, p.number, r.revision_no, q.vendor_id, v.name, q.reference_no, q.valid_until::text,
	q.notes, q.status, q.selection_reason, q.selected_at,
	qagg.total_amount, qagg.item_count,
	(SELECT count(*) FROM pr_items i WHERE i.revision_id=q.revision_id),
	q.created_at, q.updated_at`
const from = ` FROM quotations q
	JOIN purchase_requests p ON p.organization_id=q.organization_id AND p.id=q.purchase_request_id
	JOIN pr_revisions r ON r.organization_id=q.organization_id AND r.id=q.revision_id
	JOIN vendors v ON v.organization_id=q.organization_id AND v.id=q.vendor_id
	LEFT JOIN LATERAL (
		SELECT COALESCE(SUM(ROUND(i.quantity*qi.unit_price,2)),0)::text AS total_amount, count(*) AS item_count
		FROM quotation_items qi
		JOIN pr_items i ON i.organization_id=qi.organization_id AND i.id=qi.pr_item_id
		WHERE qi.quotation_id=q.id
	) qagg ON true`

func scan(row pgx.Row) (*Quotation, error) {
	var q Quotation
	err := row.Scan(&q.ID, &q.PurchaseRequestID, &q.PRNumber, &q.RevisionNo, &q.VendorID, &q.VendorName, &q.ReferenceNo, &q.ValidUntil,
		&q.Notes, &q.Status, &q.SelectionReason, &q.SelectedAt, &q.TotalAmount, &q.ItemCount, &q.PRItemCount, &q.CreatedAt, &q.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &q, nil
}

func (s *Service) List(ctx context.Context, orgID string, f Filter) (*Page, error) {
	if f.Status != "" && f.Status != StatusReceived && f.Status != StatusSelected && f.Status != StatusWithdrawn {
		return nil, ErrInvalidInput
	}
	for _, id := range []string{f.VendorID, f.PRID} {
		if id != "" && !dbx.IsUUID(id) {
			return nil, ErrInvalidInput
		}
	}
	limit := dbx.ClampLimit(f.Limit)
	where := []string{"q.organization_id=$1"}
	args := []any{orgID}
	add := func(cond string, v ...any) {
		idx := make([]any, len(v))
		for i, x := range v {
			args = append(args, x)
			idx[i] = "$" + strconv.Itoa(len(args))
		}
		where = append(where, replace(cond, idx))
	}
	if f.VendorID != "" {
		add("q.vendor_id=?", f.VendorID)
	}
	if f.PRID != "" {
		add("q.purchase_request_id=?", f.PRID)
	}
	if f.Status != "" {
		add("q.status=?", f.Status)
	}
	if f.RevisionNo != nil {
		add("r.revision_no=?", *f.RevisionNo)
	}
	if f.Cursor != "" {
		parts, ok := dbx.DecodeCursor(f.Cursor, 2)
		ts, err := time.Parse(time.RFC3339Nano, first(parts))
		if !ok || err != nil || !dbx.IsUUID(parts[1]) {
			return nil, ErrInvalidInput
		}
		add("(q.created_at, q.id) < (?, ?::uuid)", ts, parts[1])
	}
	query := `SELECT ` + cols + from + ` WHERE ` + strings.Join(where, " AND ") +
		` ORDER BY q.created_at DESC, q.id DESC LIMIT ` + strconv.Itoa(limit+1)
	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := &Page{Items: []Quotation{}}
	for rows.Next() {
		q, err := scan(rows)
		if err != nil {
			return nil, err
		}
		page.Items = append(page.Items, *q)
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

// replace mengganti setiap "?" berurutan dengan placeholder yang diberikan.
func replace(cond string, placeholders []any) string {
	for _, p := range placeholders {
		cond = strings.Replace(cond, "?", p.(string), 1)
	}
	return cond
}

func first(p []string) string {
	if len(p) > 0 {
		return p[0]
	}
	return ""
}

// PRExists memeriksa PR ada pada organisasi (untuk 404 pada daftar quotation per PR).
func (s *Service) PRExists(ctx context.Context, orgID, prID string) error {
	if !dbx.IsUUID(prID) {
		return ErrNotFound
	}
	var x string
	err := s.db.QueryRow(ctx, `SELECT id FROM purchase_requests WHERE id=$1 AND organization_id=$2`, prID, orgID).Scan(&x)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (s *Service) Get(ctx context.Context, orgID, id string) (*Detail, error) {
	if !dbx.IsUUID(id) {
		return nil, ErrNotFound
	}
	q, err := scan(s.db.QueryRow(ctx, `SELECT `+cols+from+` WHERE q.id=$1 AND q.organization_id=$2`, id, orgID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT i.id, i.line_no, i.description, i.quantity::text, i.unit, i.unit_price::text,
		qi.unit_price::text, ROUND(i.quantity*qi.unit_price,2)::text, qi.notes
		FROM quotation_items qi JOIN pr_items i ON i.organization_id=qi.organization_id AND i.id=qi.pr_item_id
		WHERE qi.quotation_id=$1 AND qi.organization_id=$2 ORDER BY i.line_no`, id, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	d := &Detail{Quotation: *q, Items: []Item{}}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.PRItemID, &it.LineNo, &it.Description, &it.Quantity, &it.Unit, &it.EstimatedPrice,
			&it.UnitPrice, &it.LineTotal, &it.Notes); err != nil {
			return nil, err
		}
		d.Items = append(d.Items, it)
	}
	return d, rows.Err()
}

// ---------- tulis ----------

type cleanItem struct {
	prItemID, price string
	notes           *string
}

func optional(in *string, max int) (*string, error) {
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

func optionalDate(in *string) (*string, error) {
	v, err := optional(in, 10)
	if err != nil || v == nil {
		return v, err
	}
	if _, perr := time.Parse("2006-01-02", *v); perr != nil {
		return nil, ErrInvalidInput
	}
	return v, nil
}

func cleanItems(in []ItemInput) ([]cleanItem, error) {
	if len(in) < 1 || len(in) > maxItems {
		return nil, ErrInvalidInput
	}
	seen := map[string]bool{}
	out := make([]cleanItem, 0, len(in))
	for _, it := range in {
		id := strings.ToLower(it.PRItemID)
		if !dbx.IsUUID(id) || seen[id] {
			return nil, ErrInvalidInput
		}
		seen[id] = true
		price, _, err := dbx.ParseDecimal(it.UnitPrice, 16, 2)
		if err != nil {
			return nil, ErrInvalidInput
		}
		notes, err := optional(it.Notes, 1000)
		if err != nil {
			return nil, err
		}
		out = append(out, cleanItem{id, price, notes})
	}
	return out, nil
}

// insertItems memasukkan baris; item yang bukan milik revision quotation ditolak oleh composite FK,
// tetapi diperiksa dulu agar pesan error jelas (422, bukan 500).
func insertItems(ctx context.Context, tx pgx.Tx, orgID, quotationID, revisionID string, items []cleanItem) error {
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.prItemID
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM pr_items WHERE organization_id=$1 AND revision_id=$2 AND id=ANY($3::uuid[])`,
		orgID, revisionID, ids).Scan(&n); err != nil {
		return err
	}
	if n != len(items) {
		return ErrInvalidInput
	}
	for _, it := range items {
		if _, err := tx.Exec(ctx, `INSERT INTO quotation_items (organization_id, quotation_id, revision_id, pr_item_id, unit_price, notes)
			VALUES ($1,$2,$3,$4,$5::numeric,$6)`, orgID, quotationID, revisionID, it.prItemID, it.price, it.notes); err != nil {
			return err
		}
	}
	return nil
}

type prState struct {
	status     string
	revisionNo int
	revisionID string
}

// lockPR mengunci baris PR dan membaca revision aktifnya.
func lockPR(ctx context.Context, tx pgx.Tx, orgID, prID string) (*prState, error) {
	var st prState
	err := tx.QueryRow(ctx, `SELECT p.status, p.current_revision_no, r.id
		FROM purchase_requests p JOIN pr_revisions r ON r.organization_id=p.organization_id AND r.purchase_request_id=p.id AND r.revision_no=p.current_revision_no
		WHERE p.id=$1 AND p.organization_id=$2 FOR UPDATE OF p`, prID, orgID).Scan(&st.status, &st.revisionNo, &st.revisionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &st, err
}

func (st *prState) live() bool { return st.status == "in_approval" || st.status == "approved" }

func (s *Service) Create(ctx context.Context, p auth.Principal, prID string, in CreateInput) (*Detail, error) {
	if !dbx.IsUUID(prID) {
		return nil, ErrNotFound
	}
	ref, err := optional(in.ReferenceNo, 100)
	if err != nil {
		return nil, err
	}
	valid, err := optionalDate(in.ValidUntil)
	if err != nil {
		return nil, err
	}
	notes, err := optional(in.Notes, 2000)
	if err != nil {
		return nil, err
	}
	items, err := cleanItems(in.Items)
	if err != nil {
		return nil, err
	}
	if !dbx.IsUUID(in.VendorID) {
		return nil, ErrInvalidInput
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	st, err := lockPR(ctx, tx, p.OrgID, prID)
	if err != nil {
		return nil, err
	}
	if !st.live() {
		return nil, ErrInvalidState
	}
	if err := requireActiveVendor(ctx, tx, p.OrgID, in.VendorID); err != nil {
		return nil, err
	}
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO quotations (organization_id, purchase_request_id, revision_id, vendor_id, reference_no, valid_until, notes, created_by)
		VALUES ($1,$2,$3,$4,$5,$6::date,$7,$8) RETURNING id`,
		p.OrgID, prID, st.revisionID, in.VendorID, ref, valid, notes, p.MembershipID).Scan(&id)
	if dbx.IsUniqueViolation(err) {
		return nil, ErrConflict
	}
	if err != nil {
		return nil, err
	}
	if err := insertItems(ctx, tx, p.OrgID, id, st.revisionID, items); err != nil {
		return nil, err
	}
	if err := record(ctx, tx, p, "quotation.create", id, map[string]any{
		"purchase_request_id": prID, "revision_no": st.revisionNo, "vendor_id": in.VendorID, "items": len(items)}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.Get(ctx, p.OrgID, id)
}

func requireActiveVendor(ctx context.Context, tx pgx.Tx, orgID, vendorID string) error {
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM vendors WHERE id=$1 AND organization_id=$2`, vendorID, orgID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && status != "active") {
		return ErrInvalidInput
	}
	return err
}

type locked struct {
	prID, revisionID, status, vendorID string
	revisionNo                         int
	pr                                 *prState
}

// lockQuotation mengunci PR lalu quotation (urutan tetap: PR dulu) dan memuat statusnya.
func lockQuotation(ctx context.Context, tx pgx.Tx, orgID, id string) (*locked, error) {
	if !dbx.IsUUID(id) {
		return nil, ErrNotFound
	}
	var l locked
	err := tx.QueryRow(ctx, `SELECT purchase_request_id FROM quotations WHERE id=$1 AND organization_id=$2`, id, orgID).Scan(&l.prID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if l.pr, err = lockPR(ctx, tx, orgID, l.prID); err != nil {
		return nil, err
	}
	err = tx.QueryRow(ctx, `SELECT q.revision_id, q.status, q.vendor_id, r.revision_no FROM quotations q
		JOIN pr_revisions r ON r.organization_id=q.organization_id AND r.id=q.revision_id
		WHERE q.id=$1 AND q.organization_id=$2 FOR UPDATE OF q`, id, orgID).Scan(&l.revisionID, &l.status, &l.vendorID, &l.revisionNo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &l, err
}

// editable: quotation received, PR masih hidup, dan quotation berada pada revision aktif.
func (l *locked) editable() bool {
	return l.status == StatusReceived && l.pr.live() && l.revisionID == l.pr.revisionID
}

func (s *Service) Update(ctx context.Context, p auth.Principal, id string, in UpdateInput) (*Detail, error) {
	ref, err := optional(in.ReferenceNo, 100)
	if err != nil {
		return nil, err
	}
	valid, err := optionalDate(in.ValidUntil)
	if err != nil {
		return nil, err
	}
	notes, err := optional(in.Notes, 2000)
	if err != nil {
		return nil, err
	}
	var items []cleanItem
	if in.Items != nil {
		if items, err = cleanItems(*in.Items); err != nil {
			return nil, err
		}
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	l, err := lockQuotation(ctx, tx, p.OrgID, id)
	if err != nil {
		return nil, err
	}
	if !l.editable() {
		return nil, ErrInvalidState
	}
	changed := []string{}
	set := func(col string, field string, val any) error {
		changed = append(changed, field)
		_, err := tx.Exec(ctx, `UPDATE quotations SET `+col+`=$2 WHERE id=$1`, id, val)
		return err
	}
	if in.ReferenceNo != nil {
		if err := set("reference_no", "reference_no", ref); err != nil {
			return nil, err
		}
	}
	if in.ValidUntil != nil {
		if err := set("valid_until", "valid_until", valid); err != nil {
			return nil, err
		}
	}
	if in.Notes != nil {
		if err := set("notes", "notes", notes); err != nil {
			return nil, err
		}
	}
	if in.Items != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM quotation_items WHERE quotation_id=$1`, id); err != nil {
			return nil, err
		}
		if err := insertItems(ctx, tx, p.OrgID, id, l.revisionID, items); err != nil {
			return nil, err
		}
		changed = append(changed, "items")
	}
	if len(changed) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE quotations SET updated_at=now() WHERE id=$1`, id); err != nil {
			return nil, err
		}
		if err := record(ctx, tx, p, "quotation.update", id, map[string]any{"fields": changed}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.Get(ctx, p.OrgID, id)
}

// Select menandai quotation sebagai terpilih; yang terpilih sebelumnya pada revision yang sama dilepas.
func (s *Service) Select(ctx context.Context, p auth.Principal, id, reason string) (*Detail, error) {
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 1 || n > 1000 {
		return nil, ErrInvalidInput
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	l, err := lockQuotation(ctx, tx, p.OrgID, id)
	if err != nil {
		return nil, err
	}
	if !l.editable() {
		return nil, ErrInvalidState
	}
	if err := requireActiveVendor(ctx, tx, p.OrgID, l.vendorID); err != nil {
		return nil, err
	}
	var previous *string
	err = tx.QueryRow(ctx, `UPDATE quotations SET status='received', selection_reason=NULL, selected_at=NULL, selected_by=NULL, updated_at=now()
		WHERE revision_id=$1 AND status='selected' RETURNING id`, l.revisionID).Scan(&previous)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE quotations SET status='selected', selection_reason=$2, selected_at=now(), selected_by=$3, updated_at=now()
		WHERE id=$1`, id, reason, p.MembershipID); err != nil {
		return nil, err
	}
	if err := record(ctx, tx, p, "quotation.select", id, map[string]any{
		"purchase_request_id": l.prID, "reason": reason, "replaced": previous}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.Get(ctx, p.OrgID, id)
}

func (s *Service) Unselect(ctx context.Context, p auth.Principal, id string) (*Detail, error) {
	return s.transition(ctx, p, id, "quotation.unselect", StatusSelected, `UPDATE quotations SET status='received', selection_reason=NULL,
		selected_at=NULL, selected_by=NULL, updated_at=now() WHERE id=$1`)
}

func (s *Service) Withdraw(ctx context.Context, p auth.Principal, id string) (*Detail, error) {
	return s.transition(ctx, p, id, "quotation.withdraw", StatusReceived, `UPDATE quotations SET status='withdrawn', updated_at=now() WHERE id=$1`)
}

// transition: pindah status dari `from`; tidak membutuhkan PR hidup (untuk merapikan data lama).
func (s *Service) transition(ctx context.Context, p auth.Principal, id, action, from, sql string) (*Detail, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	l, err := lockQuotation(ctx, tx, p.OrgID, id)
	if err != nil {
		return nil, err
	}
	if l.status != from {
		return nil, ErrInvalidState
	}
	if _, err := tx.Exec(ctx, sql, id); err != nil {
		return nil, err
	}
	if err := record(ctx, tx, p, action, id, map[string]any{"purchase_request_id": l.prID}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.Get(ctx, p.OrgID, id)
}

func record(ctx context.Context, tx pgx.Tx, p auth.Principal, action, id string, meta map[string]any) error {
	return audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: action, EntityType: "quotation", EntityID: id, Metadata: meta})
}
