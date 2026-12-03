// Package approval: konfigurasi workflow dan mesin approval cycle (FR-APR-*).
//
// Workflow = stage berurutan (sequential); semua approver dalam satu stage wajib menyetujui
// (parallel, All Approvers Required). Saat PR disubmit, workflow disalin sebagai snapshot ke
// approval_cycles sehingga perubahan konfigurasi tidak memengaruhi cycle yang berjalan.
package approval

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/modules/budget"
	"github.com/procura/procura/backend/internal/modules/notification"
	"github.com/procura/procura/backend/internal/modules/subscription"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
)

var (
	ErrNotFound     = errors.New("data tidak ditemukan")
	ErrInvalidInput = errors.New("input tidak valid")
	ErrInvalidState = errors.New("status tidak mengizinkan aksi ini")
	ErrBudget       = errors.New("budget tidak dapat direservasi")
	ErrNoWorkflow   = errors.New("belum ada workflow approval untuk departemen ini")
	ErrNoApprover   = errors.New("tidak ada approver selain pemohon")
)

const (
	ApproverMembership        = "membership"
	ApproverDepartmentManager = "department_manager"

	maxStages    = 10
	maxApprovers = 10
)

// Permissions dipenuhi oleh *access.Service.
// Querier dipenuhi pgx.Tx dan *pgxpool.Pool.
type Querier = interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

type Permissions interface {
	MembersWith(ctx context.Context, q Querier, orgID, perm string) ([]string, error)
	Has(ctx context.Context, p auth.Principal, code string) (bool, error)
}

type Service struct {
	db     *pgxpool.Pool
	perms  Permissions
	budget *budget.Service
	notify *notification.Service
	sub    *subscription.Service
}

func NewService(db *pgxpool.Pool, perms Permissions, b *budget.Service, n *notification.Service) *Service {
	return &Service{db: db, perms: perms, budget: b, notify: n}
}

// WithSubscription memasang penegakan fitur paket (workflow_override) untuk override workflow per departemen.
func (s *Service) WithSubscription(sub *subscription.Service) *Service {
	s.sub = sub
	return s
}

type ApproverInput struct {
	Type         string  `json:"type"`
	MembershipID *string `json:"membership_id"`
}

type StageInput struct {
	Name      string          `json:"name"`
	Approvers []ApproverInput `json:"approvers"`
}

type SaveInput struct {
	Stages []StageInput `json:"stages"`
}

type Approver struct {
	Type         string  `json:"type"`
	MembershipID *string `json:"membership_id"`
	FullName     *string `json:"full_name"`
}

type Stage struct {
	StageNo   int        `json:"stage_no"`
	Name      string     `json:"name"`
	Approvers []Approver `json:"approvers"`
}

