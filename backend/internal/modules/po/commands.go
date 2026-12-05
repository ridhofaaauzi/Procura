package po

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/modules/budget"
	"github.com/procura/procura/backend/internal/modules/notification"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
	"github.com/procura/procura/backend/internal/platform/docnum"
)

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
	// TBD-03: begitu seluruh kuantitas PR tercakup PO terbit, sisa reservation (estimasi dikurangi nilai PO) tidak dapat
	// dipakai siapa pun lagi, jadi dilepas otomatis ke budget tersedia (tercatat di ledger sebagai "release").
	released, err := s.releaseIfFullyOrdered(ctx, tx, p, l)
	if err != nil {
		return nil, err
	}
	if err := record(ctx, tx, p, "po.issue", id, map[string]any{"number": number, "total_amount": total, "purchase_request_id": l.prID,
		"reservation_released": released}); err != nil {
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

// releaseIfFullyOrdered melepas sisa reservation PR bila setiap item PR sudah tercakup seluruhnya oleh PO berstatus issued.
// Dipanggil setelah PO ini berstatus issued di transaksi yang sama. Idempoten; mengembalikan true bila pelepasan dijalankan.
func (s *Service) releaseIfFullyOrdered(ctx context.Context, tx pgx.Tx, p auth.Principal, l *locked) (bool, error) {
	var covered bool
	if err := tx.QueryRow(ctx, `SELECT NOT EXISTS (
			SELECT 1 FROM pr_items i
			WHERE i.organization_id=$1 AND i.revision_id=$2
			  AND i.quantity > COALESCE((SELECT SUM(pi.quantity) FROM po_items pi
					JOIN purchase_orders o ON o.organization_id=pi.organization_id AND o.id=pi.purchase_order_id
					WHERE o.status='issued' AND pi.pr_item_id=i.id AND pi.organization_id=$1), 0))`,
		p.OrgID, l.revisionID).Scan(&covered); err != nil {
		return false, err
	}
	if !covered {
		return false, nil
	}
	if err := s.budget.ReleaseAll(ctx, tx, p, refPR, l.revisionID); err != nil {
		if errors.Is(err, budget.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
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
		var hasActiveGRN bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM goods_receipts
			WHERE organization_id=$1 AND purchase_order_id=$2 AND status='recorded'
		)`, p.OrgID, id).Scan(&hasActiveGRN); err != nil {
			return nil, err
		}
		if hasActiveGRN {
			return nil, ErrInvalidState
		}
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
