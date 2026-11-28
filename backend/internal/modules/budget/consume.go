package budget

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
)

var ErrNoReservation = errors.New("PR ini tidak memiliki reservation budget")

type ConsumeInput struct {
	Principal auth.Principal
	RefType   string // referensi reservation, mis. "pr_revision"
	RefID     string
	Amount    json.Number
	DocType   string // dokumen yang mengonsumsi, mis. "purchase_order"
	DocID     string
}

// Consume memindahkan Amount dari reserved ke used pada seluruh budget yang direservasi untuk referensi tersebut
// (departemen dan, bila ada, organisasi). Gagal dengan ErrInsufficient bila melebihi sisa reservation.
// Dipanggil dalam transaksi pemanggil; baris budget dikunci dengan urutan tetap (organisasi dulu).
func (s *Service) Consume(ctx context.Context, tx pgx.Tx, in ConsumeInput) error {
	p := in.Principal
	amount, zero, err := parseMoney(in.Amount)
	if err != nil || zero || in.RefType == "" || !dbx.IsUUID(in.RefID) || in.DocType == "" || !dbx.IsUUID(in.DocID) {
		return ErrInvalidInput
	}
	ids, err := lockReserved(ctx, tx, p.OrgID, in.RefType, in.RefID)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return ErrNoReservation
	}
	for _, id := range ids {
		// sisa reservation referensi ini = reserve + restore - release - consume
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(CASE type WHEN 'reserve' THEN amount WHEN 'restore' THEN amount ELSE -amount END),0) >= $4::numeric
			FROM budget_transactions WHERE budget_id=$1 AND reference_type=$2 AND reference_id=$3`,
			id, in.RefType, in.RefID, amount).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return ErrInsufficient
		}
		if _, err := tx.Exec(ctx, `UPDATE budgets SET reserved_amount=reserved_amount-$2::numeric, used_amount=used_amount+$2::numeric,
			updated_at=now() WHERE id=$1`, id, amount); err != nil {
			return err
		}
		if err := insertTxDoc(ctx, tx, p, id, "consume", amount, in.RefType, in.RefID, in.DocType, in.DocID); err != nil {
			return err
		}
	}
	return audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "budget.consume", EntityType: "budget", EntityID: ids[len(ids)-1],
		Metadata: map[string]any{"amount": amount, "reference_type": in.RefType, "reference_id": in.RefID,
			"document_type": in.DocType, "document_id": in.DocID}})
}

// RestoreByDocument membalik konsumsi sebuah dokumen (used kembali menjadi reserved), mis. saat PO dibatalkan.
// Idempoten: yang sudah dikembalikan tidak diubah lagi; dokumen yang tidak pernah mengonsumsi tidak berefek.
func (s *Service) RestoreByDocument(ctx context.Context, tx pgx.Tx, p auth.Principal, docType, docID string) error {
	if docType == "" || !dbx.IsUUID(docID) {
		return ErrInvalidInput
	}
	rows, err := tx.Query(ctx, `SELECT b.id, t.reference_type, t.reference_id,
			SUM(CASE t.type WHEN 'consume' THEN t.amount ELSE -t.amount END)::text
		FROM budget_transactions t JOIN budgets b ON b.organization_id=t.organization_id AND b.id=t.budget_id
		WHERE t.organization_id=$1 AND t.document_type=$2 AND t.document_id=$3 AND t.type IN ('consume','restore')
		GROUP BY b.id, b.department_id, t.reference_type, t.reference_id
		ORDER BY b.department_id NULLS FIRST, b.id`, p.OrgID, docType, docID)
	if err != nil {
		return err
	}
	type item struct{ id, refType, refID, net string }
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.refType, &it.refID, &it.net); err != nil {
			rows.Close()
			return err
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	restored := map[string]string{}
	var last string
	for _, it := range items {
		if strings.Trim(it.net, "0.") == "" {
			continue
		}
		// kunci baris budget sebelum mengubah saldo (urutan sama dengan Consume)
		if _, err := tx.Exec(ctx, `SELECT 1 FROM budgets WHERE id=$1 FOR UPDATE`, it.id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE budgets SET used_amount=used_amount-$2::numeric, reserved_amount=reserved_amount+$2::numeric,
			updated_at=now() WHERE id=$1`, it.id, it.net); err != nil {
			return err
		}
		if err := insertTxDoc(ctx, tx, p, it.id, "restore", it.net, it.refType, it.refID, docType, docID); err != nil {
			return err
		}
		restored[it.id], last = it.net, it.id
	}
	if len(restored) == 0 {
		return nil
	}
	return audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "budget.restore", EntityType: "budget", EntityID: last,
		Metadata: map[string]any{"document_type": docType, "document_id": docID, "restored": restored}})
}

// lockReserved mengunci budget yang pernah direservasi untuk referensi, dengan urutan tetap.
func lockReserved(ctx context.Context, tx pgx.Tx, orgID, refType, refID string) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT b.id FROM budgets b WHERE b.organization_id=$1 AND b.id IN
		(SELECT budget_id FROM budget_transactions WHERE organization_id=$1 AND reference_type=$2 AND reference_id=$3 AND type='reserve')
		ORDER BY b.department_id NULLS FIRST, b.id FOR UPDATE OF b`, orgID, refType, refID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
