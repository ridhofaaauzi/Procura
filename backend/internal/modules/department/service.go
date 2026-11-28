// Package department: pengelolaan departemen dan keanggotaannya (FR-ORG-06).
// Departemen bersifat datar, tidak pernah dihapus (hanya dinonaktifkan), dan seluruh
// akses dibatasi pada organisasi aktif pemanggil.
package department

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
)

var (
	ErrNotFound     = errors.New("data tidak ditemukan")
	ErrInvalidInput = errors.New("input tidak valid")
	ErrConflict     = errors.New("kode departemen sudah dipakai")
)

type Department struct {
	ID                  string    `json:"id"`
	Code                string    `json:"code"`
	Name                string    `json:"name"`
	ManagerMembershipID *string   `json:"manager_membership_id"`
	Status              string    `json:"status"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type Member struct {
	MembershipID string `json:"membership_id"`
	UserID       string `json:"user_id"`
	FullName     string `json:"full_name"`
	Email        string `json:"email"`
}

type Detail struct {
	Department
	Members []Member `json:"members"`
}

type Filter struct {
	Status, Q string
	Limit     int
	Cursor    string
}

type Page struct {
	Items      []Department `json:"items"`
	NextCursor string       `json:"next_cursor,omitempty"`
}

type CreateInput struct {
	Code                string  `json:"code"`
	Name                string  `json:"name"`
	ManagerMembershipID *string `json:"manager_membership_id"`
}

// UpdateInput: field yang tidak dikirim tidak diubah. Manager boleh dikosongkan dengan null.
type UpdateInput struct {
	Name    *string  `json:"name"`
	Status  *string  `json:"status"`
	Manager Nullable `json:"manager_membership_id"`
}

// Nullable membedakan "tidak dikirim" dari "dikirim null".
type Nullable struct {
	Set   bool
	Value *string
}

func (n *Nullable) UnmarshalJSON(b []byte) error {
	n.Set = true
	if string(b) == "null" {
		n.Value = nil
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	n.Value = &s
	return nil
}

type Service struct{ db *pgxpool.Pool }

func NewService(db *pgxpool.Pool) *Service { return &Service{db: db} }

const cols = `d.id, d.code, d.name, d.manager_membership_id, d.status, d.created_at, d.updated_at`

func scan(row pgx.Row) (*Department, error) {
	var d Department
	if err := row.Scan(&d.ID, &d.Code, &d.Name, &d.ManagerMembershipID, &d.Status, &d.CreatedAt, &d.UpdatedAt); err != nil {
		return nil, err
	}
	return &d, nil
}

func cleanCode(s string) (string, error) {
	s = strings.TrimSpace(s)
	if n := utf8.RuneCountInString(s); n < 1 || n > 32 {
		return "", ErrInvalidInput
	}
	return s, nil
}

func cleanName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if n := utf8.RuneCountInString(s); n < 1 || n > 200 {
		return "", ErrInvalidInput
	}
	return s, nil
}

func validStatus(s string) bool { return s == "active" || s == "inactive" }

func (s *Service) List(ctx context.Context, orgID string, f Filter) (*Page, error) {
	if f.Status != "" && !validStatus(f.Status) {
		return nil, ErrInvalidInput
	}
	limit := dbx.ClampLimit(f.Limit)
	q := `SELECT ` + cols + ` FROM departments d WHERE d.organization_id=$1
		AND ($2='' OR d.status=$2)
		AND ($3='' OR d.name ILIKE '%'||$3||'%' OR d.code::text ILIKE '%'||$3||'%')`
	args := []any{orgID, f.Status, escapeLike(f.Q)}
	if f.Cursor != "" {
		parts, ok := dbx.DecodeCursor(f.Cursor, 2)
		if !ok || !dbx.IsUUID(parts[1]) {
			return nil, ErrInvalidInput
		}
		q += ` AND (d.code, d.id) > ($4::citext, $5::uuid)`
		args = append(args, parts[0], parts[1])
	}
	q += ` ORDER BY d.code, d.id LIMIT ` + strconv.Itoa(limit+1)
	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := &Page{Items: []Department{}}
	for rows.Next() {
		d, err := scan(rows)
		if err != nil {
			return nil, err
		}
		page.Items = append(page.Items, *d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		page.NextCursor = dbx.EncodeCursor(last.Code, last.ID)
	}
	return page, nil
}

func (s *Service) Get(ctx context.Context, orgID, id string) (*Detail, error) {
	if !dbx.IsUUID(id) {
		return nil, ErrNotFound
	}
	d, err := scan(s.db.QueryRow(ctx, `SELECT `+cols+` FROM departments d WHERE d.id=$1 AND d.organization_id=$2`, id, orgID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT m.id, u.id, u.full_name, u.email::text
		FROM department_members dm
		JOIN memberships m ON m.organization_id=dm.organization_id AND m.id=dm.membership_id
		JOIN users u ON u.id=m.user_id
		WHERE dm.department_id=$1 AND dm.organization_id=$2 ORDER BY u.full_name, m.id`, id, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &Detail{Department: *d, Members: []Member{}}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.MembershipID, &m.UserID, &m.FullName, &m.Email); err != nil {
			return nil, err
		}
		out.Members = append(out.Members, m)
	}
	return out, rows.Err()
}

