// Package access: RBAC, custom grant/deny per membership, dan penegakan permission di backend.
//
// Aturan resolusi (TBD-01, keputusan: deny menang):
//
//	efektif = (permission role ∪ grant) − deny
//
// Role "owner" selalu memiliki seluruh permission dan tidak dapat diubah atau di-deny.
package access

import (
	"context"
	"errors"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/modules/subscription"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
)

var (
	ErrForbidden    = errors.New("tidak memiliki permission")
	ErrNotFound     = errors.New("data tidak ditemukan")
	ErrInvalidInput = errors.New("input tidak valid")
)

type Service struct {
	db  *pgxpool.Pool
	sub *subscription.Service
}

func NewService(db *pgxpool.Pool) *Service { return &Service{db: db} }

// WithSubscription memasang penegakan fitur paket (custom_rbac) untuk kustomisasi role dan override permission.
func (s *Service) WithSubscription(sub *subscription.Service) *Service {
	s.sub = sub
	return s
}

// Effective menghitung permission efektif dari komponennya (fungsi murni, mudah diuji).
func Effective(rolePerms, grants, denies []string) map[string]bool {
	set := map[string]bool{}
	for _, p := range rolePerms {
		set[p] = true
	}
	for _, p := range grants {
		set[p] = true
	}
	for _, p := range denies {
		delete(set, p)
	}
	return set
}

// Resolve memuat permission efektif sebuah membership pada organisasinya dalam satu query tunggal.
func (s *Service) Resolve(ctx context.Context, orgID, membershipID string) (map[string]bool, error) {
	rows, err := s.db.Query(ctx, `WITH member_role AS (
			SELECT m.id, m.role_id, r.code AS role_code
			FROM memberships m
			JOIN roles r ON r.organization_id=m.organization_id AND r.id=m.role_id
			WHERE m.id=$1 AND m.organization_id=$2
		)
		SELECT mr.role_code, perm.code
		FROM member_role mr
		LEFT JOIN LATERAL (
			SELECT p.code FROM permissions p WHERE mr.role_code='owner'
			UNION
			SELECT allowed.code FROM (
				SELECT rp.permission_code AS code
				FROM role_permissions rp
				WHERE mr.role_code<>'owner' AND rp.organization_id=$2 AND rp.role_id=mr.role_id
				UNION
				SELECT o.permission_code AS code
				FROM membership_permission_overrides o
				WHERE mr.role_code<>'owner' AND o.organization_id=$2 AND o.membership_id=mr.id AND o.effect='grant'
			) allowed
			WHERE NOT EXISTS (
				SELECT 1 FROM membership_permission_overrides d
				WHERE d.organization_id=$2 AND d.membership_id=mr.id AND d.effect='deny' AND d.permission_code=allowed.code
			)
		) perm ON true`, membershipID, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	set := map[string]bool{}
	found := false
	for rows.Next() {
		found = true
		var roleCode string
		var permCode *string
		if err := rows.Scan(&roleCode, &permCode); err != nil {
			return nil, err
		}
		if permCode != nil {
			set[*permCode] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrNotFound
	}
	return set, nil
}

// Querier dipenuhi pgx.Tx dan *pgxpool.Pool.
type Querier = interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// MembersWith mengembalikan membership aktif yang memiliki permission secara efektif, dengan aturan yang sama
// seperti Resolve: owner memiliki semuanya; selain itu (role atau grant) dikurangi deny. Memakai q (mis. transaksi
// pemanggil) agar tidak mengambil koneksi pool kedua di tengah transaksi.
func (s *Service) MembersWith(ctx context.Context, q Querier, orgID, perm string) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT m.id FROM memberships m JOIN roles r ON r.organization_id=m.organization_id AND r.id=m.role_id
		WHERE m.organization_id=$1 AND m.status='active' AND (
			r.code='owner' OR (
				(EXISTS (SELECT 1 FROM role_permissions rp WHERE rp.organization_id=m.organization_id AND rp.role_id=m.role_id AND rp.permission_code=$2)
				 OR EXISTS (SELECT 1 FROM membership_permission_overrides o WHERE o.membership_id=m.id AND o.permission_code=$2 AND o.effect='grant'))
				AND NOT EXISTS (SELECT 1 FROM membership_permission_overrides o WHERE o.membership_id=m.id AND o.permission_code=$2 AND o.effect='deny')))
		ORDER BY m.id`, orgID, perm)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Service) Has(ctx context.Context, p auth.Principal, code string) (bool, error) {
	set, err := s.Resolve(ctx, p.OrgID, p.MembershipID)
	if err != nil {
		return false, err
	}
	return set[code], nil
}

func (s *Service) allPermissions(ctx context.Context) ([]string, error) {
	return s.queryStrings(ctx, `SELECT code FROM permissions ORDER BY code`)
}

func (s *Service) queryStrings(ctx context.Context, sql string, args ...any) ([]string, error) {
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// requireHeld: pemanggil hanya boleh memberi permission yang ia miliki sendiri (anti eskalasi).
func (s *Service) requireHeld(ctx context.Context, p auth.Principal, perms []string) error {
	set, err := s.Resolve(ctx, p.OrgID, p.MembershipID)
	if err != nil {
		return err
	}
	for _, perm := range perms {
		if !set[perm] {
			return ErrForbidden
		}
	}
	return nil
}

func (s *Service) validPermissions(ctx context.Context, perms []string) error {
	all, err := s.allPermissions(ctx)
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, a := range all {
		known[a] = true
	}
	for _, p := range perms {
		if !known[p] {
			return ErrInvalidInput
		}
	}
	return nil
}

// CanAssignRole: role target tidak boleh owner dan permission-nya harus bagian dari permission pemanggil.
func (s *Service) CanAssignRole(ctx context.Context, p auth.Principal, roleCode string) error {
	if roleCode == "" || roleCode == "owner" {
		return ErrInvalidInput
	}
	perms, err := s.queryStrings(ctx, `SELECT rp.permission_code FROM roles r
		JOIN role_permissions rp ON rp.organization_id=r.organization_id AND rp.role_id=r.id
		WHERE r.organization_id=$1 AND r.code=$2`, p.OrgID, roleCode)
	if err != nil {
		return err
	}
	var exists bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM roles WHERE organization_id=$1 AND code=$2)`, p.OrgID, roleCode).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrInvalidInput
	}
	return s.requireHeld(ctx, p, perms)
}

