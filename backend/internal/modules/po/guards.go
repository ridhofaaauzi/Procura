package po

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/procura/procura/backend/internal/platform/dbx"
)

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