// requireActiveMembership: membership harus ada di organisasi pemanggil dan berstatus active.
func requireActiveMembership(ctx context.Context, tx pgx.Tx, orgID, membershipID string, missing error) error {
	if !dbx.IsUUID(membershipID) {
		return missing
	}
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM memberships WHERE id=$1 AND organization_id=$2`, membershipID, orgID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return missing
	}
	if err != nil {
		return err
	}
	if status != "active" {
		return ErrInvalidInput
	}
	return nil
}

func (s *Service) Create(ctx context.Context, p auth.Principal, in CreateInput) (*Department, error) {
	code, err := cleanCode(in.Code)
	if err != nil {
		return nil, err
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if in.ManagerMembershipID != nil {
		if err := requireActiveMembership(ctx, tx, p.OrgID, *in.ManagerMembershipID, ErrInvalidInput); err != nil {
			return nil, err
		}
	}
	d, err := scan(tx.QueryRow(ctx, `INSERT INTO departments AS d (organization_id, code, name, manager_membership_id)
		VALUES ($1,$2,$3,$4) RETURNING `+cols, p.OrgID, code, name, in.ManagerMembershipID))
	if dbx.IsUniqueViolation(err) {
		return nil, ErrConflict
	}
	if err != nil {
		return nil, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "department.create", EntityType: "department", EntityID: d.ID,
		Metadata: map[string]any{"code": d.Code, "name": d.Name}}); err != nil {
		return nil, err
	}
	return d, tx.Commit(ctx)
}

func (s *Service) Update(ctx context.Context, p auth.Principal, id string, in UpdateInput) (*Department, error) {
	if !dbx.IsUUID(id) {
		return nil, ErrNotFound
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	cur, err := scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM departments d WHERE d.id=$1 AND d.organization_id=$2 FOR UPDATE`, id, p.OrgID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	changes := map[string]any{}
	if in.Name != nil {
		name, err := cleanName(*in.Name)
		if err != nil {
			return nil, err
		}
		if name != cur.Name {
			changes["name"] = map[string]any{"from": cur.Name, "to": name}
			cur.Name = name
		}
	}
	if in.Status != nil {
		if !validStatus(*in.Status) {
			return nil, ErrInvalidInput
		}
		if *in.Status != cur.Status {
			changes["status"] = map[string]any{"from": cur.Status, "to": *in.Status}
			cur.Status = *in.Status
		}
	}
	if in.Manager.Set {
		if in.Manager.Value != nil {
			if err := requireActiveMembership(ctx, tx, p.OrgID, *in.Manager.Value, ErrInvalidInput); err != nil {
				return nil, err
			}
		}
		if !equalPtr(in.Manager.Value, cur.ManagerMembershipID) {
			changes["manager_membership_id"] = map[string]any{"from": cur.ManagerMembershipID, "to": in.Manager.Value}
			cur.ManagerMembershipID = in.Manager.Value
		}
	}
	if len(changes) == 0 {
		return cur, nil
	}
	out, err := scan(tx.QueryRow(ctx, `UPDATE departments d SET name=$3, status=$4, manager_membership_id=$5, updated_at=now()
		WHERE d.id=$1 AND d.organization_id=$2 RETURNING `+cols, id, p.OrgID, cur.Name, cur.Status, cur.ManagerMembershipID))
	if err != nil {
		return nil, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "department.update", EntityType: "department", EntityID: id, Metadata: map[string]any{"changes": changes}}); err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}

// AddMember bersifat idempoten: menambahkan anggota yang sudah ada tidak mengubah apa pun.
func (s *Service) AddMember(ctx context.Context, p auth.Principal, deptID, membershipID string) error {
	if !dbx.IsUUID(deptID) {
		return ErrNotFound
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := lockDepartment(ctx, tx, p.OrgID, deptID); err != nil {
		return err
	}
	if err := requireActiveMembership(ctx, tx, p.OrgID, membershipID, ErrNotFound); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO department_members (organization_id, department_id, membership_id)
		VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, p.OrgID, deptID, membershipID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		if err := audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
			Action: "department.member_add", EntityType: "department", EntityID: deptID,
			Metadata: map[string]any{"membership_id": membershipID}}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Service) RemoveMember(ctx context.Context, p auth.Principal, deptID, membershipID string) error {
	if !dbx.IsUUID(deptID) || !dbx.IsUUID(membershipID) {
		return ErrNotFound
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := lockDepartment(ctx, tx, p.OrgID, deptID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM department_members WHERE organization_id=$1 AND department_id=$2 AND membership_id=$3`,
		p.OrgID, deptID, membershipID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "department.member_remove", EntityType: "department", EntityID: deptID,
		Metadata: map[string]any{"membership_id": membershipID}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func lockDepartment(ctx context.Context, tx pgx.Tx, orgID, id string) error {
	var x string
	err := tx.QueryRow(ctx, `SELECT id FROM departments WHERE id=$1 AND organization_id=$2 FOR SHARE`, id, orgID).Scan(&x)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func equalPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(s))
}
