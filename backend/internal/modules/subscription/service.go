// Package subscription mengelola paket berlangganan, penegakan kuota anggota,
// feature gating per paket, dan riwayat invoice organisasi.
package subscription

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
)

const (
	PlanStarter    = "starter"
	PlanGrowth     = "growth"
	PlanEnterprise = "enterprise"

	FeatureWorkflowOverride   = "workflow_override"
	FeatureCustomRBAC         = "custom_rbac"
	FeatureEmailNotifications = "email_notifications"
	FeatureBudgetControl      = "budget_control"
	FeatureQuotationMultiPO   = "quotation_multi_po"
)

var (
	ErrNotFound            = errors.New("data langganan tidak ditemukan")
	ErrInvalidInput        = errors.New("input tidak valid")
	ErrInvalidState        = errors.New("status langganan tidak mengizinkan aksi ini")
	ErrFeatureUnavailable  = errors.New("fitur ini tidak tersedia pada paket langganan Anda; silakan upgrade ke paket Growth atau Enterprise")
	ErrMemberQuotaExceeded = errors.New("batas kuota anggota aktif pada paket langganan Anda telah tercapai; silakan upgrade paket untuk menambah anggota")
)

// Querier dipenuhi oleh *pgxpool.Pool maupun pgx.Tx.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type Service struct {
	db  *pgxpool.Pool
	now func() time.Time
}

func NewService(db *pgxpool.Pool) *Service {
	return &Service{db: db, now: time.Now}
}

type Plan struct {
	Code             string          `json:"code"`
	Name             string          `json:"name"`
	PriceIDR         int64           `json:"price_idr"`
	BillingInterval  string          `json:"billing_interval"`
	MaxActiveMembers *int            `json:"max_active_members"`
	Features         map[string]bool `json:"features"`
	SortOrder        int             `json:"sort_order"`
}

type Usage struct {
	ActiveMembers      int  `json:"active_members"`
	PendingInvitations int  `json:"pending_invitations"`
	MaxActiveMembers   *int `json:"max_active_members"`
}

type Subscription struct {
	OrganizationID     string          `json:"organization_id"`
	PlanCode           string          `json:"plan_code"`
	PlanName           string          `json:"plan_name"`
	PriceIDR           int64           `json:"price_idr"`
	BillingInterval    string          `json:"billing_interval"`
	Status             string          `json:"status"`
	CurrentPeriodStart time.Time       `json:"current_period_start"`
	CurrentPeriodEnd   *time.Time      `json:"current_period_end"`
	TrialEndsAt        *time.Time      `json:"trial_ends_at"`
	GracePeriodEndsAt  *time.Time      `json:"grace_period_ends_at"`
	CancelAtPeriodEnd  bool            `json:"cancel_at_period_end"`
	Features           map[string]bool `json:"features"`
	Usage              Usage           `json:"usage"`
}

type Invoice struct {
	ID            string     `json:"id"`
	PlanCode      string     `json:"plan_code"`
	InvoiceNumber string     `json:"invoice_number"`
	AmountIDR     int64      `json:"amount_idr"`
	Currency      string     `json:"currency"`
	Status        string     `json:"status"`
	PeriodStart   time.Time  `json:"period_start"`
	PeriodEnd     time.Time  `json:"period_end"`
	PaymentURL    *string    `json:"payment_url"`
	PaidAt        *time.Time `json:"paid_at"`
	Provider      *string    `json:"provider"`
	CreatedAt     time.Time  `json:"created_at"`
}

type InvoicePage struct {
	Items      []Invoice `json:"items"`
	NextCursor string    `json:"next_cursor,omitempty"`
}

