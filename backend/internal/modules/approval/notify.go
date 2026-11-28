package approval

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/procura/procura/backend/internal/modules/notification"
	"github.com/procura/procura/backend/internal/platform/auth"
)

type prBrief struct {
	number, title, requesterID string
}

func (b prBrief) label() string { return fmt.Sprintf("PR %s \"%s\"", b.number, b.title) }

func (s *Service) brief(ctx context.Context, tx pgx.Tx, orgID, prID string) (*prBrief, error) {
	var b prBrief
	err := tx.QueryRow(ctx, `SELECT COALESCE(p.number,'(tanpa nomor)'), r.title, p.requester_membership_id
		FROM purchase_requests p JOIN pr_revisions r ON r.organization_id=p.organization_id AND r.purchase_request_id=p.id AND r.revision_no=p.current_revision_no
		WHERE p.id=$1 AND p.organization_id=$2`, prID, orgID).Scan(&b.number, &b.title, &b.requesterID)
	return &b, err
}

func actorName(ctx context.Context, tx pgx.Tx, userID string) string {
	var name string
	if userID == "" {
		return "approver"
	}
	if err := tx.QueryRow(ctx, `SELECT full_name FROM users WHERE id=$1`, userID).Scan(&name); err != nil {
		return "approver"
	}
	return name
}

// notifyStage memberi tahu approver yang tugasnya baru aktif pada sebuah stage (FR-NOT-01).
func (s *Service) notifyStage(ctx context.Context, tx pgx.Tx, orgID, prID, stageID string) error {
	b, err := s.brief(ctx, tx, orgID, prID)
	if err != nil {
		return err
	}
	var stageName string
	if err := tx.QueryRow(ctx, `SELECT name FROM approval_cycle_stages WHERE id=$1`, stageID).Scan(&stageName); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT membership_id FROM approval_tasks WHERE stage_id=$1 AND status='pending'`, stageID)
	if err != nil {
		return err
	}
	var members []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			rows.Close()
			return err
		}
		members = append(members, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	return s.notify.Notify(ctx, tx, orgID, members, notification.Message{
		Type:       "approval.task_assigned",
		Title:      "Menunggu persetujuan Anda: " + b.number,
		Body:       fmt.Sprintf("%s menunggu persetujuan Anda pada tahap \"%s\".", b.label(), stageName),
		EntityType: "purchase_request", EntityID: prID})
}

// cancelPending menutup task pending sebuah cycle dan mengembalikan pemiliknya.
func cancelPending(ctx context.Context, tx pgx.Tx, cycleID string) ([]string, error) {
	rows, err := tx.Query(ctx, `UPDATE approval_tasks SET status='cancelled' WHERE cycle_id=$1 AND status='pending' RETURNING membership_id`, cycleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var members []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return nil, err
		}
		members = append(members, m)
	}
	return members, rows.Err()
}

func (s *Service) notifyTasksClosed(ctx context.Context, tx pgx.Tx, orgID, prID string, members []string, why string) error {
	if len(members) == 0 {
		return nil
	}
	b, err := s.brief(ctx, tx, orgID, prID)
	if err != nil {
		return err
	}
	return s.notify.Notify(ctx, tx, orgID, members, notification.Message{
		Type:       "approval.task_cancelled",
		Title:      "Tugas approval ditutup: " + b.number,
		Body:       fmt.Sprintf("%s %s; tugas persetujuan Anda tidak perlu dikerjakan lagi.", b.label(), why),
		EntityType: "purchase_request", EntityID: prID})
}

func (s *Service) notifyRejected(ctx context.Context, tx pgx.Tx, p auth.Principal, prID, reason string) error {
	b, err := s.brief(ctx, tx, p.OrgID, prID)
	if err != nil {
		return err
	}
	return s.notify.Notify(ctx, tx, p.OrgID, []string{b.requesterID}, notification.Message{
		Type:  "pr.rejected",
		Title: "PR ditolak: " + b.number,
		Body: fmt.Sprintf("%s ditolak oleh %s. Alasan: %s. Anda dapat merevisi dan mengajukannya kembali.",
			b.label(), actorName(ctx, tx, p.UserID), reason),
		EntityType: "purchase_request", EntityID: prID})
}

// notifyApproved: pemohon diberi tahu hasil akhir; pemegang po.manage diberi tahu PR siap dipesan.
func (s *Service) notifyApproved(ctx context.Context, tx pgx.Tx, p auth.Principal, prID string) error {
	b, err := s.brief(ctx, tx, p.OrgID, prID)
	if err != nil {
		return err
	}
	if err := s.notify.Notify(ctx, tx, p.OrgID, []string{b.requesterID}, notification.Message{
		Type:       "pr.approved",
		Title:      "PR disetujui: " + b.number,
		Body:       fmt.Sprintf("%s telah disetujui seluruh approver dan anggarannya direservasi.", b.label()),
		EntityType: "purchase_request", EntityID: prID}); err != nil {
		return err
	}
	holders, err := s.perms.MembersWith(ctx, tx, p.OrgID, "po.manage")
	if err != nil {
		return err
	}
	return s.notify.Notify(ctx, tx, p.OrgID, holders, notification.Message{
		Type:       "pr.ready_for_po",
		Title:      "PR siap dibuatkan PO: " + b.number,
		Body:       fmt.Sprintf("%s telah disetujui dan siap diproses menjadi Purchase Order.", b.label()),
		EntityType: "purchase_request", EntityID: prID})
}
