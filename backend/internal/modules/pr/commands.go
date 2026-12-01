package pr

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/procura/procura/backend/internal/modules/approval"
	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
	"github.com/procura/procura/backend/internal/platform/docnum"
)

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

// cancelDraftPOs membatalkan PO draft milik PR dan menolak (ErrHasIssuedPO) bila ada PO terbit. Mengembalikan jumlah PO draft yang dibatalkan.
func (s *Service) cancelDraftPOs(ctx context.Context, tx pgx.Tx, p auth.Principal, prID string) (int, error) {
	rows, err := tx.Query(ctx, `SELECT id, status FROM purchase_orders WHERE organization_id=$1 AND purchase_request_id=$2 ORDER BY id FOR UPDATE`, p.OrgID, prID)
	if err != nil {
		return 0, err
	}
	var drafts []string
	for rows.Next() {
		var id, st string
		if err := rows.Scan(&id, &st); err != nil {
			rows.Close()
			return 0, err
		}
		switch st {
		case "issued":
			rows.Close()
			return 0, ErrHasIssuedPO
		case "draft":
			drafts = append(drafts, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, id := range drafts {
		if _, err := tx.Exec(ctx, `UPDATE purchase_orders SET status='cancelled', cancel_reason='PR dibatalkan oleh pemohon', cancelled_at=now(), cancelled_by=$2, updated_at=now()
			WHERE id=$1`, id, p.MembershipID); err != nil {
			return 0, err
		}
		if err := audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
			Action: "po.cancel", EntityType: "purchase_order", EntityID: id,
			Metadata: map[string]any{"from_status": "draft", "reason": "PR dibatalkan oleh pemohon", "purchase_request_id": prID, "via": "pr_cancel"}}); err != nil {
			return 0, err
		}
	}
	return len(drafts), nil
}

// Cancel boleh dari draft, in_approval, rejected, dan approved (selama belum ada PO terbit; TBD-04, diputuskan 1 Des 2026).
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
	if l.status != StatusDraft && l.status != StatusInApproval && l.status != StatusRejected && l.status != StatusApproved {
		return nil, ErrInvalidState
	}
	if l.status == StatusInApproval {
		if err := s.approvals.CancelCycle(ctx, tx, p.OrgID, id); err != nil {
			return nil, err
		}
	}
	meta := map[string]any{"from_status": l.status}
	if l.status == StatusApproved {
		// TBD-04: boleh selama belum ada PO terbit; PO draft ikut batal dan reservation dilepas penuh (TBD-03).
		// Urutan kunci sama dengan modul PO: baris PR (sudah terkunci) -> PO -> budget.
		n, err := s.cancelDraftPOs(ctx, tx, p, id)
		if err != nil {
			return nil, err
		}
		if err := s.approvals.ReleaseApprovedPR(ctx, tx, p, id, l.revisionID, n); err != nil {
			return nil, err
		}
		meta["cancelled_draft_pos"] = n
	}
	if _, err := tx.Exec(ctx, `UPDATE purchase_requests SET status='cancelled', updated_at=now() WHERE id=$1`, id); err != nil {
		return nil, err
	}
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
