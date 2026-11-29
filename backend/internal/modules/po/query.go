package po

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/procura/procura/backend/internal/platform/dbx"
)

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