type Workflow struct {
	ID             string    `json:"id"`
	DepartmentID   *string   `json:"department_id"` // null = default organisasi
	DepartmentName *string   `json:"department_name"`
	Version        int       `json:"version"`
	Stages         []Stage   `json:"stages"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (s *Service) List(ctx context.Context, orgID string) ([]Workflow, error) {
	rows, err := s.db.Query(ctx, `SELECT w.id, w.department_id, d.name, w.version, w.updated_at
		FROM workflows w LEFT JOIN departments d ON d.organization_id=w.organization_id AND d.id=w.department_id
		WHERE w.organization_id=$1 ORDER BY (w.department_id IS NOT NULL), d.name`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Workflow{}
	for rows.Next() {
		var w Workflow
		if err := rows.Scan(&w.ID, &w.DepartmentID, &w.DepartmentName, &w.Version, &w.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Stages, err = s.stages(ctx, orgID, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) stages(ctx context.Context, orgID, workflowID string) ([]Stage, error) {
	rows, err := s.db.Query(ctx, `SELECT st.stage_no, st.name, a.approver_type, a.membership_id, u.full_name
		FROM workflow_stages st
		LEFT JOIN workflow_stage_approvers a ON a.organization_id=st.organization_id AND a.stage_id=st.id
		LEFT JOIN memberships m ON m.organization_id=a.organization_id AND m.id=a.membership_id
		LEFT JOIN users u ON u.id=m.user_id
		WHERE st.organization_id=$1 AND st.workflow_id=$2
		ORDER BY st.stage_no, a.approver_type DESC, u.full_name`, orgID, workflowID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Stage{}
	for rows.Next() {
		var no int
		var name string
		var typ, mem, full *string
		if err := rows.Scan(&no, &name, &typ, &mem, &full); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].StageNo != no {
			out = append(out, Stage{StageNo: no, Name: name, Approvers: []Approver{}})
		}
		if typ != nil {
			last := &out[len(out)-1]
			last.Approvers = append(last.Approvers, Approver{Type: *typ, MembershipID: mem, FullName: full})
		}
	}
	return out, rows.Err()
}

// Save mengganti seluruh stage workflow default (deptID nil) atau override departemen. Versi bertambah tiap simpan.
func (s *Service) Save(ctx context.Context, p auth.Principal, deptID *string, in SaveInput) (*Workflow, error) {
	if deptID != nil && s.sub != nil {
		if err := s.sub.RequireFeature(ctx, p.OrgID, subscription.FeatureWorkflowOverride); err != nil {
			return nil, err
		}
	}
	if len(in.Stages) < 1 || len(in.Stages) > maxStages {
		return nil, ErrInvalidInput
	}
	type clean struct {
		name      string
		approvers []ApproverInput
	}
	stages := make([]clean, 0, len(in.Stages))
	for _, st := range in.Stages {
		name := strings.TrimSpace(st.Name)
		if n := utf8.RuneCountInString(name); n < 1 || n > 100 || len(st.Approvers) < 1 || len(st.Approvers) > maxApprovers {
			return nil, ErrInvalidInput
		}
		seen := map[string]bool{}
		for _, a := range st.Approvers {
			key := a.Type
			switch a.Type {
			case ApproverDepartmentManager:
				if a.MembershipID != nil {
					return nil, ErrInvalidInput
				}
			case ApproverMembership:
				if a.MembershipID == nil || !dbx.IsUUID(*a.MembershipID) {
					return nil, ErrInvalidInput
				}
				key += ":" + strings.ToLower(*a.MembershipID)
			default:
				return nil, ErrInvalidInput
			}
			if seen[key] {
				return nil, ErrInvalidInput
			}
			seen[key] = true
		}
		stages = append(stages, clean{name, st.Approvers})
	}
	if deptID != nil && !dbx.IsUUID(*deptID) {
		return nil, ErrNotFound
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if deptID != nil {
		var x string
		if err := tx.QueryRow(ctx, `SELECT id FROM departments WHERE id=$1 AND organization_id=$2`, *deptID, p.OrgID).Scan(&x); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, ErrNotFound
			}
			return nil, err
		}
	}
	// Approver eksplisit: membership aktif di organisasi ini dan memegang pr.approve (W6).
	for _, st := range stages {
		for _, a := range st.approvers {
			if a.Type != ApproverMembership {
				continue
			}
			var status string
			err := tx.QueryRow(ctx, `SELECT status FROM memberships WHERE id=$1 AND organization_id=$2`, *a.MembershipID, p.OrgID).Scan(&status)
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && status != "active") {
				return nil, ErrInvalidInput
			}
			if err != nil {
				return nil, err
			}
			ok, err := s.perms.Has(ctx, auth.Principal{OrgID: p.OrgID, MembershipID: *a.MembershipID}, "pr.approve")
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, ErrInvalidInput
			}
		}
	}

	var id string
	err = tx.QueryRow(ctx, `SELECT id FROM workflows WHERE organization_id=$1 AND department_id IS NOT DISTINCT FROM $2::uuid FOR UPDATE`,
		p.OrgID, deptID).Scan(&id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		err = tx.QueryRow(ctx, `INSERT INTO workflows (organization_id, department_id, updated_by) VALUES ($1,$2,$3) RETURNING id`,
			p.OrgID, deptID, p.MembershipID).Scan(&id)
	case err == nil:
		_, err = tx.Exec(ctx, `UPDATE workflows SET version=version+1, updated_by=$2, updated_at=now() WHERE id=$1`, id, p.MembershipID)
		if err == nil {
			_, err = tx.Exec(ctx, `DELETE FROM workflow_stages WHERE workflow_id=$1`, id)
		}
	}
	if err != nil {
		return nil, err
	}
	for i, st := range stages {
		var stageID string
		if err := tx.QueryRow(ctx, `INSERT INTO workflow_stages (organization_id, workflow_id, stage_no, name) VALUES ($1,$2,$3,$4) RETURNING id`,
			p.OrgID, id, i+1, st.name).Scan(&stageID); err != nil {
			return nil, err
		}
		for _, a := range st.approvers {
			if _, err := tx.Exec(ctx, `INSERT INTO workflow_stage_approvers (organization_id, stage_id, approver_type, membership_id)
				VALUES ($1,$2,$3,$4)`, p.OrgID, stageID, a.Type, a.MembershipID); err != nil {
				return nil, err
			}
		}
	}
	var version int
	if err := tx.QueryRow(ctx, `SELECT version FROM workflows WHERE id=$1`, id).Scan(&version); err != nil {
		return nil, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "workflow.save", EntityType: "workflow", EntityID: id,
		Metadata: map[string]any{"department_id": deptID, "version": version, "stages": len(stages)}}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	all, err := s.List(ctx, p.OrgID)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == id {
			return &all[i], nil
		}
	}
	return nil, ErrNotFound
}

// DeleteOverride menghapus workflow khusus departemen (kembali ke default). Default tidak dapat dihapus.
func (s *Service) DeleteOverride(ctx context.Context, p auth.Principal, deptID string) error {
	if !dbx.IsUUID(deptID) {
		return ErrNotFound
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var id string
	err = tx.QueryRow(ctx, `DELETE FROM workflows WHERE organization_id=$1 AND department_id=$2 RETURNING id`, p.OrgID, deptID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "workflow.delete", EntityType: "workflow", EntityID: id, Metadata: map[string]any{"department_id": deptID}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
