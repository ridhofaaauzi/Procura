package pr

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
)

type cleanItem struct {
	desc, qty, unit, price string
	notes                  *string
}

func validStatus(s string) bool {
	switch s {
	case StatusDraft, StatusInApproval, StatusApproved, StatusRejected, StatusCancelled:
		return true
	}
	return false
}

func between(s string, min, max int) bool {
	n := utf8.RuneCountInString(s)
	return n >= min && n <= max
}

func cleanOptional(in *string, max int) (*string, error) {
	if in == nil {
		return nil, nil
	}
	s := strings.TrimSpace(*in)
	if s == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(s) > max {
		return nil, ErrInvalidInput
	}
	return &s, nil
}

func cleanDate(in *string) (*string, error) {
	v, err := cleanOptional(in, 10)
	if err != nil || v == nil {
		return v, err
	}
	if _, perr := time.Parse("2006-01-02", *v); perr != nil {
		return nil, ErrInvalidInput
	}
	return v, nil
}

func cleanItems(in []ItemInput) ([]cleanItem, error) {
	if len(in) > maxItems {
		return nil, ErrInvalidInput
	}
	out := make([]cleanItem, 0, len(in))
	for _, it := range in {
		desc, unit := strings.TrimSpace(it.Description), strings.TrimSpace(it.Unit)
		if !between(desc, 1, 500) || !between(unit, 1, 32) {
			return nil, ErrInvalidInput
		}
		qty, zero, err := dbx.ParseDecimal(it.Quantity, 15, 3)
		if err != nil || zero {
			return nil, ErrInvalidInput
		}
		price, _, err := dbx.ParseDecimal(it.UnitPrice, 16, 2)
		if err != nil {
			return nil, ErrInvalidInput
		}
		notes, err := cleanOptional(it.Notes, 1000)
		if err != nil {
			return nil, err
		}
		out = append(out, cleanItem{desc, qty, unit, price, notes})
	}
	return out, nil
}

func insertItems(ctx context.Context, tx pgx.Tx, orgID, revID string, items []cleanItem) error {
	for i, it := range items {
		if _, err := tx.Exec(ctx, `INSERT INTO pr_items (organization_id, revision_id, line_no, description, quantity, unit, unit_price, notes)
			VALUES ($1,$2,$3,$4,$5::numeric,$6,$7::numeric,$8)`, orgID, revID, i+1, it.desc, it.qty, it.unit, it.price, it.notes); err != nil {
			return err
		}
	}
	return nil
}

// requireDepartment: departemen harus ada di organisasi, aktif, dan pemohon adalah anggotanya (P5).
func requireDepartment(ctx context.Context, tx pgx.Tx, p auth.Principal, deptID string) error {
	if !dbx.IsUUID(deptID) {
		return ErrInvalidInput
	}
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM departments d
		JOIN department_members dm ON dm.organization_id=d.organization_id AND dm.department_id=d.id
		WHERE d.id=$1 AND d.organization_id=$2 AND d.status='active' AND dm.membership_id=$3)`,
		deptID, p.OrgID, p.MembershipID).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return ErrInvalidInput
	}
	return nil
}
