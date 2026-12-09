package access

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/modules/subscription"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
)

var (
	ErrConflict = errors.New("role sudah ada atau masih digunakan oleh anggota/undangan aktif")
	roleCodeRe  = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,39}$`)
)

type CreateRoleInput struct {
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
}

func (s *Service) CreateRole(ctx context.Context, p auth.Principal, in CreateRoleInput) (*Role, error) {
	if s.sub != nil {
		if err := s.sub.RequireFeature(ctx, p.OrgID, subscription.FeatureCustomRBAC); err != nil {
			return nil, err
		}
	}
	code := strings.ToLower(strings.TrimSpace(in.Code))
	name := strings.TrimSpace(in.Name)
	if !roleCodeRe.MatchString(code) || code == "owner" || utf8.RuneCountInString(name) < 2 || utf8.RuneCountInString(name) > 80 {
		return nil, ErrInvalidInput
	}

	callerPerms, err := s.Resolve(ctx, p.OrgID, p.MembershipID)
	if err != nil {
		return nil, err
	}

	// Dedup & validasi anti-eskalasi: pembuat hanya boleh memberi permission yang dimilikinya sendiri.
	seen := make(map[string]struct{}, len(in.Permissions))
	cleanPerms := make([]string, 0, len(in.Permissions))
	for _, perm := range in.Permissions {
		perm = strings.TrimSpace(perm)
		if perm == "" {
			continue
		}
		if _, dup := seen[perm]; dup {
			continue
		}
		if !callerPerms[perm] {
			return nil, ErrForbidden
		}
		seen[perm] = struct{}{}
		cleanPerms = append(cleanPerms, perm)
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Validasi bahwa seluruh permission ada di katalog permissions.
	if len(cleanPerms) > 0 {
		var validCount int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM permissions WHERE code = ANY($1)`, cleanPerms).Scan(&validCount); err != nil {
			return nil, err
		}
		if validCount != len(cleanPerms) {
			return nil, ErrInvalidInput
		}
	}

	var roleID string
	err = tx.QueryRow(ctx, `INSERT INTO roles (organization_id, code, name, is_system)
		VALUES ($1, $2, $3, false) RETURNING id`, p.OrgID, code, name).Scan(&roleID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrConflict
		}
		return nil, err
	}

	for _, perm := range cleanPerms {
		if _, err := tx.Exec(ctx, `INSERT INTO role_permissions (organization_id, role_id, permission_code)
			VALUES ($1, $2, $3)`, p.OrgID, roleID, perm); err != nil {
			return nil, err
		}
	}

	if err := audit.Record(ctx, tx, audit.Entry{
		OrgID:             p.OrgID,
		ActorUserID:       p.UserID,
		ActorMembershipID: p.MembershipID,
		Action:            "role.create",
		EntityType:        "role",
		EntityID:          roleID,
		Metadata:          map[string]any{"code": code, "name": name, "permissions": cleanPerms},
	}); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &Role{
		ID:          roleID,
		Code:        code,
		Name:        name,
		IsSystem:    false,
		Permissions: cleanPerms,
	}, nil
}

func (s *Service) DeleteRole(ctx context.Context, p auth.Principal, roleID string) error {
	if s.sub != nil {
		if err := s.sub.RequireFeature(ctx, p.OrgID, subscription.FeatureCustomRBAC); err != nil {
			return err
		}
	}
	if !dbx.IsUUID(roleID) {
		return ErrNotFound
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var code, name string
	var isSystem bool
	err = tx.QueryRow(ctx, `SELECT code, name, is_system FROM roles WHERE organization_id=$1 AND id=$2 FOR UPDATE`,
		p.OrgID, roleID).Scan(&code, &name, &isSystem)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if isSystem {
		return ErrForbidden
	}

	var inUse bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM memberships WHERE organization_id=$1 AND role_id=$2
			UNION ALL
			SELECT 1 FROM invitations WHERE organization_id=$1 AND role_id=$2 AND status IN ('pending','accepted')
		)`, p.OrgID, roleID).Scan(&inUse); err != nil {
		return err
	}
	if inUse {
		return ErrConflict
	}

	if _, err := tx.Exec(ctx, `DELETE FROM invitations WHERE organization_id=$1 AND role_id=$2 AND status IN ('revoked','expired')`, p.OrgID, roleID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM role_permissions WHERE organization_id=$1 AND role_id=$2`, p.OrgID, roleID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM roles WHERE organization_id=$1 AND id=$2`, p.OrgID, roleID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return ErrConflict
		}
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		OrgID:             p.OrgID,
		ActorUserID:       p.UserID,
		ActorMembershipID: p.MembershipID,
		Action:            "role.delete",
		EntityType:        "role",
		EntityID:          roleID,
		Metadata:          map[string]any{"code": code, "name": name},
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
