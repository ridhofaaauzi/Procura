// Package pr: Purchase Request, revision, dan item (FR-PR-*).
//
// Model: purchase_requests menyimpan identitas dan status; isi (judul, item) ada di pr_revisions.
// Revision draft boleh diedit; submit membekukannya (trigger database). Pengajuan ulang setelah
// penolakan membuat revision baru dan dikerjakan bersama modul Workflow.
package pr

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/modules/approval"
	"github.com/procura/procura/backend/internal/platform/auth"
)

var (
	ErrNotFound     = errors.New("data tidak ditemukan")
	ErrForbidden    = errors.New("hanya pemohon yang dapat mengubah PR ini")
	ErrInvalidInput = errors.New("input tidak valid")
	ErrInvalidState = errors.New("status PR tidak mengizinkan aksi ini")
	// ErrHasIssuedPO: PR approved dengan PO terbit tidak dapat dibatalkan (TBD-04); batalkan PO terbit terlebih dahulu.
	ErrHasIssuedPO = errors.New("PR memiliki PO yang sudah terbit; batalkan PO tersebut terlebih dahulu")
)

const (
	StatusDraft      = "draft"
	StatusInApproval = "in_approval"
	StatusApproved   = "approved"
	StatusRejected   = "rejected"
	StatusCancelled  = "cancelled"

	maxItems = 200
)

// Permissions dipenuhi oleh *access.Service.
type Permissions interface {
	Has(ctx context.Context, p auth.Principal, code string) (bool, error)
}

type Service struct {
	db        *pgxpool.Pool
	perms     Permissions
	approvals *approval.Service
	now       func() time.Time
}

func NewService(db *pgxpool.Pool, perms Permissions, approvals *approval.Service) *Service {
	return &Service{db: db, perms: perms, approvals: approvals, now: time.Now}
}

type PR struct {
	ID                    string     `json:"id"`
	Number                *string    `json:"number"`
	Status                string     `json:"status"`
	DepartmentID          string     `json:"department_id"`
	DepartmentName        string     `json:"department_name"`
	RequesterMembershipID string     `json:"requester_membership_id"`
	RequesterName         string     `json:"requester_name"`
	CurrentRevisionNo     int        `json:"current_revision_no"`
	Title                 string     `json:"title"`
	NeededBy              *string    `json:"needed_by"`
	TotalAmount           string     `json:"total_amount"`
	SubmittedAt           *time.Time `json:"submitted_at"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

type Item struct {
	ID          string  `json:"id"`
	LineNo      int     `json:"line_no"`
	Description string  `json:"description"`
	Quantity    string  `json:"quantity"`
	Unit        string  `json:"unit"`
	UnitPrice   string  `json:"unit_price"`
	LineTotal   string  `json:"line_total"`
	Notes       *string `json:"notes"`
}

type Revision struct {
	RevisionNo    int        `json:"revision_no"`
	Title         string     `json:"title"`
	Justification *string    `json:"justification"`
	NeededBy      *string    `json:"needed_by"`
	SubmittedAt   *time.Time `json:"submitted_at"`
	TotalAmount   string     `json:"total_amount"`
	Items         []Item     `json:"items"`
}

type RevisionSummary struct {
	RevisionNo  int        `json:"revision_no"`
	SubmittedAt *time.Time `json:"submitted_at"`
	TotalAmount string     `json:"total_amount"`
}

type Detail struct {
	PR
	Revision  Revision          `json:"revision"` // revision aktif
	Revisions []RevisionSummary `json:"revisions"`
}

type TimelineEvent struct {
	Action    string         `json:"action"`
	ActorName *string        `json:"actor_name"`
	Metadata  map[string]any `json:"metadata"`
	CreatedAt time.Time      `json:"created_at"`
}

type ItemInput struct {
	Description string      `json:"description"`
	Quantity    json.Number `json:"quantity"`
	Unit        string      `json:"unit"`
	UnitPrice   json.Number `json:"unit_price"`
	Notes       *string     `json:"notes"`
}

type CreateInput struct {
	DepartmentID  string      `json:"department_id"`
	Title         string      `json:"title"`
	Justification *string     `json:"justification"`
	NeededBy      *string     `json:"needed_by"`
	Items         []ItemInput `json:"items"`
}

// UpdateInput: field yang tidak dikirim tidak diubah; string kosong mengosongkan justification/needed_by.
type UpdateInput struct {
	DepartmentID  *string `json:"department_id"`
	Title         *string `json:"title"`
	Justification *string `json:"justification"`
	NeededBy      *string `json:"needed_by"`
}

type Filter struct {
	Status, DepartmentID, Q string
	Mine                    bool
	Limit                   int
	Cursor                  string
}

type Page struct {
	Items      []PR   `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

// ---------- baca ----------

const prCols = `p.id, p.number, p.status, p.department_id, d.name, p.requester_membership_id, u.full_name,
	p.current_revision_no, r.title, r.needed_by::text,
	COALESCE((SELECT SUM(ROUND(i.quantity*i.unit_price,2)) FROM pr_items i WHERE i.revision_id=r.id),0)::text,
	p.submitted_at, p.created_at, p.updated_at`
const prFrom = ` FROM purchase_requests p
	JOIN departments d ON d.organization_id=p.organization_id AND d.id=p.department_id
	JOIN memberships m ON m.organization_id=p.organization_id AND m.id=p.requester_membership_id
	JOIN users u ON u.id=m.user_id
	JOIN pr_revisions r ON r.organization_id=p.organization_id AND r.purchase_request_id=p.id AND r.revision_no=p.current_revision_no`