// ---------- Katalog, role, anggota ----------

type Permission struct {
	Code        string `json:"code"`
	Description string `json:"description"`
}

func (s *Service) ListPermissions(ctx context.Context) ([]Permission, error) {
	rows, err := s.db.Query(ctx, `SELECT code, description FROM permissions ORDER BY code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Permission{}
	for rows.Next() {
		var p Permission
		if err := rows.Scan(&p.Code, &p.Description); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

type Role struct {
	ID          string   `json:"id"`
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	IsSystem    bool     `json:"is_system"`
	Permissions []string `json:"permissions"`
}

func (s *Service) ListRoles(ctx context.Context, orgID string) ([]Role, error) {
	rows, err := s.db.Query(ctx, `SELECT r.id, r.code, r.name, r.is_system,
		COALESCE(array_agg(rp.permission_code ORDER BY rp.permission_code) FILTER (WHERE rp.permission_code IS NOT NULL), '{}')
		FROM roles r LEFT JOIN role_permissions rp ON rp.organization_id=r.organization_id AND rp.role_id=r.id
		WHERE r.organization_id=$1 GROUP BY r.id ORDER BY r.name`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Role{}
	for rows.Next() {
		var r Role
		if err := rows.Scan(&r.ID, &r.Code, &r.Name, &r.IsSystem, &r.Permissions); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SetRolePermissions mengganti permission sebuah role. Role owner tidak dapat diubah, dan
// pemanggil hanya boleh menambahkan permission yang ia miliki.
func (s *Service) SetRolePermissions(ctx context.Context, p auth.Principal, roleID string, perms []string) error {
	if s.sub != nil {
		if err := s.sub.RequireFeature(ctx, p.OrgID, subscription.FeatureCustomRBAC); err != nil {
			return err
		}
	}
	if !dbx.IsUUID(roleID) {
		return ErrNotFound
	}
	perms = dedupe(perms)
	if err := s.validPermissions(ctx, perms); err != nil {
		return err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var code string
	err = tx.QueryRow(ctx, `SELECT code FROM roles WHERE id=$1 AND organization_id=$2 FOR UPDATE`, roleID, p.OrgID).Scan(&code)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if code == "owner" {
		return ErrForbidden
	}
	rows, err := tx.Query(ctx, `SELECT permission_code FROM role_permissions WHERE role_id=$1 AND organization_id=$2`, roleID, p.OrgID)
	if err != nil {
		return err
	}
	current := map[string]bool{}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			rows.Close()
			return err
		}
		current[c] = true
	}
	rows.Close()
	var added []string
	for _, perm := range perms {
		if !current[perm] {
			added = append(added, perm)
		}
	}
	if err := s.requireHeld(ctx, p, added); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM role_permissions WHERE role_id=$1 AND organization_id=$2`, roleID, p.OrgID); err != nil {
		return err
	}
	for _, perm := range perms {
		if _, err := tx.Exec(ctx, `INSERT INTO role_permissions (organization_id, role_id, permission_code) VALUES ($1,$2,$3)`, p.OrgID, roleID, perm); err != nil {
			return err
		}
	}
	want := map[string]bool{}
	for _, perm := range perms {
		want[perm] = true
	}
	removed := []string{}
	for c := range current {
		if !want[c] {
			removed = append(removed, c)
		}
	}
	sort.Strings(removed)
	if added == nil {
		added = []string{}
	}
	sort.Strings(added)
	if err := audit.Record(ctx, tx, actorEntry(p, "role.permissions_update", "role", roleID,
		map[string]any{"role": code, "added": added, "removed": removed})); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type Member struct {
	MembershipID string `json:"membership_id"`
	UserID       string `json:"user_id"`
	Email        string `json:"email"`
	FullName     string `json:"full_name"`
	Role         string `json:"role"`
	Status       string `json:"status"`
}

func (s *Service) ListMembers(ctx context.Context, orgID string) ([]Member, error) {
	rows, err := s.db.Query(ctx, `SELECT m.id, u.id, u.email, u.full_name, r.code, m.status FROM memberships m
		JOIN users u ON u.id=m.user_id
		JOIN roles r ON r.organization_id=m.organization_id AND r.id=m.role_id
		WHERE m.organization_id=$1 AND m.status<>'removed' ORDER BY u.full_name`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.MembershipID, &m.UserID, &m.Email, &m.FullName, &m.Role, &m.Status); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// targetRole mengambil role anggota; ErrNotFound bila membership bukan milik organisasi ini (tenant-safe).
func (s *Service) targetRole(ctx context.Context, orgID, membershipID string) (string, error) {
	if !dbx.IsUUID(membershipID) { // ID malformed = tidak ditemukan, bukan error database (500)
		return "", ErrNotFound
	}
	var code string
	err := s.db.QueryRow(ctx, `SELECT r.code FROM memberships m JOIN roles r
		ON r.organization_id=m.organization_id AND r.id=m.role_id
		WHERE m.id=$1 AND m.organization_id=$2 AND m.status<>'removed'`, membershipID, orgID).Scan(&code)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return code, err
}

func (s *Service) ChangeMemberRole(ctx context.Context, p auth.Principal, membershipID, roleCode string) error {
	cur, err := s.targetRole(ctx, p.OrgID, membershipID)
	if err != nil {
		return err
	}
	if cur == "owner" {
		return ErrForbidden
	}
	if err := s.CanAssignRole(ctx, p, roleCode); err != nil {
		return err
	}
	return s.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE memberships SET role_id=(SELECT id FROM roles WHERE organization_id=$2 AND code=$3), updated_at=now()
			WHERE id=$1 AND organization_id=$2`, membershipID, p.OrgID, roleCode)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return audit.Record(ctx, tx, actorEntry(p, "membership.role_change", "membership", membershipID,
			map[string]any{"from": cur, "to": roleCode}))
	})
}

type Override struct {
	Permission string `json:"permission"`
	Effect     string `json:"effect"`
}

type MemberPermissions struct {
	Role      string     `json:"role"`
	Effective []string   `json:"effective"`
	Overrides []Override `json:"overrides"`
}

func (s *Service) MemberPermissions(ctx context.Context, orgID, membershipID string) (*MemberPermissions, error) {
	role, err := s.targetRole(ctx, orgID, membershipID)
	if err != nil {
		return nil, err
	}
	set, err := s.Resolve(ctx, orgID, membershipID)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT permission_code, effect FROM membership_permission_overrides
		WHERE membership_id=$1 AND organization_id=$2 ORDER BY permission_code`, membershipID, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &MemberPermissions{Role: role, Effective: sortedKeys(set), Overrides: []Override{}}
	for rows.Next() {
		var o Override
		if err := rows.Scan(&o.Permission, &o.Effect); err != nil {
			return nil, err
		}
		out.Overrides = append(out.Overrides, o)
	}
	return out, rows.Err()
}

// SetOverride membuat/mengubah grant atau deny. Owner tidak dapat di-override; grant hanya
// untuk permission yang dimiliki pemanggil.
func (s *Service) SetOverride(ctx context.Context, p auth.Principal, membershipID, permission, effect string) error {
	if s.sub != nil {
		if err := s.sub.RequireFeature(ctx, p.OrgID, subscription.FeatureCustomRBAC); err != nil {
			return err
		}
	}
	if effect != "grant" && effect != "deny" {
		return ErrInvalidInput
	}
	if err := s.validPermissions(ctx, []string{permission}); err != nil {
		return err
	}
	role, err := s.targetRole(ctx, p.OrgID, membershipID)
	if err != nil {
		return err
	}
	if role == "owner" {
		return ErrForbidden
	}
	if effect == "grant" {
		if err := s.requireHeld(ctx, p, []string{permission}); err != nil {
			return err
		}
	}
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO membership_permission_overrides (organization_id, membership_id, permission_code, effect, created_by)
			VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT (membership_id, permission_code) DO UPDATE SET effect=EXCLUDED.effect, created_by=EXCLUDED.created_by, created_at=now()`,
			p.OrgID, membershipID, permission, effect, p.MembershipID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, actorEntry(p, "permission.override_set", "membership", membershipID,
			map[string]any{"permission": permission, "effect": effect}))
	})
}

func (s *Service) RemoveOverride(ctx context.Context, p auth.Principal, membershipID, permission string) error {
	role, err := s.targetRole(ctx, p.OrgID, membershipID)
	if err != nil {
		return err
	}
	if role == "owner" {
		return ErrForbidden
	}
	return s.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM membership_permission_overrides WHERE membership_id=$1 AND organization_id=$2 AND permission_code=$3`,
			membershipID, p.OrgID, permission)
		if err != nil || tag.RowsAffected() == 0 {
			return err // tidak ada yang dihapus: tidak perlu dicatat
		}
		return audit.Record(ctx, tx, actorEntry(p, "permission.override_remove", "membership", membershipID,
			map[string]any{"permission": permission}))
	})
}

func (s *Service) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

func actorEntry(p auth.Principal, action, entityType, entityID string, md map[string]any) audit.Entry {
	return audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: action, EntityType: entityType, EntityID: entityID, Metadata: md}
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