func parseFeatures(raw []byte) map[string]bool {
	out := map[string]bool{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

// ListPlans mengembalikan daftar paket publik berurutan sesuai sort_order.
func (s *Service) ListPlans(ctx context.Context) ([]Plan, error) {
	rows, err := s.db.Query(ctx, `SELECT code, name, price_idr, billing_interval, max_active_members, features, sort_order
		FROM plans WHERE is_public = true ORDER BY sort_order ASC, code ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Plan{}
	for rows.Next() {
		var p Plan
		var featRaw []byte
		if err := rows.Scan(&p.Code, &p.Name, &p.PriceIDR, &p.BillingInterval, &p.MaxActiveMembers, &featRaw, &p.SortOrder); err != nil {
			return nil, err
		}
		p.Features = parseFeatures(featRaw)
		out = append(out, p)
	}
	return out, rows.Err()
}

// Get mengembalikan status langganan aktif beserta pemakaian kuota anggota saat ini.
func (s *Service) Get(ctx context.Context, orgID string) (*Subscription, error) {
	return s.getWith(ctx, s.db, orgID)
}

func (s *Service) getWith(ctx context.Context, q Querier, orgID string) (*Subscription, error) {
	var sub Subscription
	var featRaw []byte
	err := q.QueryRow(ctx, `SELECT os.organization_id, os.plan_code, p.name, p.price_idr, p.billing_interval,
			os.status, os.current_period_start, os.current_period_end, os.trial_ends_at, os.grace_period_ends_at,
			os.cancel_at_period_end, p.features, p.max_active_members,
			(SELECT count(*) FROM memberships m WHERE m.organization_id = os.organization_id AND m.status = 'active'),
			(SELECT count(*) FROM invitations i WHERE i.organization_id = os.organization_id AND i.status = 'pending' AND i.expires_at > now())
		FROM organization_subscriptions os
		JOIN plans p ON p.code = os.plan_code
		WHERE os.organization_id = $1`, orgID).Scan(
		&sub.OrganizationID, &sub.PlanCode, &sub.PlanName, &sub.PriceIDR, &sub.BillingInterval,
		&sub.Status, &sub.CurrentPeriodStart, &sub.CurrentPeriodEnd, &sub.TrialEndsAt, &sub.GracePeriodEndsAt,
		&sub.CancelAtPeriodEnd, &featRaw, &sub.Usage.MaxActiveMembers,
		&sub.Usage.ActiveMembers, &sub.Usage.PendingInvitations,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	sub.Features = parseFeatures(featRaw)
	return &sub, nil
}

// HasFeature memeriksa apakah paket aktif organisasi mengizinkan fitur tertentu.
// Jika status cancelled atau past_due melewati grace period, otomatis menggunakan hak paket starter (OQ-02).
func (s *Service) HasFeature(ctx context.Context, orgID, featureKey string) (bool, error) {
	return s.HasFeatureTx(ctx, s.db, orgID, featureKey)
}

// HasFeatureTx sama seperti HasFeature namun menggunakan Querier/transaksi pemanggil.
func (s *Service) HasFeatureTx(ctx context.Context, q Querier, orgID, featureKey string) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT COALESCE((eff.features ->> $2)::boolean, false)
		FROM organization_subscriptions os
		JOIN plans eff ON eff.code = CASE
			WHEN os.status = 'cancelled' THEN 'starter'
			WHEN os.status = 'past_due' AND os.grace_period_ends_at IS NOT NULL AND os.grace_period_ends_at <= now() THEN 'starter'
			ELSE os.plan_code
		END
		WHERE os.organization_id = $1`, orgID, featureKey).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		// Fallback aman bila organisasi tidak memiliki baris langganan (tidak seharusnya terjadi).
		err = q.QueryRow(ctx, `SELECT COALESCE((features ->> $1)::boolean, false) FROM plans WHERE code = 'starter'`, featureKey).Scan(&ok)
		if err != nil {
			return false, err
		}
		return ok, nil
	}
	return ok, err
}

// RequireFeature mengembalikan ErrFeatureUnavailable (403 plan_feature_unavailable) bila fitur tidak tersedia di paket aktif.
func (s *Service) RequireFeature(ctx context.Context, orgID, featureKey string) error {
	ok, err := s.HasFeature(ctx, orgID, featureKey)
	if err != nil {
		return err
	}
	if !ok {
		return ErrFeatureUnavailable
	}
	return nil
}

// CheckMemberQuota mengunci baris organization_subscriptions dengan FOR UPDATE lalu memastikan penambahan 1 anggota
// (atau undangan baru) tidak melewati batas max_active_members paket aktif.
// excludeInvitationID diisi saat menerima undangan yang sudah tercatat sebagai pending agar tidak dihitung ganda.
func (s *Service) CheckMemberQuota(ctx context.Context, tx pgx.Tx, orgID, excludeInvitationID string) error {
	var maxMembers *int
	err := tx.QueryRow(ctx, `SELECT eff.max_active_members
		FROM organization_subscriptions os
		JOIN plans eff ON eff.code = CASE
			WHEN os.status = 'cancelled' THEN 'starter'
			WHEN os.status = 'past_due' AND os.grace_period_ends_at IS NOT NULL AND os.grace_period_ends_at <= now() THEN 'starter'
			ELSE os.plan_code
		END
		WHERE os.organization_id = $1
		FOR UPDATE OF os`, orgID).Scan(&maxMembers)
	if errors.Is(err, pgx.ErrNoRows) {
		if err2 := tx.QueryRow(ctx, `SELECT max_active_members FROM plans WHERE code = 'starter'`).Scan(&maxMembers); err2 != nil {
			return err2
		}
	} else if err != nil {
		return err
	}
	if maxMembers == nil {
		return nil // tidak terbatas (enterprise)
	}

	var activeCount, pendingCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM memberships WHERE organization_id = $1 AND status = 'active'`, orgID).Scan(&activeCount); err != nil {
		return err
	}
	if excludeInvitationID != "" && dbx.IsUUID(excludeInvitationID) {
		err = tx.QueryRow(ctx, `SELECT count(*) FROM invitations
			WHERE organization_id = $1 AND status = 'pending' AND expires_at > now() AND id <> $2`,
			orgID, excludeInvitationID).Scan(&pendingCount)
	} else {
		err = tx.QueryRow(ctx, `SELECT count(*) FROM invitations
			WHERE organization_id = $1 AND status = 'pending' AND expires_at > now()`, orgID).Scan(&pendingCount)
	}
	if err != nil {
		return err
	}
	if activeCount+pendingCount >= *maxMembers {
		return ErrMemberQuotaExceeded
	}
	return nil
}

// ChangePlan mengganti paket organisasi secara internal (Tahap 1 sebelum integrasi Midtrans di Tahap 2).
// Paket enterprise dikelola melalui sales dan tidak dapat dipilih lewat endpoint self-service.
func (s *Service) ChangePlan(ctx context.Context, p auth.Principal, planCode string) (*Subscription, error) {
	planCode = strings.TrimSpace(strings.ToLower(planCode))
	if planCode != PlanStarter && planCode != PlanGrowth {
		return nil, ErrInvalidInput
	}

	var result *Subscription
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var oldPlan, oldStatus string
		var oldCancelAtEnd bool
		err := tx.QueryRow(ctx, `SELECT plan_code, status, cancel_at_period_end
			FROM organization_subscriptions WHERE organization_id = $1 FOR UPDATE`, p.OrgID).Scan(&oldPlan, &oldStatus, &oldCancelAtEnd)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}

		var priceIDR int64
		if err := tx.QueryRow(ctx, `SELECT price_idr FROM plans WHERE code = $1`, planCode).Scan(&priceIDR); err != nil {
			return err
		}

		now := s.now().UTC()
		var periodEnd *time.Time
		if planCode == PlanGrowth {
			end := now.AddDate(0, 1, 0)
			periodEnd = &end
		}

		if oldPlan == planCode && oldStatus == "active" && !oldCancelAtEnd {
			result, err = s.getWith(ctx, tx, p.OrgID)
			return err
		}

		if _, err := tx.Exec(ctx, `UPDATE organization_subscriptions
			SET plan_code = $2,
			    status = 'active',
			    current_period_start = $3,
			    current_period_end = $4,
			    grace_period_ends_at = NULL,
			    cancel_at_period_end = false,
			    provider = CASE WHEN $2 = 'starter' THEN NULL ELSE COALESCE(provider, 'manual') END,
			    updated_at = now()
			WHERE organization_id = $1`, p.OrgID, planCode, now, periodEnd); err != nil {
			return err
		}

		var invoiceID string
		if priceIDR > 0 && periodEnd != nil && oldPlan != planCode {
			invNo := generateInvoiceNumber(now)
			if err := tx.QueryRow(ctx, `INSERT INTO subscription_invoices
				(organization_id, plan_code, invoice_number, amount_idr, currency, status, period_start, period_end, paid_at, provider)
				VALUES ($1, $2, $3, $4, 'IDR', 'paid', $5, $6, $5, 'manual')
				RETURNING id`, p.OrgID, planCode, invNo, priceIDR, now, *periodEnd).Scan(&invoiceID); err != nil {
				return err
			}
		}

		md := map[string]any{
			"from_plan": oldPlan,
			"to_plan":   planCode,
			"mode":      "internal",
		}
		if invoiceID != "" {
			md["invoice_id"] = invoiceID
		}
		if err := audit.Record(ctx, tx, audit.Entry{
			OrgID:             p.OrgID,
			ActorUserID:       p.UserID,
			ActorMembershipID: p.MembershipID,
			Action:            "subscription.plan_change",
			EntityType:        "subscription",
			EntityID:          p.OrgID,
			Metadata:          md,
		}); err != nil {
			return err
		}

		result, err = s.getWith(ctx, tx, p.OrgID)
		return err
	})
	return result, err
}

// Cancel menjadwalkan pembatalan langganan berbayar di akhir periode (cancel_at_period_end = true).
func (s *Service) Cancel(ctx context.Context, p auth.Principal) (*Subscription, error) {
	var result *Subscription
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var planCode, status string
		var cancelAtEnd bool
		err := tx.QueryRow(ctx, `SELECT plan_code, status, cancel_at_period_end
			FROM organization_subscriptions WHERE organization_id = $1 FOR UPDATE`, p.OrgID).Scan(&planCode, &status, &cancelAtEnd)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if planCode == PlanStarter || status == "cancelled" {
			return ErrInvalidState
		}
		if !cancelAtEnd {
			if _, err := tx.Exec(ctx, `UPDATE organization_subscriptions
				SET cancel_at_period_end = true, updated_at = now()
				WHERE organization_id = $1`, p.OrgID); err != nil {
				return err
			}
			if err := audit.Record(ctx, tx, audit.Entry{
				OrgID:             p.OrgID,
				ActorUserID:       p.UserID,
				ActorMembershipID: p.MembershipID,
				Action:            "subscription.cancel_scheduled",
				EntityType:        "subscription",
				EntityID:          p.OrgID,
				Metadata:          map[string]any{"plan_code": planCode},
			}); err != nil {
				return err
			}
		}
		result, err = s.getWith(ctx, tx, p.OrgID)
		return err
	})
	return result, err
}

// ListInvoices mengembalikan riwayat invoice organisasi dengan keyset pagination (created_at DESC, id DESC).
func (s *Service) ListInvoices(ctx context.Context, orgID string, limit int, cursor string) (*InvoicePage, error) {
	limit = dbx.ClampLimit(limit)
	q := `SELECT id, plan_code, invoice_number, amount_idr, currency, status, period_start, period_end,
		payment_url, paid_at, provider, created_at
		FROM subscription_invoices WHERE organization_id = $1`
	args := []any{orgID}
	if cursor != "" {
		parts, ok := dbx.DecodeCursor(cursor, 2)
		if !ok || !dbx.IsUUID(parts[1]) {
			return nil, ErrInvalidInput
		}
		ts, err := time.Parse(time.RFC3339Nano, parts[0])
		if err != nil {
			return nil, ErrInvalidInput
		}
		q += ` AND (created_at, id) < ($2, $3::uuid)`
		args = append(args, ts, parts[1])
	}
	q += ` ORDER BY created_at DESC, id DESC LIMIT ` + strconv.Itoa(limit+1)

	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	page := &InvoicePage{Items: []Invoice{}}
	for rows.Next() {
		var inv Invoice
		if err := rows.Scan(&inv.ID, &inv.PlanCode, &inv.InvoiceNumber, &inv.AmountIDR, &inv.Currency,
			&inv.Status, &inv.PeriodStart, &inv.PeriodEnd, &inv.PaymentURL, &inv.PaidAt, &inv.Provider, &inv.CreatedAt); err != nil {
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

func generateInvoiceNumber(now time.Time) string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return fmt.Sprintf("INV-%s-%s", now.Format("200601"), strings.ToUpper(hex.EncodeToString(b)))
}
