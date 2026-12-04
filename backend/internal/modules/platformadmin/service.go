// Package platformadmin mengelola operasional lintas-organisasi (superadmin):
// autentikasi terpisah, KPI platform, manajemen status organisasi, override paket (termasuk Enterprise),
// serta pemantauan invoice, webhook Midtrans, dan audit log operator.
package platformadmin

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/modules/subscription"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
)

var (
	ErrInvalidInput       = errors.New("input tidak valid")
	ErrInvalidCredentials = errors.New("email atau password salah")
	ErrUnauthenticated    = errors.New("autentikasi platform admin diperlukan")
	ErrNotFound           = errors.New("data tidak ditemukan")
	ErrEmailTaken         = errors.New("email platform admin sudah terdaftar")
)

const (
	MinPasswordLen = 12
	MaxPasswordLen = 128
)

var dummyHash, _ = auth.HashPassword("dummy-platform-admin-password")

type Meta struct{ UserAgent, IP string }

type Service struct {
	db          *pgxpool.Pool
	tokens      *auth.PlatformTokenIssuer
	sub         *subscription.Service
	now         func() time.Time
	maxFailures int
	lockout     time.Duration
}

func NewService(db *pgxpool.Pool, tokens *auth.PlatformTokenIssuer) *Service {
	return &Service{
		db:          db,
		tokens:      tokens,
		now:         time.Now,
		maxFailures: 5,
		lockout:     15 * time.Minute,
	}
}

func (s *Service) WithSubscription(sub *subscription.Service) *Service {
	s.sub = sub
	return s
}

func (s *Service) WithLockout(max int, d time.Duration) *Service {
	s.maxFailures, s.lockout = max, d
	return s
}

type AdminProfile struct {
	ID          string     `json:"id"`
	Email       string     `json:"email"`
	FullName    string     `json:"full_name"`
	Status      string     `json:"status"`
	LastLoginAt *time.Time `json:"last_login_at"`
}

type AdminSession struct {
	AccessToken   string       `json:"access_token"`
	AccessExpires time.Time    `json:"access_expires_at"`
	Admin         AdminProfile `json:"admin"`
}

