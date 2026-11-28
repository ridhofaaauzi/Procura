// Package po: Purchase Order (FR-PO-*). Satu PO = satu vendor dengan item dari satu PR yang sudah approved;
// satu PR dapat menghasilkan banyak PO selama kuantitas kumulatif per item tidak melebihi kuantitas PR.
// Draft menahan kuantitas; issue memberi nomor, membekukan PO, dan memindahkan nilainya dari reservation PR
// ke used; cancel mengembalikan kuantitas dan budget. Operasi tulis mengunci baris PR (serial per PR).
package po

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

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/modules/budget"
	"github.com/procura/procura/backend/internal/modules/notification"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
	"github.com/procura/procura/backend/internal/platform/docnum"
)

var (
	ErrNotFound     = errors.New("data tidak ditemukan")
	ErrInvalidInput = errors.New("input tidak valid")
	ErrInvalidState = errors.New("status tidak mengizinkan aksi ini")
	ErrQuantity     = errors.New("kuantitas melebihi sisa kuantitas PR")
	ErrBudget       = errors.New("budget tidak dapat dikonsumsi")
)

const (
	StatusDraft     = "draft"
	StatusIssued    = "issued"
	StatusCancelled = "cancelled"
	maxItems        = 200
	refPR           = "pr_revision"
	docPO           = "purchase_order"
)

type Service struct {
	db     *pgxpool.Pool
	budget *budget.Service
	notify *notification.Service
	now    func() time.Time
}

func NewService(db *pgxpool.Pool, b *budget.Service, n *notification.Service) *Service {
	return &Service{db: db, budget: b, notify: n, now: time.Now}
}

