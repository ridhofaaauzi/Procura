package pr

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
)

func scanPR(row pgx.Row) (*PR, error) {
	var p PR
	err := row.Scan(&p.ID, &p.Number, &p.Status, &p.DepartmentID, &p.DepartmentName, &p.RequesterMembershipID, &p.RequesterName,
		&p.CurrentRevisionNo, &p.Title, &p.NeededBy, &p.TotalAmount, &p.SubmittedAt, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Service) seeAll(ctx context.Context, p auth.Principal) (bool, error) {
	return s.perms.Has(ctx, p, "pr.read_all")
}

func (s *Service) List(ctx context.Context, p auth.Principal, f Filter) (*Page, error) {
	if f.Status != "" && !validStatus(f.Status) {
		return nil, ErrInvalidInput
	}
	if f.DepartmentID != "" && !dbx.IsUUID(f.DepartmentID) {
		return nil, ErrInvalidInput
	}
	all, err := s.seeAll(ctx, p)
	if err != nil {
		return nil, err
	}
	limit := dbx.ClampLimit(f.Limit)
	where := []string{"p.organization_id=$1"}
	args := []any{p.OrgID}
	// add menambahkan kondisi; setiap %d pada cond diisi nomor parameter dari nilai v secara berurutan.
	add := func(cond string, v ...any) {
		idx := make([]any, len(v))
		for i, x := range v {
			args = append(args, x)
			idx[i] = len(args)
		}
		where = append(where, fmt.Sprintf(cond, idx...))
	}
	// Tanpa pr.read_all hanya PR sendiri; "mine" mempersempit untuk yang punya pr.read_all.
	if f.Mine || !all {
		add("p.requester_membership_id=$%d", p.MembershipID)
	}
	if f.Status != "" {
		add("p.status=$%d", f.Status)
	}
	if f.DepartmentID != "" {
		add("p.department_id=$%d", f.DepartmentID)
	}
	if q := escapeLike(f.Q); q != "" {
		add("(r.title ILIKE '%%'||$%[1]d||'%%' OR p.number ILIKE '%%'||$%[1]d||'%%')", q)
	}
	if f.Cursor != "" {
		parts, ok := dbx.DecodeCursor(f.Cursor, 2)
		ts, perr := time.Parse(time.RFC3339Nano, firstOr(parts, ""))
		if !ok || perr != nil || !dbx.IsUUID(parts[1]) {
			return nil, ErrInvalidInput
		}
		add("(p.created_at, p.id) < ($%d, $%d::uuid)", ts, parts[1])
	}
	q := `SELECT ` + prCols + prFrom + ` WHERE ` + strings.Join(where, " AND ") +
		` ORDER BY p.created_at DESC, p.id DESC LIMIT ` + strconv.Itoa(limit+1)
	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := &Page{Items: []PR{}}
	for rows.Next() {
		item, err := scanPR(rows)
		if err != nil {
			return nil, err
		}
		page.Items = append(page.Items, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		page.NextCursor = dbx.EncodeCursor(last.CreatedAt.UTC().Format(time.RFC3339Nano), last.ID)
	}
	return page, nil
}

func firstOr(p []string, def string) string {
	if len(p) > 0 {
		return p[0]
	}
	return def
}

// header memuat PR beserta pengecekan visibilitas: PR milik orang lain tanpa pr.read_all = tidak ditemukan.
func (s *Service) header(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, p auth.Principal, id string) (*PR, error) {
	if !dbx.IsUUID(id) {
		return nil, ErrNotFound
	}
	pr, err := scanPR(q.QueryRow(ctx, `SELECT `+prCols+prFrom+` WHERE p.id=$1 AND p.organization_id=$2`, id, p.OrgID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if pr.RequesterMembershipID != p.MembershipID {
		ok, err := s.canViewOthers(ctx, p, id)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrNotFound
		}
	}
	return pr, nil
}

// canViewOthers: PR milik orang lain boleh dibaca oleh pemegang pr.read_all dan oleh pihak yang
// memiliki task approval pada PR tersebut (W14).
func (s *Service) canViewOthers(ctx context.Context, p auth.Principal, prID string) (bool, error) {
	all, err := s.seeAll(ctx, p)
	if err != nil || all {
		return all, err
	}
	var involved bool
	err = s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM approval_tasks t JOIN approval_cycles c
		ON c.organization_id=t.organization_id AND c.id=t.cycle_id
		WHERE c.purchase_request_id=$1 AND t.membership_id=$2 AND t.organization_id=$3)`, prID, p.MembershipID, p.OrgID).Scan(&involved)
	return involved, err
}

func (s *Service) revision(ctx context.Context, orgID, prID string, no int) (*Revision, error) {
	var rev Revision
	var revID string
	err := s.db.QueryRow(ctx, `SELECT id, revision_no, title, justification, needed_by::text, submitted_at
		FROM pr_revisions WHERE organization_id=$1 AND purchase_request_id=$2 AND revision_no=$3`, orgID, prID, no).
		Scan(&revID, &rev.RevisionNo, &rev.Title, &rev.Justification, &rev.NeededBy, &rev.SubmittedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT id, line_no, description, quantity::text, unit, unit_price::text,
		ROUND(quantity*unit_price,2)::text, notes FROM pr_items WHERE revision_id=$1 ORDER BY line_no`, revID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rev.Items = []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.LineNo, &it.Description, &it.Quantity, &it.Unit, &it.UnitPrice, &it.LineTotal, &it.Notes); err != nil {
			return nil, err
		}
		rev.Items = append(rev.Items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	err = s.db.QueryRow(ctx, `SELECT COALESCE(SUM(ROUND(quantity*unit_price,2)),0)::text FROM pr_items WHERE revision_id=$1`, revID).Scan(&rev.TotalAmount)
	return &rev, err
}

func (s *Service) Get(ctx context.Context, p auth.Principal, id string) (*Detail, error) {
	head, err := s.header(ctx, s.db, p, id)
	if err != nil {
		return nil, err
	}
	rev, err := s.revision(ctx, p.OrgID, id, head.CurrentRevisionNo)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT r.revision_no, r.submitted_at,
		COALESCE((SELECT SUM(ROUND(i.quantity*i.unit_price,2)) FROM pr_items i WHERE i.revision_id=r.id),0)::text
		FROM pr_revisions r WHERE r.organization_id=$1 AND r.purchase_request_id=$2 ORDER BY r.revision_no`, p.OrgID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	d := &Detail{PR: *head, Revision: *rev, Revisions: []RevisionSummary{}}
	for rows.Next() {
		var rs RevisionSummary
		if err := rows.Scan(&rs.RevisionNo, &rs.SubmittedAt, &rs.TotalAmount); err != nil {
			return nil, err
		}
		d.Revisions = append(d.Revisions, rs)
	}
	return d, rows.Err()
}

func (s *Service) GetRevision(ctx context.Context, p auth.Principal, id string, no int) (*Revision, error) {
	if _, err := s.header(ctx, s.db, p, id); err != nil {
		return nil, err
	}
	return s.revision(ctx, p.OrgID, id, no)
}

func (s *Service) Timeline(ctx context.Context, p auth.Principal, id string) ([]TimelineEvent, error) {
	if _, err := s.header(ctx, s.db, p, id); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT a.action, u.full_name, a.metadata, a.created_at
		FROM audit_logs a LEFT JOIN users u ON u.id=a.actor_user_id
		WHERE a.organization_id=$1 AND a.entity_type='purchase_request' AND a.entity_id=$2
		ORDER BY a.created_at, a.id`, p.OrgID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TimelineEvent{}
	for rows.Next() {
		var e TimelineEvent
		if err := rows.Scan(&e.Action, &e.ActorName, &e.Metadata, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(s))
}