// CreateAdmin membuat akun operator platform baru (dipakai CLI cmd/platform-admin dan tes, tidak dibuka via HTTP publik).
func (s *Service) CreateAdmin(ctx context.Context, email, password, fullName string) (*AdminProfile, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	fullName = strings.TrimSpace(fullName)
	if !strings.Contains(email, "@") || len(password) < MinPasswordLen || len(password) > MaxPasswordLen || fullName == "" {
		return nil, ErrInvalidInput
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	var prof AdminProfile
	err = s.db.QueryRow(ctx, `INSERT INTO platform_admins (email, password_hash, full_name)
		VALUES ($1, $2, $3)
		RETURNING id, email, full_name, status, last_login_at`, email, hash, fullName).Scan(
		&prof.ID, &prof.Email, &prof.FullName, &prof.Status, &prof.LastLoginAt)
	if err != nil {
		if strings.Contains(err.Error(), "23505") {
			return nil, ErrEmailTaken
		}
		return nil, err
	}
	return &prof, nil
}

func (s *Service) Login(ctx context.Context, email, password string, meta Meta) (*AdminSession, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(password) > MaxPasswordLen {
		return nil, ErrInvalidCredentials
	}
	var prof AdminProfile
	var hash string
	var locked bool
	err := s.db.QueryRow(ctx, `SELECT id, email, full_name, status, last_login_at, password_hash,
			(locked_until IS NOT NULL AND locked_until > now())
		FROM platform_admins WHERE email = $1`, email).Scan(
		&prof.ID, &prof.Email, &prof.FullName, &prof.Status, &prof.LastLoginAt, &hash, &locked)
	if errors.Is(err, pgx.ErrNoRows) {
		_, _ = auth.VerifyPassword(password, dummyHash)
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	if locked {
		_, _ = auth.VerifyPassword(password, dummyHash)
		return nil, ErrInvalidCredentials
	}
	ok, _ := auth.VerifyPassword(password, hash)
	if !ok || prof.Status != "active" {
		s.recordLoginFailure(ctx, prof.ID, meta)
		return nil, ErrInvalidCredentials
	}

	now := s.now().UTC()
	if _, err := s.db.Exec(ctx, `UPDATE platform_admins
		SET failed_login_count = 0, locked_until = NULL, last_login_at = $2, updated_at = now()
		WHERE id = $1`, prof.ID, now); err != nil {
		return nil, err
	}
	prof.LastLoginAt = &now

	tok, exp, err := s.tokens.Issue(auth.PlatformPrincipal{AdminID: prof.ID, Email: prof.Email}, now)
	if err != nil {
		return nil, err
	}
	_ = s.recordAudit(ctx, s.db, prof.ID, "admin.login", nil, "platform_admin", prof.ID, map[string]any{}, meta)
	return &AdminSession{AccessToken: tok, AccessExpires: exp, Admin: prof}, nil
}

func (s *Service) recordLoginFailure(ctx context.Context, adminID string, meta Meta) {
	_ = s.recordAudit(ctx, s.db, adminID, "admin.login_failed", nil, "platform_admin", adminID, map[string]any{}, meta)
	if s.maxFailures <= 0 {
		return
	}
	_, _ = s.db.Exec(ctx, `WITH cur AS (
			SELECT id, CASE WHEN locked_until IS NOT NULL AND locked_until <= now() THEN 0 ELSE failed_login_count END AS c
			FROM platform_admins WHERE id = $1 FOR UPDATE)
		UPDATE platform_admins pa SET failed_login_count = cur.c + 1,
			locked_until = CASE WHEN cur.c + 1 >= $2 THEN now() + ($3 * interval '1 second') ELSE NULL END
		FROM cur WHERE pa.id = cur.id`, adminID, s.maxFailures, s.lockout.Seconds())
}

func (s *Service) Authenticate(ctx context.Context, adminID string) error {
	if !dbx.IsUUID(adminID) {
		return ErrUnauthenticated
	}
	var active bool
	if err := s.db.QueryRow(ctx, `SELECT status = 'active' FROM platform_admins WHERE id = $1`, adminID).Scan(&active); err != nil || !active {
		return ErrUnauthenticated
	}
	return nil
}

func (s *Service) Me(ctx context.Context, adminID string) (*AdminProfile, error) {
	var prof AdminProfile
	err := s.db.QueryRow(ctx, `SELECT id, email, full_name, status, last_login_at
		FROM platform_admins WHERE id = $1 AND status = 'active'`, adminID).Scan(
		&prof.ID, &prof.Email, &prof.FullName, &prof.Status, &prof.LastLoginAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUnauthenticated
	}
	return &prof, err
}

// ---------- Overview KPI ----------

type Overview struct {
	TotalOrganizations     int            `json:"total_organizations"`
	ActiveOrganizations    int            `json:"active_organizations"`
	SuspendedOrganizations int            `json:"suspended_organizations"`
	PastDueOrganizations   int            `json:"past_due_organizations"`
	TotalActiveUsers       int            `json:"total_active_users"`
	PlansBreakdown         map[string]int `json:"plans_breakdown"`
	MRRIDR                 int64          `json:"mrr_idr"`
	OpenInvoices           int            `json:"open_invoices"`
	PaidInvoices30d        int            `json:"paid_invoices_30d"`
	Revenue30dIDR          int64          `json:"revenue_30d_idr"`
}

func (s *Service) Overview(ctx context.Context) (*Overview, error) {
	ov := &Overview{PlansBreakdown: map[string]int{"starter": 0, "growth": 0, "enterprise": 0}}
	if err := s.db.QueryRow(ctx, `SELECT
		count(*),
		count(*) FILTER (WHERE status = 'active'),
		count(*) FILTER (WHERE status = 'suspended')
		FROM organizations`).Scan(&ov.TotalOrganizations, &ov.ActiveOrganizations, &ov.SuspendedOrganizations); err != nil {
		return nil, err
	}
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM users WHERE status = 'active'`).Scan(&ov.TotalActiveUsers); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT os.plan_code, count(*),
			count(*) FILTER (WHERE os.status = 'past_due'),
			COALESCE(SUM(CASE WHEN os.status = 'active' THEN p.price_idr ELSE 0 END), 0)
		FROM organization_subscriptions os
		JOIN plans p ON p.code = os.plan_code
		GROUP BY os.plan_code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		var cnt, pastDue int
		var mrr int64
		if err := rows.Scan(&code, &cnt, &pastDue, &mrr); err != nil {
			return nil, err
		}
		ov.PlansBreakdown[code] = cnt
		ov.PastDueOrganizations += pastDue
		ov.MRRIDR += mrr
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.db.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE status = 'open'),
		count(*) FILTER (WHERE status = 'paid' AND paid_at >= now() - interval '30 days'),
		COALESCE(SUM(amount_idr) FILTER (WHERE status = 'paid' AND paid_at >= now() - interval '30 days'), 0)
		FROM subscription_invoices`).Scan(&ov.OpenInvoices, &ov.PaidInvoices30d, &ov.Revenue30dIDR); err != nil {
		return nil, err
	}
	return ov, nil
}

// ---------- Organizations Management ----------

type OrgSummary struct {
	ID                 string     `json:"id"`
	Name               string     `json:"name"`
	Slug               string     `json:"slug"`
	Status             string     `json:"status"`
	PlanCode           string     `json:"plan_code"`
	PlanName           string     `json:"plan_name"`
	SubscriptionStatus string     `json:"subscription_status"`
	CurrentPeriodEnd   *time.Time `json:"current_period_end"`
	GracePeriodEndsAt  *time.Time `json:"grace_period_ends_at"`
	CancelAtPeriodEnd  bool       `json:"cancel_at_period_end"`
	ActiveMembers      int        `json:"active_members"`
	MaxActiveMembers   *int       `json:"max_active_members"`
	CreatedAt          time.Time  `json:"created_at"`
}

type OrgPage struct {
	Items      []OrgSummary `json:"items"`
	NextCursor string       `json:"next_cursor,omitempty"`
}

type OrgFilter struct {
	Query  string
	Plan   string
	Status string
}

func (s *Service) ListOrganizations(ctx context.Context, f OrgFilter, limit int, cursor string) (*OrgPage, error) {
	limit = dbx.ClampLimit(limit)
	q := `SELECT o.id, o.name, o.slug, o.status,
		COALESCE(os.plan_code, 'starter'), COALESCE(p.name, 'Starter'), COALESCE(os.status, 'active'),
		os.current_period_end, os.grace_period_ends_at, COALESCE(os.cancel_at_period_end, false),
		(SELECT count(*) FROM memberships m WHERE m.organization_id = o.id AND m.status = 'active'),
		p.max_active_members, o.created_at
		FROM organizations o
		LEFT JOIN organization_subscriptions os ON os.organization_id = o.id
		LEFT JOIN plans p ON p.code = os.plan_code
		WHERE 1=1`
	args := []any{}
	idx := 1
	if s := strings.TrimSpace(f.Query); s != "" {
		q += ` AND (o.name ILIKE $` + strconv.Itoa(idx) + ` OR o.slug ILIKE $` + strconv.Itoa(idx) + `)`
		args = append(args, "%"+s+"%")
		idx++
	}
	if p := strings.TrimSpace(strings.ToLower(f.Plan)); p != "" {
		q += ` AND os.plan_code = $` + strconv.Itoa(idx)
		args = append(args, p)
		idx++
	}
	if st := strings.TrimSpace(strings.ToLower(f.Status)); st != "" {
		q += ` AND o.status = $` + strconv.Itoa(idx)
		args = append(args, st)
		idx++
	}
	if cursor != "" {
		parts, ok := dbx.DecodeCursor(cursor, 2)
		if !ok || !dbx.IsUUID(parts[1]) {
			return nil, ErrInvalidInput
		}
		ts, err := time.Parse(time.RFC3339Nano, parts[0])
		if err != nil {
			return nil, ErrInvalidInput
		}
		q += ` AND (o.created_at, o.id) < ($` + strconv.Itoa(idx) + `, $` + strconv.Itoa(idx+1) + `::uuid)`
		args = append(args, ts, parts[1])
		idx += 2
	}
	q += ` ORDER BY o.created_at DESC, o.id DESC LIMIT ` + strconv.Itoa(limit+1)

	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	page := &OrgPage{Items: []OrgSummary{}}
	for rows.Next() {
		var o OrgSummary
		if err := rows.Scan(&o.ID, &o.Name, &o.Slug, &o.Status, &o.PlanCode, &o.PlanName, &o.SubscriptionStatus,
			&o.CurrentPeriodEnd, &o.GracePeriodEndsAt, &o.CancelAtPeriodEnd, &o.ActiveMembers, &o.MaxActiveMembers, &o.CreatedAt); err != nil {
			return nil, err
		}
		page.Items = append(page.Items, o)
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

func (s *Service) UpdateOrganizationStatus(ctx context.Context, admin auth.PlatformPrincipal, orgID, status, reason string, meta Meta) (*OrgSummary, error) {
	status = strings.TrimSpace(strings.ToLower(status))
	reason = strings.TrimSpace(reason)
	if !dbx.IsUUID(orgID) || (status != "active" && status != "suspended") || len(reason) < 3 {
		return nil, ErrInvalidInput
	}

	var out *OrgSummary
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var oldStatus string
		if err := tx.QueryRow(ctx, `SELECT status FROM organizations WHERE id = $1 FOR UPDATE`, orgID).Scan(&oldStatus); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE organizations SET status = $2, updated_at = now() WHERE id = $1`, orgID, status); err != nil {
			return err
		}
		md := map[string]any{"from_status": oldStatus, "to_status": status, "reason": reason, "admin_email": admin.Email}
		if err := s.recordAudit(ctx, tx, admin.AdminID, "organization.status_change", &orgID, "organization", orgID, md, meta); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{
			OrgID: orgID, Action: "organization.status_change", EntityType: "organization", EntityID: orgID, Metadata: md,
		}); err != nil {
			return err
		}
		var err error
		out, err = s.getOrgSummary(ctx, tx, orgID)
		return err
	})
	return out, err
}

type UpdatePlanInput struct {
	PlanCode   string `json:"plan_code"`
	Status     string `json:"status"`
	PeriodDays int    `json:"period_days"`
	Note       string `json:"note"`
}

func (s *Service) UpdateOrganizationPlan(ctx context.Context, admin auth.PlatformPrincipal, orgID string, in UpdatePlanInput, meta Meta) (*OrgSummary, error) {
	in.PlanCode = strings.TrimSpace(strings.ToLower(in.PlanCode))
	in.Status = strings.TrimSpace(strings.ToLower(in.Status))
	in.Note = strings.TrimSpace(in.Note)
	if in.Status == "" {
		in.Status = "active"
	}
	if !dbx.IsUUID(orgID) ||
		(in.PlanCode != subscription.PlanStarter && in.PlanCode != subscription.PlanGrowth && in.PlanCode != subscription.PlanEnterprise) ||
		(in.Status != "active" && in.Status != "trialing" && in.Status != "past_due" && in.Status != "cancelled") ||
		in.PeriodDays < 0 || in.PeriodDays > 3650 {
		return nil, ErrInvalidInput
	}

	var out *OrgSummary
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var oldPlan, oldStatus string
		err := tx.QueryRow(ctx, `SELECT plan_code, status FROM organization_subscriptions WHERE organization_id = $1 FOR UPDATE`, orgID).Scan(&oldPlan, &oldStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}

		now := s.now().UTC()
		var periodEnd *time.Time
		if in.PlanCode != subscription.PlanStarter {
			days := in.PeriodDays
			if days == 0 {
				if in.PlanCode == subscription.PlanEnterprise {
					days = 365
				} else {
					days = 30
				}
			}
			end := now.AddDate(0, 0, days)
			periodEnd = &end
		}
		var graceEnd *time.Time
		if in.Status == "past_due" {
			g := now.Add(7 * 24 * time.Hour)
			graceEnd = &g
		}

		if _, err := tx.Exec(ctx, `UPDATE organization_subscriptions
			SET plan_code = $2,
			    status = $3,
			    current_period_start = $4,
			    current_period_end = $5,
			    grace_period_ends_at = $6,
			    cancel_at_period_end = false,
			    provider = CASE WHEN $2 = 'starter' THEN NULL ELSE 'manual' END,
			    updated_at = now()
			WHERE organization_id = $1`, orgID, in.PlanCode, in.Status, now, periodEnd, graceEnd); err != nil {
			return err
		}

		md := map[string]any{
			"from_plan":   oldPlan,
			"to_plan":     in.PlanCode,
			"from_status": oldStatus,
			"to_status":   in.Status,
			"period_days": in.PeriodDays,
			"note":        in.Note,
			"admin_email": admin.Email,
		}
		if err := s.recordAudit(ctx, tx, admin.AdminID, "subscription.admin_plan_override", &orgID, "subscription", orgID, md, meta); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{
			OrgID: orgID, Action: "subscription.admin_plan_override", EntityType: "subscription", EntityID: orgID, Metadata: md,
		}); err != nil {
			return err
		}
		out, err = s.getOrgSummary(ctx, tx, orgID)
		return err
	})
	return out, err
}

func (s *Service) getOrgSummary(ctx context.Context, q subscription.Querier, orgID string) (*OrgSummary, error) {
	var o OrgSummary
	err := q.QueryRow(ctx, `SELECT o.id, o.name, o.slug, o.status,
		COALESCE(os.plan_code, 'starter'), COALESCE(p.name, 'Starter'), COALESCE(os.status, 'active'),
		os.current_period_end, os.grace_period_ends_at, COALESCE(os.cancel_at_period_end, false),
		(SELECT count(*) FROM memberships m WHERE m.organization_id = o.id AND m.status = 'active'),
		p.max_active_members, o.created_at
		FROM organizations o
		LEFT JOIN organization_subscriptions os ON os.organization_id = o.id
		LEFT JOIN plans p ON p.code = os.plan_code
		WHERE o.id = $1`, orgID).Scan(
		&o.ID, &o.Name, &o.Slug, &o.Status, &o.PlanCode, &o.PlanName, &o.SubscriptionStatus,
		&o.CurrentPeriodEnd, &o.GracePeriodEndsAt, &o.CancelAtPeriodEnd, &o.ActiveMembers, &o.MaxActiveMembers, &o.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &o, err
}

// ---------- Cross-Tenant Invoices, Webhooks, & Admin Audit Logs ----------

type AdminInvoice struct {
	ID               string     `json:"id"`
	OrganizationID   string     `json:"organization_id"`
	OrganizationName string     `json:"organization_name"`
	PlanCode         string     `json:"plan_code"`
	InvoiceNumber    string     `json:"invoice_number"`
	AmountIDR        int64      `json:"amount_idr"`
	Currency         string     `json:"currency"`
	Status           string     `json:"status"`
	Provider         *string    `json:"provider"`
	PaidAt           *time.Time `json:"paid_at"`
	CreatedAt        time.Time  `json:"created_at"`
}

type AdminInvoicePage struct {
	Items      []AdminInvoice `json:"items"`
	NextCursor string         `json:"next_cursor,omitempty"`
}

func (s *Service) ListInvoices(ctx context.Context, status string, limit int, cursor string) (*AdminInvoicePage, error) {
	limit = dbx.ClampLimit(limit)
	q := `SELECT si.id, si.organization_id, o.name, si.plan_code, si.invoice_number, si.amount_idr, si.currency,
		si.status, si.provider, si.paid_at, si.created_at
		FROM subscription_invoices si
		JOIN organizations o ON o.id = si.organization_id
		WHERE 1=1`
	args := []any{}
	idx := 1
	if st := strings.TrimSpace(strings.ToLower(status)); st != "" {
		q += ` AND si.status = $` + strconv.Itoa(idx)
		args = append(args, st)
		idx++
	}
	if cursor != "" {
		parts, ok := dbx.DecodeCursor(cursor, 2)
		if !ok || !dbx.IsUUID(parts[1]) {
			return nil, ErrInvalidInput
		}
		ts, err := time.Parse(time.RFC3339Nano, parts[0])
		if err != nil {
			return nil, ErrInvalidInput
		}
		q += ` AND (si.created_at, si.id) < ($` + strconv.Itoa(idx) + `, $` + strconv.Itoa(idx+1) + `::uuid)`
		args = append(args, ts, parts[1])
		idx += 2
	}
	q += ` ORDER BY si.created_at DESC, si.id DESC LIMIT ` + strconv.Itoa(limit+1)

	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := &AdminInvoicePage{Items: []AdminInvoice{}}
	for rows.Next() {
		var inv AdminInvoice
		if err := rows.Scan(&inv.ID, &inv.OrganizationID, &inv.OrganizationName, &inv.PlanCode, &inv.InvoiceNumber,
			&inv.AmountIDR, &inv.Currency, &inv.Status, &inv.Provider, &inv.PaidAt, &inv.CreatedAt); err != nil {
			return nil, err
		}
		page.Items = append(page.Items, inv)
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

// ReconcileInvoice menyinkronkan status satu invoice langsung ke Midtrans Status API dan mencatat audit log operator.
func (s *Service) ReconcileInvoice(ctx context.Context, admin auth.PlatformPrincipal, invoiceID string, meta Meta) (*subscription.ReconcileResult, error) {
	if s.sub == nil {
		return nil, ErrInvalidInput
	}
	res, err := s.sub.ReconcileInvoice(ctx, invoiceID)
	if err != nil {
		return nil, err
	}
	md := map[string]any{
		"invoice_number":    res.InvoiceNumber,
		"previous_status":   res.PreviousStatus,
		"current_status":    res.CurrentStatus,
		"gateway_status":    res.GatewayStatus,
		"already_processed": res.AlreadyProcessed,
		"admin_email":       admin.Email,
	}
	_ = s.recordAudit(ctx, s.db, admin.AdminID, "subscription.admin_reconcile", &res.OrganizationID, "subscription_invoice", res.InvoiceID, md, meta)
	return res, nil
}

type WebhookEventItem struct {
	Provider    string    `json:"provider"`
	EventID     string    `json:"event_id"`
	EventType   string    `json:"event_type"`
	ProcessedAt time.Time `json:"processed_at"`
}

func (s *Service) ListWebhookEvents(ctx context.Context, limit int) ([]WebhookEventItem, error) {
	limit = dbx.ClampLimit(limit)
	rows, err := s.db.Query(ctx, `SELECT provider, event_id, event_type, processed_at
		FROM billing_webhook_events
		ORDER BY processed_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WebhookEventItem{}
	for rows.Next() {
		var w WebhookEventItem
		if err := rows.Scan(&w.Provider, &w.EventID, &w.EventType, &w.ProcessedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

type AdminAuditLog struct {
	ID                     string         `json:"id"`
	AdminEmail             *string        `json:"admin_email"`
	AdminName              *string        `json:"admin_name"`
	Action                 string         `json:"action"`
	TargetOrganizationID   *string        `json:"target_organization_id"`
	TargetOrganizationName *string        `json:"target_organization_name"`
	EntityType             string         `json:"entity_type"`
	EntityID               string         `json:"entity_id"`
	Metadata               map[string]any `json:"metadata"`
	IPAddress              *string        `json:"ip_address"`
	CreatedAt              time.Time      `json:"created_at"`
}

func (s *Service) ListAuditLogs(ctx context.Context, limit int) ([]AdminAuditLog, error) {
	limit = dbx.ClampLimit(limit)
	rows, err := s.db.Query(ctx, `SELECT l.id, pa.email, pa.full_name, l.action, l.target_organization_id, o.name,
			l.entity_type, l.entity_id, l.metadata, l.ip_address, l.created_at
		FROM platform_admin_audit_logs l
		LEFT JOIN platform_admins pa ON pa.id = l.admin_id
		LEFT JOIN organizations o ON o.id = l.target_organization_id
		ORDER BY l.created_at DESC, l.id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminAuditLog{}
	for rows.Next() {
		var item AdminAuditLog
		var mdRaw []byte
		if err := rows.Scan(&item.ID, &item.AdminEmail, &item.AdminName, &item.Action, &item.TargetOrganizationID,
			&item.TargetOrganizationName, &item.EntityType, &item.EntityID, &mdRaw, &item.IPAddress, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.Metadata = map[string]any{}
		if len(mdRaw) > 0 {
			_ = json.Unmarshal(mdRaw, &item.Metadata)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Service) recordAudit(ctx context.Context, ex interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}, adminID, action string, targetOrgID *string, entityType, entityID string, md map[string]any, meta Meta) error {
	rawMD, _ := json.Marshal(md)
	var ip, ua any
	if meta.IP != "" {
		ip = meta.IP
	}
	if meta.UserAgent != "" {
		ua = meta.UserAgent
	}
	_, err := ex.Exec(ctx, `INSERT INTO platform_admin_audit_logs
		(admin_id, action, target_organization_id, entity_type, entity_id, metadata, ip_address, user_agent)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7, $8)`,
		adminID, action, targetOrgID, entityType, entityID, string(rawMD), ip, ua)
	return err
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
