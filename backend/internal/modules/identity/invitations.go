package identity

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
)

type PendingInvitation struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	RoleCode  string    `json:"role_code"`
	RoleName  string    `json:"role_name"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Service) ListPendingInvitations(ctx context.Context, orgID string) ([]PendingInvitation, error) {
	rows, err := s.db.Query(ctx, `SELECT i.id, i.email, r.code, r.name, i.expires_at, i.created_at
		FROM invitations i
		JOIN roles r ON r.organization_id=i.organization_id AND r.id=i.role_id
		WHERE i.organization_id=$1 AND i.status='pending' AND i.expires_at > now()
		ORDER BY i.created_at DESC LIMIT 100`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PendingInvitation{}
	for rows.Next() {
		var it PendingInvitation
		if err := rows.Scan(&it.ID, &it.Email, &it.RoleCode, &it.RoleName, &it.ExpiresAt, &it.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Service) RevokeInvitation(ctx context.Context, p auth.Principal, invitationID string) error {
	if !dbx.IsUUID(invitationID) {
		return ErrNotFound
	}
	return s.inTx(ctx, func(tx pgx.Tx) error {
		var email string
		err := tx.QueryRow(ctx, `UPDATE invitations
			SET status='revoked'
			WHERE organization_id=$1 AND id=$2 AND status='pending'
			RETURNING email`, p.OrgID, invitationID).Scan(&email)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			OrgID:             p.OrgID,
			ActorUserID:       p.UserID,
			ActorMembershipID: p.MembershipID,
			Action:            "invitation.revoke",
			EntityType:        "invitation",
			EntityID:          invitationID,
			Metadata:          map[string]any{"email": email},
		})
	})
}