type PO struct {
	ID                string     `json:"id"`
	Number            *string    `json:"number"`
	Status            string     `json:"status"`
	PurchaseRequestID string     `json:"purchase_request_id"`
	PRNumber          *string    `json:"pr_number"`
	RevisionNo        int        `json:"revision_no"`
	VendorID          string     `json:"vendor_id"`
	VendorName        string     `json:"vendor_name"`
	QuotationID       *string    `json:"quotation_id"`
	ExpectedDelivery  *string    `json:"expected_delivery"`
	Notes             *string    `json:"notes"`
	TotalAmount       string     `json:"total_amount"`
	ItemCount         int        `json:"item_count"`
	IssuedAt          *time.Time `json:"issued_at"`
	CancelledAt       *time.Time `json:"cancelled_at"`
	CancelReason      *string    `json:"cancel_reason"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type Item struct {
	PRItemID    string  `json:"pr_item_id"`
	LineNo      int     `json:"line_no"`
	Description string  `json:"description"`
	Unit        string  `json:"unit"`
	Quantity    string  `json:"quantity"`
	UnitPrice   string  `json:"unit_price"`
	LineTotal   string  `json:"line_total"`
	PRQuantity  string  `json:"pr_quantity"`
	PRUnitPrice string  `json:"pr_estimated_unit_price"`
	Notes       *string `json:"notes"`
}

type Detail struct {
	PO
	Items []Item `json:"items"`
}

type ItemInput struct {
	PRItemID  string      `json:"pr_item_id"`
	Quantity  json.Number `json:"quantity"`
	UnitPrice json.Number `json:"unit_price"`
	Notes     *string     `json:"notes"`
}

type CreateInput struct {
	VendorID         string      `json:"vendor_id"`
	QuotationID      *string     `json:"quotation_id"`
	ExpectedDelivery *string     `json:"expected_delivery"`
	Notes            *string     `json:"notes"`
	Items            []ItemInput `json:"items"`
}

// UpdateInput: field yang tidak dikirim tidak diubah; string kosong mengosongkan field opsional;
// Items (bila dikirim) mengganti seluruh baris. Hanya untuk PO draft.
type UpdateInput struct {
	VendorID         *string      `json:"vendor_id"`
	QuotationID      *string      `json:"quotation_id"`
	ExpectedDelivery *string      `json:"expected_delivery"`
	Notes            *string      `json:"notes"`
	Items            *[]ItemInput `json:"items"`
}

type Filter struct {
	VendorID, Status, PRID, Q string
	Limit                     int
	Cursor                    string
}

type Page struct {
	Items      []PO   `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

type OrderLine struct {
	PRItemID          string `json:"pr_item_id"`
	LineNo            int    `json:"line_no"`
	Description       string `json:"description"`
	Unit              string `json:"unit"`
	Quantity          string `json:"quantity"`
	OrderedQuantity   string `json:"ordered_quantity"` // PO draft + issued
	IssuedQuantity    string `json:"issued_quantity"`
	RemainingQuantity string `json:"remaining_quantity"`
}

type OrderStatus struct {
	Lines        []OrderLine `json:"lines"`
	FullyOrdered bool        `json:"fully_ordered"`
}

// ---------- baca ----------

const cols = `o.id, o.number, o.status, o.purchase_request_id, p.number, r.revision_no, o.vendor_id, v.name, o.quotation_id,
	o.expected_delivery::text, o.notes,
	COALESCE((SELECT SUM(ROUND(i.quantity*i.unit_price,2)) FROM po_items i WHERE i.purchase_order_id=o.id),0)::text,
	(SELECT count(*) FROM po_items i WHERE i.purchase_order_id=o.id),
	o.issued_at, o.cancelled_at, o.cancel_reason, o.created_at, o.updated_at`
const from = ` FROM purchase_orders o
	JOIN purchase_requests p ON p.organization_id=o.organization_id AND p.id=o.purchase_request_id
	JOIN pr_revisions r ON r.organization_id=o.organization_id AND r.id=o.revision_id
	JOIN vendors v ON v.organization_id=o.organization_id AND v.id=o.vendor_id`

func scan(row pgx.Row) (*PO, error) {
	var o PO
	err := row.Scan(&o.ID, &o.Number, &o.Status, &o.PurchaseRequestID, &o.PRNumber, &o.RevisionNo, &o.VendorID, &o.VendorName,
		&o.QuotationID, &o.ExpectedDelivery, &o.Notes, &o.TotalAmount, &o.ItemCount, &o.IssuedAt, &o.CancelledAt, &o.CancelReason,
		&o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &o, nil
}

func (s *Service) List(ctx context.Context, orgID string, f Filter) (*Page, error) {
	if f.Status != "" && f.Status != StatusDraft && f.Status != StatusIssued && f.Status != StatusCancelled {
		return nil, ErrInvalidInput
	}
	for _, id := range []string{f.VendorID, f.PRID} {
		if id != "" && !dbx.IsUUID(id) {
			return nil, ErrInvalidInput
		}
	}
	limit := dbx.ClampLimit(f.Limit)
	where := []string{"o.organization_id=$1"}
	args := []any{orgID}
	add := func(cond string, v ...any) {
		for _, x := range v {
			args = append(args, x)
			cond = strings.Replace(cond, "?", "$"+strconv.Itoa(len(args)), 1)
		}
		where = append(where, cond)
	}
	if f.VendorID != "" {
		add("o.vendor_id=?", f.VendorID)
	}
	if f.PRID != "" {
		add("o.purchase_request_id=?", f.PRID)
	}
	if f.Status != "" {
		add("o.status=?", f.Status)
	}
	if q := escapeLike(f.Q); q != "" {
		add("(o.number ILIKE '%'||?||'%' OR p.number ILIKE '%'||?||'%')", q, q)
	}
	if f.Cursor != "" {
		parts, ok := dbx.DecodeCursor(f.Cursor, 2)
		ts, err := time.Parse(time.RFC3339Nano, first(parts))
		if !ok || err != nil || !dbx.IsUUID(parts[1]) {
			return nil, ErrInvalidInput
		}
		add("(o.created_at, o.id) < (?, ?::uuid)", ts, parts[1])
	}
	query := `SELECT ` + cols + from + ` WHERE ` + strings.Join(where, " AND ") +
		` ORDER BY o.created_at DESC, o.id DESC LIMIT ` + strconv.Itoa(limit+1)
	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := &Page{Items: []PO{}}
	for rows.Next() {
		o, err := scan(rows)
		if err != nil {
			return nil, err
		}
		page.Items = append(page.Items, *o)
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

func first(p []string) string {
	if len(p) > 0 {
		return p[0]
	}
	return ""
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(s))
}

// PRExists: 404 untuk daftar/ringkasan per PR bila PR tidak ada pada organisasi.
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
	o, err := scan(s.db.QueryRow(ctx, `SELECT `+cols+from+` WHERE o.id=$1 AND o.organization_id=$2`, id, orgID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT i.id, x.line_no, i.description, i.unit, x.quantity::text, x.unit_price::text,
		ROUND(x.quantity*x.unit_price,2)::text, i.quantity::text, i.unit_price::text, x.notes
		FROM po_items x JOIN pr_items i ON i.organization_id=x.organization_id AND i.id=x.pr_item_id
		WHERE x.purchase_order_id=$1 AND x.organization_id=$2 ORDER BY x.line_no`, id, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	d := &Detail{PO: *o, Items: []Item{}}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.PRItemID, &it.LineNo, &it.Description, &it.Unit, &it.Quantity, &it.UnitPrice, &it.LineTotal,
			&it.PRQuantity, &it.PRUnitPrice, &it.Notes); err != nil {
			return nil, err
		}
		d.Items = append(d.Items, it)
	}
	return d, rows.Err()
}

// OrderStatus: kuantitas PR yang sudah/ belum dipesan per item pada revision aktif.
func (s *Service) OrderStatus(ctx context.Context, orgID, prID string) (*OrderStatus, error) {
	if err := s.PRExists(ctx, orgID, prID); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT i.id, i.line_no, i.description, i.unit, i.quantity::text,
		COALESCE(SUM(x.quantity) FILTER (WHERE o.status<>'cancelled'),0::numeric(18,3))::text,
		COALESCE(SUM(x.quantity) FILTER (WHERE o.status='issued'),0::numeric(18,3))::text,
		(i.quantity - COALESCE(SUM(x.quantity) FILTER (WHERE o.status<>'cancelled'),0::numeric(18,3)))::text
		FROM purchase_requests p
		JOIN pr_revisions r ON r.organization_id=p.organization_id AND r.purchase_request_id=p.id AND r.revision_no=p.current_revision_no
		JOIN pr_items i ON i.organization_id=r.organization_id AND i.revision_id=r.id
		LEFT JOIN po_items x ON x.organization_id=i.organization_id AND x.pr_item_id=i.id
		LEFT JOIN purchase_orders o ON o.organization_id=x.organization_id AND o.id=x.purchase_order_id
		WHERE p.id=$1 AND p.organization_id=$2
		GROUP BY i.id, i.line_no, i.description, i.unit, i.quantity ORDER BY i.line_no`, prID, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &OrderStatus{Lines: []OrderLine{}, FullyOrdered: true}
	for rows.Next() {
		var l OrderLine
		if err := rows.Scan(&l.PRItemID, &l.LineNo, &l.Description, &l.Unit, &l.Quantity, &l.OrderedQuantity, &l.IssuedQuantity, &l.RemainingQuantity); err != nil {
			return nil, err
		}
		if strings.Trim(l.RemainingQuantity, "0.") != "" {
			out.FullyOrdered = false
		}
		out.Lines = append(out.Lines, l)
	}
	if len(out.Lines) == 0 {
		out.FullyOrdered = false
	}
	return out, rows.Err()
}

// ---------- validasi input ----------

type cleanItem struct {
	prItemID, qty, price string
	notes                *string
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

func optionalUUID(in *string) (*string, error) {
	v, err := optional(in, 36)
	if err != nil || v == nil {
		return v, err
	}
	if !dbx.IsUUID(*v) {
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
		qty, zero, err := dbx.ParseDecimal(it.Quantity, 15, 3)
		if err != nil || zero {
			return nil, ErrInvalidInput
		}
		price, _, err := dbx.ParseDecimal(it.UnitPrice, 16, 2)
		if err != nil {
			return nil, ErrInvalidInput
		}
		notes, err := optional(it.Notes, 1000)
		if err != nil {
			return nil, err
		}
		out = append(out, cleanItem{id, qty, price, notes})
	}
	return out, nil
}

// ---------- penguncian ----------

type prState struct {
	status, revisionID, departmentID string
	revisionNo                       int
}

func lockPR(ctx context.Context, tx pgx.Tx, orgID, prID string) (*prState, error) {
	var st prState
	err := tx.QueryRow(ctx, `SELECT p.status, r.id, p.department_id, p.current_revision_no
		FROM purchase_requests p JOIN pr_revisions r ON r.organization_id=p.organization_id AND r.purchase_request_id=p.id AND r.revision_no=p.current_revision_no
		WHERE p.id=$1 AND p.organization_id=$2 FOR UPDATE OF p`, prID, orgID).Scan(&st.status, &st.revisionID, &st.departmentID, &st.revisionNo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &st, err
}

type locked struct {
	prID, revisionID, status, vendorID string
	quotationID, number                *string
	pr                                 *prState
}

// lockPO mengunci PR lalu PO (urutan tetap: PR dulu).
func lockPO(ctx context.Context, tx pgx.Tx, orgID, id string) (*locked, error) {
	if !dbx.IsUUID(id) {
		return nil, ErrNotFound
	}
	var l locked
	err := tx.QueryRow(ctx, `SELECT purchase_request_id FROM purchase_orders WHERE id=$1 AND organization_id=$2`, id, orgID).Scan(&l.prID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if l.pr, err = lockPR(ctx, tx, orgID, l.prID); err != nil {
		return nil, err
	}
	err = tx.QueryRow(ctx, `SELECT revision_id, status, vendor_id, quotation_id, number FROM purchase_orders
		WHERE id=$1 AND organization_id=$2 FOR UPDATE`, id, orgID).Scan(&l.revisionID, &l.status, &l.vendorID, &l.quotationID, &l.number)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &l, err
}

func requireActiveVendor(ctx context.Context, tx pgx.Tx, orgID, vendorID string) error {
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM vendors WHERE id=$1 AND organization_id=$2`, vendorID, orgID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && status != "active") {
		return ErrInvalidInput
	}
	return err
}

// requireQuotation: quotation rujukan harus aktif dan milik revision dan vendor yang sama.
func requireQuotation(ctx context.Context, tx pgx.Tx, orgID, quotationID, revisionID, vendorID string) error {
	var qRev, qVendor, status string
	err := tx.QueryRow(ctx, `SELECT revision_id, vendor_id, status FROM quotations WHERE id=$1 AND organization_id=$2`,
		quotationID, orgID).Scan(&qRev, &qVendor, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidInput
	}
	if err != nil {
		return err
	}
	if qRev != revisionID || qVendor != vendorID || status == "withdrawn" {
		return ErrInvalidInput
	}
	return nil
}

// checkQuantities memastikan setiap item ada pada revision dan tidak melebihi sisa kuantitas PR (FR-PO-04),
// tidak menghitung PO `excludePO` (untuk pembaruan draft). Dipanggil saat baris PR terkunci.
func checkQuantities(ctx context.Context, tx pgx.Tx, orgID, revisionID, excludePO string, items []cleanItem) error {
	var excl any
	if excludePO != "" {
		excl = excludePO
	}
	for _, it := range items {
		var ok bool
		err := tx.QueryRow(ctx, `SELECT i.quantity - COALESCE((SELECT SUM(x.quantity) FROM po_items x
				JOIN purchase_orders o ON o.organization_id=x.organization_id AND o.id=x.purchase_order_id
				WHERE x.pr_item_id=i.id AND o.status<>'cancelled' AND ($2::uuid IS NULL OR o.id<>$2::uuid)),0) >= $3::numeric
			FROM pr_items i WHERE i.id=$1 AND i.revision_id=$4 AND i.organization_id=$5`,
			it.prItemID, excl, it.qty, revisionID, orgID).Scan(&ok)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidInput // item bukan milik revision PR ini
		}
		if err != nil {
			return err
		}
		if !ok {
			return ErrQuantity
		}
	}
	return nil
}

func insertItems(ctx context.Context, tx pgx.Tx, orgID, poID, revisionID string, items []cleanItem) error {
	for i, it := range items {
		if _, err := tx.Exec(ctx, `INSERT INTO po_items (organization_id, purchase_order_id, revision_id, pr_item_id, line_no, quantity, unit_price, notes)
			VALUES ($1,$2,$3,$4,$5,$6::numeric,$7::numeric,$8)`, orgID, poID, revisionID, it.prItemID, i+1, it.qty, it.price, it.notes); err != nil {
			return err
		}
	}
	return nil
}

// ---------- tulis ----------

func (s *Service) Create(ctx context.Context, p auth.Principal, prID string, in CreateInput) (*Detail, error) {
	if !dbx.IsUUID(prID) {
		return nil, ErrNotFound
	}
	if !dbx.IsUUID(in.VendorID) {
		return nil, ErrInvalidInput
	}
	quotationID, err := optionalUUID(in.QuotationID)
	if err != nil {
		return nil, err
	}
	delivery, err := optionalDate(in.ExpectedDelivery)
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
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	st, err := lockPR(ctx, tx, p.OrgID, prID)
	if err != nil {
		return nil, err
	}
	if st.status != "approved" {
		return nil, ErrInvalidState
	}
	if err := requireActiveVendor(ctx, tx, p.OrgID, in.VendorID); err != nil {
		return nil, err
	}
	if quotationID != nil {
		if err := requireQuotation(ctx, tx, p.OrgID, *quotationID, st.revisionID, in.VendorID); err != nil {
			return nil, err
		}
	}
	if err := checkQuantities(ctx, tx, p.OrgID, st.revisionID, "", items); err != nil {
		return nil, err
	}
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO purchase_orders (organization_id, purchase_request_id, revision_id, vendor_id, quotation_id,
			expected_delivery, notes, created_by)
		VALUES ($1,$2,$3,$4,$5,$6::date,$7,$8) RETURNING id`,
		p.OrgID, prID, st.revisionID, in.VendorID, quotationID, delivery, notes, p.MembershipID).Scan(&id); err != nil {
		return nil, err
	}
	if err := insertItems(ctx, tx, p.OrgID, id, st.revisionID, items); err != nil {
		return nil, err
	}
	if err := record(ctx, tx, p, "po.create", id, map[string]any{
		"purchase_request_id": prID, "vendor_id": in.VendorID, "items": len(items)}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.Get(ctx, p.OrgID, id)
}

func (s *Service) Update(ctx context.Context, p auth.Principal, id string, in UpdateInput) (*Detail, error) {
	if in.VendorID != nil && !dbx.IsUUID(*in.VendorID) {
		return nil, ErrInvalidInput
	}
	quotationID, err := optionalUUID(in.QuotationID)
	if err != nil {
		return nil, err
	}
	delivery, err := optionalDate(in.ExpectedDelivery)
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
	l, err := lockPO(ctx, tx, p.OrgID, id)
	if err != nil {
		return nil, err
	}
	if l.status != StatusDraft || l.pr.status != "approved" {
		return nil, ErrInvalidState
	}
	vendorID, quotation := l.vendorID, l.quotationID
	if in.VendorID != nil {
		vendorID = *in.VendorID
	}
	if in.QuotationID != nil {
		quotation = quotationID
	}
	if in.VendorID != nil && vendorID != l.vendorID {
		if err := requireActiveVendor(ctx, tx, p.OrgID, vendorID); err != nil {
			return nil, err
		}
	}
	if quotation != nil {
		if err := requireQuotation(ctx, tx, p.OrgID, *quotation, l.revisionID, vendorID); err != nil {
			return nil, err
		}
	}
	changed := []string{}
	if in.VendorID != nil && vendorID != l.vendorID {
		changed = append(changed, "vendor_id")
	}
	if in.QuotationID != nil {
		changed = append(changed, "quotation_id")
	}
	if in.ExpectedDelivery != nil {
		changed = append(changed, "expected_delivery")
	}
	if in.Notes != nil {
		changed = append(changed, "notes")
	}
	if in.Items != nil {
		if err := checkQuantities(ctx, tx, p.OrgID, l.revisionID, id, items); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM po_items WHERE purchase_order_id=$1`, id); err != nil {
			return nil, err
		}
		if err := insertItems(ctx, tx, p.OrgID, id, l.revisionID, items); err != nil {
			return nil, err
		}
		changed = append(changed, "items")
	}
	if len(changed) > 0 {
		// vendor dan quotation diubah bersamaan dalam satu UPDATE agar composite FK konsisten
		deliveryArg, notesArg, err := currentOptional(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if in.ExpectedDelivery != nil {
			deliveryArg = delivery
		}
		if in.Notes != nil {
			notesArg = notes
		}
		if _, err := tx.Exec(ctx, `UPDATE purchase_orders SET vendor_id=$2, quotation_id=$3, expected_delivery=$4::date, notes=$5, updated_at=now()
			WHERE id=$1`, id, vendorID, quotation, deliveryArg, notesArg); err != nil {
			return nil, err
		}
		if err := record(ctx, tx, p, "po.update", id, map[string]any{"fields": changed}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.Get(ctx, p.OrgID, id)
}

func currentOptional(ctx context.Context, tx pgx.Tx, id string) (delivery, notes *string, err error) {
	err = tx.QueryRow(ctx, `SELECT expected_delivery::text, notes FROM purchase_orders WHERE id=$1`, id).Scan(&delivery, &notes)
	return
}

// Issue memberi nomor, membekukan PO, dan mengonsumsi nilainya dari reservation PR (reserved -> used).
// Gagal budget membatalkan seluruh issue; PO tetap draft.
func (s *Service) Issue(ctx context.Context, p auth.Principal, id string) (*Detail, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	l, err := lockPO(ctx, tx, p.OrgID, id)
	if err != nil {
		return nil, err
	}
	if l.status != StatusDraft || l.pr.status != "approved" {
		return nil, ErrInvalidState
	}
	if err := requireActiveVendor(ctx, tx, p.OrgID, l.vendorID); err != nil {
		return nil, err
	}
	var count int
	var total string
	if err := tx.QueryRow(ctx, `SELECT count(*), COALESCE(SUM(ROUND(quantity*unit_price,2)),0)::text FROM po_items WHERE purchase_order_id=$1`, id).
		Scan(&count, &total); err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, ErrInvalidInput
	}
	number, err := docnum.Next(ctx, tx, p.OrgID, "PO", s.now().UTC().Year())
	if err != nil {
		return nil, err
	}
	if strings.Trim(total, "0.") != "" {
		if err := s.budget.Consume(ctx, tx, budget.ConsumeInput{Principal: p, RefType: refPR, RefID: l.revisionID,
			Amount: json.Number(total), DocType: docPO, DocID: id}); err != nil {
			if errors.Is(err, budget.ErrInsufficient) || errors.Is(err, budget.ErrNoReservation) {
				return nil, fmt.Errorf("%w: %v", ErrBudget, err)
			}
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE purchase_orders SET status='issued', number=$2, issued_at=now(), issued_by=$3, updated_at=now() WHERE id=$1`,
		id, number, p.MembershipID); err != nil {
		return nil, err
	}
	if err := record(ctx, tx, p, "po.issue", id, map[string]any{"number": number, "total_amount": total, "purchase_request_id": l.prID}); err != nil {
		return nil, err
	}
	if err := s.notifyRequester(ctx, tx, p, l, id, "po.issued", "PO diterbitkan: "+number,
		func(pr, vendor string) string {
			return fmt.Sprintf("PO %s untuk %s telah diterbitkan ke vendor %s senilai %s.", number, pr, vendor, total)
		}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.Get(ctx, p.OrgID, id)
}

// Cancel membatalkan PO draft atau issued; PO issued mengembalikan budget yang dikonsumsinya (used -> reserved).
// Kuantitas otomatis kembali tersedia karena PO cancelled tidak dihitung.
func (s *Service) Cancel(ctx context.Context, p auth.Principal, id, reason string) (*Detail, error) {
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 1 || n > 1000 {
		return nil, ErrInvalidInput
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	l, err := lockPO(ctx, tx, p.OrgID, id)
	if err != nil {
		return nil, err
	}
	if l.status != StatusDraft && l.status != StatusIssued {
		return nil, ErrInvalidState
	}
	if l.status == StatusIssued {
		if err := s.budget.RestoreByDocument(ctx, tx, p, docPO, id); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE purchase_orders SET status='cancelled', cancel_reason=$2, cancelled_at=now(), cancelled_by=$3, updated_at=now()
		WHERE id=$1`, id, reason, p.MembershipID); err != nil {
		return nil, err
	}
	if err := record(ctx, tx, p, "po.cancel", id, map[string]any{"from_status": l.status, "reason": reason, "purchase_request_id": l.prID}); err != nil {
		return nil, err
	}
	if l.status == StatusIssued { // PO draft belum diketahui pemohon; tidak perlu diberi tahu
		if err := s.notifyRequester(ctx, tx, p, l, id, "po.cancelled", "PO dibatalkan: "+deref(l.number),
			func(pr, vendor string) string {
				return fmt.Sprintf("PO %s untuk %s ke vendor %s dibatalkan. Alasan: %s.", deref(l.number), pr, vendor, reason)
			}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.Get(ctx, p.OrgID, id)
}

func record(ctx context.Context, tx pgx.Tx, p auth.Principal, action, id string, meta map[string]any) error {
	return audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: action, EntityType: "purchase_order", EntityID: id, Metadata: meta})
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// notifyRequester memberi tahu pemohon PR tentang PO miliknya; body(prLabel, vendor) membentuk isi pesan.
func (s *Service) notifyRequester(ctx context.Context, tx pgx.Tx, p auth.Principal, l *locked, poID, typ, title string, body func(pr, vendor string) string) error {
	var requester, prNumber, prTitle, vendor string
	err := tx.QueryRow(ctx, `SELECT pr.requester_membership_id, COALESCE(pr.number,''), r.title, v.name
		FROM purchase_requests pr
		JOIN pr_revisions r ON r.organization_id=pr.organization_id AND r.id=$3
		JOIN vendors v ON v.organization_id=pr.organization_id AND v.id=$4
		WHERE pr.id=$1 AND pr.organization_id=$2`, l.prID, p.OrgID, l.revisionID, l.vendorID).Scan(&requester, &prNumber, &prTitle, &vendor)
	if err != nil {
		return err
	}
	return s.notify.Notify(ctx, tx, p.OrgID, []string{requester}, notification.Message{
		Type: typ, Title: title, Body: body(fmt.Sprintf("PR %s \"%s\"", prNumber, prTitle), vendor),
		EntityType: "purchase_order", EntityID: poID})
}
