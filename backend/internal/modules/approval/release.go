package approval

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/procura/procura/backend/internal/modules/budget"
	"github.com/procura/procura/backend/internal/modules/notification"
	"github.com/procura/procura/backend/internal/platform/auth"
)

// RefPRRevision: referensi ledger budget untuk reservation yang dibuat saat approval akhir (lihat Reserve di engine.go).
const RefPRRevision = "pr_revision"

// ReleaseApprovedPR melepas seluruh sisa reservation PR yang dibatalkan setelah Approved (TBD-04 -> TBD-03), lalu memberi tahu
// pemegang po.manage agar tidak memesan PR yang sudah batal. Dipanggil dalam transaksi pemanggil dengan baris PR sudah terkunci.
// Idempoten terhadap reservation yang tidak pernah ada (mis. data lama).
func (s *Service) ReleaseApprovedPR(ctx context.Context, tx pgx.Tx, p auth.Principal, prID, revisionID string, cancelledDraftPOs int) error {
	if err := s.budget.ReleaseAll(ctx, tx, p, RefPRRevision, revisionID); err != nil && !errors.Is(err, budget.ErrNotFound) {
		return err
	}
	b, err := s.brief(ctx, tx, p.OrgID, prID)
	if err != nil {
		return err
	}
	holders, err := s.perms.MembersWith(ctx, tx, p.OrgID, "po.manage")
	if err != nil {
		return err
	}
	body := fmt.Sprintf("%s dibatalkan oleh pemohon setelah disetujui; reservation anggaran dilepas.", b.label())
	if cancelledDraftPOs > 0 {
		body += fmt.Sprintf(" %d PO draft ikut dibatalkan.", cancelledDraftPOs)
	}
	return s.notify.Notify(ctx, tx, p.OrgID, holders, notification.Message{
		Type:       "pr.cancelled_after_approval",
		Title:      "PR disetujui dibatalkan: " + b.number,
		Body:       body,
		EntityType: "purchase_request", EntityID: prID})
}
