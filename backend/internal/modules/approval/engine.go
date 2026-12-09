package approval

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

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/modules/budget"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
)

type StartInput struct {
	PRID                  string
	RevisionID            string
	RevisionNo            int
	DepartmentID          string
	RequesterMembershipID string
	FiscalYear            int
}

type resolved struct {
	membershipID string
	source       string
}

// Start membuat approval cycle (snapshot workflow) dalam transaksi pemanggil. PR harus sudah dikunci
// oleh pemanggil. Mengembalikan ErrNoWorkflow/ErrNoApprover/ErrInvalidInput (dibungkus) bila tidak dapat dimulai.
func (s *Service) Start(ctx context.Context, tx pgx.Tx, p auth.Principal, in StartInput) error {
	var wfID string
	var version int
	err := tx.QueryRow(ctx, `SELECT id, version FROM workflows WHERE organization_id=$1 AND (department_id=$2 OR department_id IS NULL)
		ORDER BY department_id NULLS LAST LIMIT 1`, p.OrgID, in.DepartmentID).Scan(&wfID, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoWorkflow
	}
	if err != nil {
		return err
	}
	var manager *string
	if err := tx.QueryRow(ctx, `SELECT manager_membership_id FROM departments WHERE id=$1 AND organization_id=$2`,
		in.DepartmentID, p.OrgID).Scan(&manager); err != nil {
		return err
	}

	type stageSnap struct {
		no        int
		name      string
		approvers []resolved
	}
	rows, err := tx.Query(ctx, `SELECT st.stage_no, st.name, a.approver_type, a.membership_id
		FROM workflow_stages st JOIN workflow_stage_approvers a ON a.organization_id=st.organization_id AND a.stage_id=st.id
		WHERE st.workflow_id=$1 AND st.organization_id=$2 ORDER BY st.stage_no, a.approver_type DESC, a.membership_id`, wfID, p.OrgID)
	if err != nil {
		return err
	}
	var snaps []*stageSnap
	for rows.Next() {
		var no int
		var name, typ string
		var mem *string
		if err := rows.Scan(&no, &name, &typ, &mem); err != nil {
			rows.Close()
			return err
		}
		if len(snaps) == 0 || snaps[len(snaps)-1].no != no {
			snaps = append(snaps, &stageSnap{no: no, name: name})
		}
		cur := snaps[len(snaps)-1]
		switch typ {
		case ApproverDepartmentManager:
			if manager == nil {
				rows.Close()
				return fmt.Errorf("%w: departemen belum memiliki manajer", ErrInvalidInput)
			}
			cur.approvers = append(cur.approvers, resolved{*manager, ApproverDepartmentManager})
		default:
			cur.approvers = append(cur.approvers, resolved{*mem, ApproverMembership})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	// Pemohon tidak boleh menyetujui PR-nya sendiri; duplikat dibuang; approver harus aktif.
	anyApprover := false
	for _, st := range snaps {
		seen := map[string]bool{}
		kept := st.approvers[:0:0]
		for _, a := range st.approvers {
			if a.membershipID == in.RequesterMembershipID || seen[a.membershipID] {
				continue
			}
			var status string
			if err := tx.QueryRow(ctx, `SELECT status FROM memberships WHERE id=$1 AND organization_id=$2`, a.membershipID, p.OrgID).Scan(&status); err != nil {
				return err
			}
			if status != "active" {
				return fmt.Errorf("%w: approver pada stage %q tidak aktif", ErrInvalidInput, st.name)
			}
			seen[a.membershipID] = true
			kept = append(kept, a)
		}
		st.approvers = kept
		anyApprover = anyApprover || len(kept) > 0
	}
	if !anyApprover {
		return ErrNoApprover
	}

	var cycleID string
	err = tx.QueryRow(ctx, `INSERT INTO approval_cycles (organization_id, purchase_request_id, revision_id, cycle_no, workflow_id,
			workflow_version, fiscal_year, started_by)
		VALUES ($1,$2,$3,(SELECT COALESCE(MAX(cycle_no),0)+1 FROM approval_cycles WHERE purchase_request_id=$2),$4,$5,$6,$7) RETURNING id`,
		p.OrgID, in.PRID, in.RevisionID, wfID, version, in.FiscalYear, p.MembershipID).Scan(&cycleID)
	if err != nil {
		return err
	}
	firstActive, activeStageID := 0, ""
	for _, st := range snaps {
		status := "pending"
		switch {
		case len(st.approvers) == 0:
			status = "skipped"
		case firstActive == 0:
			status, firstActive = "active", st.no
		}
		var stageID string
		if err := tx.QueryRow(ctx, `INSERT INTO approval_cycle_stages (organization_id, cycle_id, stage_no, name, status)
			VALUES ($1,$2,$3,$4,$5) RETURNING id`, p.OrgID, cycleID, st.no, st.name, status).Scan(&stageID); err != nil {
			return err
		}
		if status == "active" {
			activeStageID = stageID
		}
		for _, a := range st.approvers {
			if _, err := tx.Exec(ctx, `INSERT INTO approval_tasks (organization_id, cycle_id, stage_id, membership_id, source)
				VALUES ($1,$2,$3,$4,$5)`, p.OrgID, cycleID, stageID, a.membershipID, a.source); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE approval_cycles SET current_stage_no=$2 WHERE id=$1`, cycleID, firstActive); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "pr.approval_start", EntityType: "purchase_request", EntityID: in.PRID,
		Metadata: map[string]any{"cycle_id": cycleID, "revision_no": in.RevisionNo, "workflow_id": wfID, "workflow_version": version}}); err != nil {
		return err
	}
	return s.notifyStage(ctx, tx, p.OrgID, in.PRID, activeStageID)
}

// CancelCycle menutup cycle yang sedang berjalan (dipakai saat PR dibatalkan). Tidak ada cycle = tidak berbuat apa-apa.
func (s *Service) CancelCycle(ctx context.Context, tx pgx.Tx, orgID, prID string) error {
	var cycleID string
	err := tx.QueryRow(ctx, `UPDATE approval_cycles SET status='cancelled', completed_at=now()
		WHERE purchase_request_id=$1 AND organization_id=$2 AND status='in_progress' RETURNING id`, prID, orgID).Scan(&cycleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	closed, err := cancelPending(ctx, tx, cycleID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE approval_cycle_stages SET status='cancelled' WHERE cycle_id=$1 AND status IN ('pending','active')`, cycleID); err != nil {
		return err
	}
	return s.notifyTasksClosed(ctx, tx, orgID, prID, closed, "telah dibatalkan oleh pemohon")
}

// ---------- keputusan ----------

func (s *Service) Approve(ctx context.Context, p auth.Principal, prID, comment string) (*Cycle, error) {
	return s.decide(ctx, p, prID, true, comment)
}

func (s *Service) Reject(ctx context.Context, p auth.Principal, prID, reason string) (*Cycle, error) {
	if utf8.RuneCountInString(strings.TrimSpace(reason)) < 1 {
		return nil, fmt.Errorf("%w: alasan penolakan wajib diisi", ErrInvalidInput)
	}
	return s.decide(ctx, p, prID, false, reason)
}

func (s *Service) decide(ctx context.Context, p auth.Principal, prID string, approve bool, comment string) (*Cycle, error) {
	comment = strings.TrimSpace(comment)
	if utf8.RuneCountInString(comment) > 1000 {
		return nil, ErrInvalidInput
	}
	if !dbx.IsUUID(prID) {
		return nil, ErrNotFound
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Mengunci baris PR menyerialisasi seluruh keputusan pada PR yang sama (FR-APR-07, NFR-04).
	var prStatus, deptID string
	err = tx.QueryRow(ctx, `SELECT status, department_id FROM purchase_requests WHERE id=$1 AND organization_id=$2 FOR UPDATE`,
		prID, p.OrgID).Scan(&prStatus, &deptID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	var taskID, taskStatus, stageID, stageStatus, cycleID, revisionID string
	var stageNo, fiscalYear int
	err = tx.QueryRow(ctx, `SELECT t.id, t.status, s.id, s.status, s.stage_no, c.id, c.revision_id, c.fiscal_year
		FROM approval_tasks t
		JOIN approval_cycles c ON c.organization_id=t.organization_id AND c.id=t.cycle_id
		JOIN approval_cycle_stages s ON s.organization_id=t.organization_id AND s.id=t.stage_id
		WHERE c.purchase_request_id=$1 AND c.status='in_progress' AND t.membership_id=$2 AND t.organization_id=$3`,
		prID, p.MembershipID, p.OrgID).Scan(&taskID, &taskStatus, &stageID, &stageStatus, &stageNo, &cycleID, &revisionID, &fiscalYear)
	if errors.Is(err, pgx.ErrNoRows) {
		var involved bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM approval_tasks t JOIN approval_cycles c
			ON c.organization_id=t.organization_id AND c.id=t.cycle_id
			WHERE c.purchase_request_id=$1 AND t.membership_id=$2 AND t.organization_id=$3)`, prID, p.MembershipID, p.OrgID).Scan(&involved); err != nil {
			return nil, err
		}
		if involved {
			return nil, fmt.Errorf("%w: tidak ada approval yang sedang berjalan untuk PR ini", ErrInvalidState)
		}
		return nil, ErrNotFound // bukan approver: tidak membocorkan keberadaan PR
	}
	if err != nil {
		return nil, err
	}
	if prStatus != "in_approval" || taskStatus != "pending" {
		return nil, fmt.Errorf("%w: keputusan sudah diberikan atau PR tidak sedang menunggu approval", ErrInvalidState)
	}
	if stageStatus != "active" {
		return nil, fmt.Errorf("%w: stage Anda belum aktif (menunggu stage sebelumnya)", ErrInvalidState)
	}

	status := "rejected"
	if approve {
		status = "approved"
	}
	var commentArg any
	if comment != "" {
		commentArg = comment
	}
	if _, err := tx.Exec(ctx, `UPDATE approval_tasks SET status=$2, comment=$3, decided_at=now() WHERE id=$1`, taskID, status, commentArg); err != nil {
		return nil, err
	}
	meta := map[string]any{"cycle_id": cycleID, "stage_no": stageNo}
	if comment != "" {
		meta["comment"] = comment
	}

	action := "pr.reject"
	if approve {
		action = "pr.approve"
	}
	if err := audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: action, EntityType: "purchase_request", EntityID: prID, Metadata: meta}); err != nil {
		return nil, err
	}

	if !approve {
		closed, err := cancelPending(ctx, tx, cycleID)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE approval_cycle_stages SET status=CASE WHEN id=$2 THEN 'rejected' ELSE 'cancelled' END
			WHERE cycle_id=$1 AND status IN ('pending','active')`, cycleID, stageID); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE approval_cycles SET status='rejected', completed_at=now() WHERE id=$1`, cycleID); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE purchase_requests SET status='rejected', updated_at=now() WHERE id=$1`, prID); err != nil {
			return nil, err
		}
		if err := s.notifyRejected(ctx, tx, p, prID, comment); err != nil {
			return nil, err
		}
		if err := s.notifyTasksClosed(ctx, tx, p.OrgID, prID, closed, "ditolak oleh approver lain"); err != nil {
			return nil, err
		}
		return s.commitAndLoad(ctx, tx, p.OrgID, cycleID)
	}

	var pending int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM approval_tasks WHERE stage_id=$1 AND status='pending'`, stageID).Scan(&pending); err != nil {
		return nil, err
	}
	if pending > 0 { // stage parallel belum lengkap
		return s.commitAndLoad(ctx, tx, p.OrgID, cycleID)
	}
	if _, err := tx.Exec(ctx, `UPDATE approval_cycle_stages SET status='approved' WHERE id=$1`, stageID); err != nil {
		return nil, err
	}
	var nextID string
	var nextNo int
	err = tx.QueryRow(ctx, `SELECT id, stage_no FROM approval_cycle_stages WHERE cycle_id=$1 AND stage_no>$2 AND status='pending'
		ORDER BY stage_no LIMIT 1`, cycleID, stageNo).Scan(&nextID, &nextNo)
	switch {
	case err == nil:
		if _, err := tx.Exec(ctx, `UPDATE approval_cycle_stages SET status='active' WHERE id=$1`, nextID); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE approval_cycles SET current_stage_no=$2 WHERE id=$1`, cycleID, nextNo); err != nil {
			return nil, err
		}
		if err := s.notifyStage(ctx, tx, p.OrgID, prID, nextID); err != nil {
			return nil, err
		}
		return s.commitAndLoad(ctx, tx, p.OrgID, cycleID)
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, err
	}

	// Approval terakhir: reservation budget dalam transaksi yang sama (W10, AC-08/09).
	var total string
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(ROUND(quantity*unit_price,2)),0)::text FROM pr_items WHERE revision_id=$1`, revisionID).Scan(&total); err != nil {
		return nil, err
	}
	if strings.Trim(total, "0.") != "" {
		if err := s.budget.Reserve(ctx, tx, budget.ReserveInput{Principal: p, DepartmentID: deptID, FiscalYear: fiscalYear,
			Amount: jsonNumber(total), RefType: "pr_revision", RefID: revisionID}); err != nil {
			if errors.Is(err, budget.ErrNoBudget) || errors.Is(err, budget.ErrInsufficient) || errors.Is(err, budget.ErrAlreadyReserved) {
				return nil, fmt.Errorf("%w: %v", ErrBudget, err)
			}
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE approval_cycles SET status='approved', completed_at=now() WHERE id=$1`, cycleID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE purchase_requests SET status='approved', updated_at=now() WHERE id=$1`, prID); err != nil {
		return nil, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "pr.approved", EntityType: "purchase_request", EntityID: prID,
		Metadata: map[string]any{"cycle_id": cycleID, "total_amount": total, "fiscal_year": fiscalYear}}); err != nil {
		return nil, err
	}
	if err := s.notifyApproved(ctx, tx, p, prID); err != nil {
		return nil, err
	}
	return s.commitAndLoad(ctx, tx, p.OrgID, cycleID)
}

func (s *Service) commitAndLoad(ctx context.Context, tx pgx.Tx, orgID, cycleID string) (*Cycle, error) {
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	cycles, err := s.loadCycles(ctx, orgID, "c.id=$2", cycleID)
	if err != nil || len(cycles) == 0 {
		return nil, err
	}
	return &cycles[0], nil
}

// ---------- baca ----------

type TaskView struct {
	MembershipID string     `json:"membership_id"`
	FullName     string     `json:"full_name"`
	Source       string     `json:"source"`
	Status       string     `json:"status"`
	Comment      *string    `json:"comment"`
	DecidedAt    *time.Time `json:"decided_at"`
}

type StageView struct {
	StageNo   int        `json:"stage_no"`
	Name      string     `json:"name"`
	Status    string     `json:"status"`
	Approvers []TaskView `json:"approvers"`
}

type Cycle struct {
	ID           string      `json:"id"`
	CycleNo      int         `json:"cycle_no"`
	RevisionNo   int         `json:"revision_no"`
	Status       string      `json:"status"`
	CurrentStage *int        `json:"current_stage_no"`
	StartedAt    time.Time   `json:"started_at"`
	CompletedAt  *time.Time  `json:"completed_at"`
	Stages       []StageView `json:"stages"`
}

func (s *Service) loadCycles(ctx context.Context, orgID, cond string, arg any) ([]Cycle, error) {
	rows, err := s.db.Query(ctx, `SELECT c.id, c.cycle_no, r.revision_no, c.status, c.current_stage_no, c.started_at, c.completed_at
		FROM approval_cycles c JOIN pr_revisions r ON r.organization_id=c.organization_id AND r.id=c.revision_id
		WHERE c.organization_id=$1 AND `+cond+` ORDER BY c.cycle_no`, orgID, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Cycle{}
	for rows.Next() {
		var c Cycle
		if err := rows.Scan(&c.ID, &c.CycleNo, &c.RevisionNo, &c.Status, &c.CurrentStage, &c.StartedAt, &c.CompletedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range out {
		trows, err := s.db.Query(ctx, `SELECT s.stage_no, s.name, s.status, t.membership_id, u.full_name, t.source, t.status, t.comment, t.decided_at
			FROM approval_cycle_stages s
			LEFT JOIN approval_tasks t ON t.organization_id=s.organization_id AND t.stage_id=s.id
			LEFT JOIN memberships m ON m.organization_id=t.organization_id AND m.id=t.membership_id
			LEFT JOIN users u ON u.id=m.user_id
			WHERE s.organization_id=$1 AND s.cycle_id=$2 ORDER BY s.stage_no, u.full_name, t.id`, orgID, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Stages = []StageView{}
		for trows.Next() {
			var no int
			var name, sstatus string
			var mem, full, src, tstatus *string
			var comment *string
			var decided *time.Time
			if err := trows.Scan(&no, &name, &sstatus, &mem, &full, &src, &tstatus, &comment, &decided); err != nil {
				trows.Close()
				return nil, err
			}
			if len(out[i].Stages) == 0 || out[i].Stages[len(out[i].Stages)-1].StageNo != no {
				out[i].Stages = append(out[i].Stages, StageView{StageNo: no, Name: name, Status: sstatus, Approvers: []TaskView{}})
			}
			if mem != nil {
				st := &out[i].Stages[len(out[i].Stages)-1]
				st.Approvers = append(st.Approvers, TaskView{MembershipID: *mem, FullName: deref(full), Source: deref(src),
					Status: deref(tstatus), Comment: comment, DecidedAt: decided})
			}
		}
		trows.Close()
		if err := trows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// History mengembalikan seluruh approval cycle sebuah PR (cycle sebelumnya tidak pernah dihapus, FR-AUD-03).
// Pemanggil bertanggung jawab memeriksa hak baca PR.
func (s *Service) History(ctx context.Context, orgID, prID string) ([]Cycle, error) {
	if !dbx.IsUUID(prID) {
		return nil, ErrNotFound
	}
	return s.loadCycles(ctx, orgID, "c.purchase_request_id=$2", prID)
}

type InboxItem struct {
	PRID           string    `json:"purchase_request_id"`
	Number         *string   `json:"number"`
	Title          string    `json:"title"`
	DepartmentName string    `json:"department_name"`
	RequesterName  string    `json:"requester_name"`
	TotalAmount    string    `json:"total_amount"`
	RevisionNo     int       `json:"revision_no"`
	CycleNo        int       `json:"cycle_no"`
	StageNo        int       `json:"stage_no"`
	StageName      string    `json:"stage_name"`
	TaskID         string    `json:"task_id"`
	SubmittedAt    time.Time `json:"submitted_at"`
}

type InboxPage struct {
	Items      []InboxItem `json:"items"`
	NextCursor string      `json:"next_cursor,omitempty"`
}

// InboxCount mengembalikan jumlah tugas approval aktif milik pemanggil untuk badge sidebar.
func (s *Service) InboxCount(ctx context.Context, p auth.Principal) (int, error) {
	var count int
	err := s.db.QueryRow(ctx, `SELECT count(*)
		FROM approval_tasks t
		JOIN approval_cycles c ON c.organization_id=t.organization_id AND c.id=t.cycle_id AND c.status='in_progress'
		JOIN approval_cycle_stages s ON s.organization_id=t.organization_id AND s.id=t.stage_id AND s.status='active'
		WHERE t.organization_id=$1 AND t.membership_id=$2 AND t.status='pending'`,
		p.OrgID, p.MembershipID).Scan(&count)
	return count, err
}

// Inbox: tugas approval milik pemanggil yang saat ini dapat dikerjakan (stage aktif, belum diputuskan).
func (s *Service) Inbox(ctx context.Context, p auth.Principal, limit int, cursor, prID string) (*InboxPage, error) {
	limit = dbx.ClampLimit(limit)
	q := `SELECT pr.id, pr.number, rv.title, d.name, ru.full_name,
			COALESCE((SELECT SUM(ROUND(i.quantity*i.unit_price,2)) FROM pr_items i WHERE i.revision_id=rv.id),0)::text,
			rv.revision_no, c.cycle_no, s.stage_no, s.name, t.id, c.started_at
		FROM approval_tasks t
		JOIN approval_cycles c ON c.organization_id=t.organization_id AND c.id=t.cycle_id AND c.status='in_progress'
		JOIN approval_cycle_stages s ON s.organization_id=t.organization_id AND s.id=t.stage_id AND s.status='active'
		JOIN purchase_requests pr ON pr.organization_id=c.organization_id AND pr.id=c.purchase_request_id
		JOIN pr_revisions rv ON rv.organization_id=c.organization_id AND rv.id=c.revision_id
		JOIN departments d ON d.organization_id=pr.organization_id AND d.id=pr.department_id
		JOIN memberships rm ON rm.organization_id=pr.organization_id AND rm.id=pr.requester_membership_id
		JOIN users ru ON ru.id=rm.user_id
		WHERE t.organization_id=$1 AND t.membership_id=$2 AND t.status='pending'`
	args := []any{p.OrgID, p.MembershipID}
	if prID != "" {
		if !dbx.IsUUID(prID) {
			return nil, ErrInvalidInput
		}
		args = append(args, prID)
		q += ` AND pr.id=$` + strconv.Itoa(len(args))
	}
	if cursor != "" {
		parts, ok := dbx.DecodeCursor(cursor, 2)
		ts, err := time.Parse(time.RFC3339Nano, firstOr(parts, ""))
		if !ok || err != nil || !dbx.IsUUID(parts[1]) {
			return nil, ErrInvalidInput
		}
		args = append(args, ts, parts[1])
		q += ` AND (c.started_at, t.id) < ($` + strconv.Itoa(len(args)-1) + `, $` + strconv.Itoa(len(args)) + `::uuid)`
	}
	q += ` ORDER BY c.started_at DESC, t.id DESC LIMIT ` + strconv.Itoa(limit+1)
	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := &InboxPage{Items: []InboxItem{}}
	for rows.Next() {
		var it InboxItem
		if err := rows.Scan(&it.PRID, &it.Number, &it.Title, &it.DepartmentName, &it.RequesterName, &it.TotalAmount, &it.RevisionNo,
			&it.CycleNo, &it.StageNo, &it.StageName, &it.TaskID, &it.SubmittedAt); err != nil {
			return nil, err
		}
		page.Items = append(page.Items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		page.NextCursor = dbx.EncodeCursor(last.SubmittedAt.UTC().Format(time.RFC3339Nano), last.TaskID)
	}
	return page, nil
}

func firstOr(p []string, def string) string {
	if len(p) > 0 {
		return p[0]
	}
	return def
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func jsonNumber(s string) json.Number { return json.Number(s) }
