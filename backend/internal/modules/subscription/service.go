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
	ErrBillingUnavailable  = errors.New("pembayaran langganan belum dikonfigurasi; upgrade paket berbayar tidak tersedia saat ini")
)

// Querier dipenuhi oleh *pgxpool.Pool maupun pgx.Tx.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// RowsQuerier dipenuhi oleh *pgxpool.Pool maupun pgx.Tx (cocok dengan access.Querier).
type RowsQuerier = interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// OrgManagers mencari daftar membership aktif yang memegang permission tertentu (dipenuhi *access.Service).
type OrgManagers interface {
	MembersWith(ctx context.Context, q RowsQuerier, orgID, perm string) ([]string, error)
}

// NotifyFunc mengirim notifikasi in-app (dan email bila paket mendukung) dalam transaksi pemanggil.
type NotifyFunc func(ctx context.Context, tx pgx.Tx, orgID string, recipients []string, typ, title, body, entityType, entityID string) error

type Service struct {
	db                       *pgxpool.Pool
	now                      func() time.Time
	gateways                 map[string]PaymentGateway
	defaultGateway           PaymentGateway
	publicURL                string
	allowInternalPaidUpgrade bool // secure-by-default false; hanya diaktifkan pada development/test tanpa payment gateway
	orgManagers              OrgManagers
	notify                   NotifyFunc
}

func NewService(db *pgxpool.Pool) *Service {
	return &Service{db: db, now: time.Now, gateways: map[string]PaymentGateway{}}
}

// WithAllowInternalPaidUpgrade mengizinkan upgrade paket berbayar tanpa payment gateway (hanya untuk development/test).
// Pada staging/production harus tetap false (fail-closed) agar tidak ada bypass pembayaran.
func (s *Service) WithAllowInternalPaidUpgrade(allow bool) *Service {
	s.allowInternalPaidUpgrade = allow
	return s
}

// WithNotifications memasang pengirim notifikasi (in-app & email outbox) untuk event siklus tagihan.
func (s *Service) WithNotifications(managers OrgManagers, notify NotifyFunc) *Service {
	s.orgManagers = managers
	s.notify = notify
	return s
}

func (s *Service) notifyOrgManagers(ctx context.Context, tx pgx.Tx, orgID, typ, title, body, entityType, entityID string) error {
	if s.orgManagers == nil || s.notify == nil {
		return nil
	}
	recipients, err := s.orgManagers.MembersWith(ctx, tx, orgID, "org.manage")
	if err != nil || len(recipients) == 0 {
		return err
	}
	return s.notify(ctx, tx, orgID, recipients, typ, title, body, entityType, entityID)
}

// WithGateway mendaftarkan adaptor payment gateway (mis. Midtrans) untuk checkout berbayar dan webhook.
func (s *Service) WithGateway(gw PaymentGateway, publicURL string) *Service {
	if gw == nil {
		return s
	}
	if s.gateways == nil {
		s.gateways = map[string]PaymentGateway{}
	}
	s.gateways[strings.ToLower(gw.Name())] = gw
	if s.defaultGateway == nil {
		s.defaultGateway = gw
	}
	s.publicURL = strings.TrimRight(publicURL, "/")
	return s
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

// Entitlements adalah ringkasan hak fitur efektif & kuota anggota untuk UI (tanpa data harga/tagihan sensitif).
type Entitlements struct {
	PlanCode string          `json:"plan_code"`
	PlanName string          `json:"plan_name"`
	Status   string          `json:"status"`
	Features map[string]bool `json:"features"`
	Usage    Usage           `json:"usage"`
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

type CheckoutResult struct {
	Subscription *Subscription `json:"subscription"`
	Invoice      *Invoice      `json:"invoice,omitempty"`
	PaymentURL   string        `json:"payment_url,omitempty"`
	Mode         string        `json:"mode"` // "midtrans" | "internal"
}

type WebhookResult struct {
	Provider         string `json:"provider"`
	EventID          string `json:"event_id"`
	EventType        string `json:"event_type"`
	Processed        bool   `json:"processed"`
	AlreadyProcessed bool   `json:"already_processed"`
}

const gracePeriodDuration = 7 * 24 * time.Hour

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

// GetEntitlements mengembalikan fitur efektif dan kuota anggota organisasi (menghormati fallback real-time saat expired/past_due).
func (s *Service) GetEntitlements(ctx context.Context, orgID string) (*Entitlements, error) {
	var ent Entitlements
	var featRaw []byte
	err := s.db.QueryRow(ctx, `SELECT eff.code, eff.name, os.status, eff.features, eff.max_active_members,
			(SELECT count(*) FROM memberships m WHERE m.organization_id = os.organization_id AND m.status = 'active'),
			(SELECT count(*) FROM invitations i WHERE i.organization_id = os.organization_id AND i.status = 'pending' AND i.expires_at > now())
		FROM organization_subscriptions os
		JOIN plans eff ON eff.code = CASE
			WHEN os.status = 'cancelled' THEN 'starter'
			WHEN os.status = 'trialing' AND os.trial_ends_at IS NOT NULL AND os.trial_ends_at <= now() THEN 'starter'
			WHEN os.status = 'past_due' AND os.grace_period_ends_at IS NOT NULL AND os.grace_period_ends_at <= now() THEN 'starter'
			WHEN os.plan_code <> 'starter' AND os.cancel_at_period_end = true AND os.current_period_end IS NOT NULL AND os.current_period_end <= now() THEN 'starter'
			WHEN os.plan_code <> 'starter' AND os.current_period_end IS NOT NULL AND os.current_period_end + interval '7 days' <= now() THEN 'starter'
			ELSE os.plan_code
		END
		WHERE os.organization_id = $1`, orgID).Scan(
		&ent.PlanCode, &ent.PlanName, &ent.Status, &featRaw, &ent.Usage.MaxActiveMembers,
		&ent.Usage.ActiveMembers, &ent.Usage.PendingInvitations,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	ent.Features = parseFeatures(featRaw)
	return &ent, nil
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
// Penegakan dilakukan langsung di database tanpa bergantung pada background worker (VULN-03).
func (s *Service) HasFeatureTx(ctx context.Context, q Querier, orgID, featureKey string) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT COALESCE((eff.features ->> $2)::boolean, false)
		FROM organization_subscriptions os
		JOIN plans eff ON eff.code = CASE
			WHEN os.status = 'cancelled' THEN 'starter'
			WHEN os.status = 'trialing' AND os.trial_ends_at IS NOT NULL AND os.trial_ends_at <= now() THEN 'starter'
			WHEN os.status = 'past_due' AND os.grace_period_ends_at IS NOT NULL AND os.grace_period_ends_at <= now() THEN 'starter'
			WHEN os.plan_code <> 'starter' AND os.cancel_at_period_end = true AND os.current_period_end IS NOT NULL AND os.current_period_end <= now() THEN 'starter'
			WHEN os.plan_code <> 'starter' AND os.current_period_end IS NOT NULL AND os.current_period_end + interval '7 days' <= now() THEN 'starter'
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
			WHEN os.status = 'trialing' AND os.trial_ends_at IS NOT NULL AND os.trial_ends_at <= now() THEN 'starter'
			WHEN os.status = 'past_due' AND os.grace_period_ends_at IS NOT NULL AND os.grace_period_ends_at <= now() THEN 'starter'
			WHEN os.plan_code <> 'starter' AND os.cancel_at_period_end = true AND os.current_period_end IS NOT NULL AND os.current_period_end <= now() THEN 'starter'
			WHEN os.plan_code <> 'starter' AND os.current_period_end IS NOT NULL AND os.current_period_end + interval '7 days' <= now() THEN 'starter'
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

// Checkout membuat sesi pembayaran via payment gateway (bila dikonfigurasi untuk paket berbayar),
// atau mengganti paket secara internal untuk downgrade ke Starter / mode development yang diizinkan.
// Pada staging/production tanpa payment gateway, upgrade berbayar ditolak (fail-closed: VULN-01).
func (s *Service) Checkout(ctx context.Context, p auth.Principal, planCode string) (*CheckoutResult, error) {
	planCode = strings.TrimSpace(strings.ToLower(planCode))
	if planCode != PlanStarter && planCode != PlanGrowth {
		return nil, ErrInvalidInput
	}
	if planCode == PlanStarter {
		sub, err := s.ChangePlan(ctx, p, planCode)
		if err != nil {
			return nil, err
		}
		return &CheckoutResult{Subscription: sub, Mode: "internal"}, nil
	}
	if s.defaultGateway == nil {
		if !s.allowInternalPaidUpgrade {
			return nil, ErrBillingUnavailable
		}
		sub, err := s.ChangePlan(ctx, p, planCode)
		if err != nil {
			return nil, err
		}
		return &CheckoutResult{Subscription: sub, Mode: "internal"}, nil
	}

	var planName string
	var priceIDR int64
	if err := s.db.QueryRow(ctx, `SELECT name, price_idr FROM plans WHERE code = $1`, planCode).Scan(&planName, &priceIDR); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvalidInput
		}
		return nil, err
	}

	var curPlan, curStatus string
	var curCancelAtEnd bool
	if err := s.db.QueryRow(ctx, `SELECT plan_code, status, cancel_at_period_end
		FROM organization_subscriptions WHERE organization_id = $1`, p.OrgID).Scan(&curPlan, &curStatus, &curCancelAtEnd); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	// Jika sudah aktif pada paket tujuan dan tidak dijadwalkan batal, tidak perlu membuat tagihan baru.
	if curPlan == planCode && curStatus == "active" && !curCancelAtEnd {
		sub, err := s.Get(ctx, p.OrgID)
		if err != nil {
			return nil, err
		}
		return &CheckoutResult{Subscription: sub, Mode: s.defaultGateway.Name()}, nil
	}

	// Reuse invoice 'open' terbaru (< 23 jam) agar double-click tidak membuat transaksi ganda di gateway (VULN-02).
	if existing, err := s.findRecentOpenInvoice(ctx, s.db, p.OrgID, planCode, s.defaultGateway.Name()); err != nil {
		return nil, err
	} else if existing != nil && existing.PaymentURL != nil && *existing.PaymentURL != "" {
		sub, err := s.Get(ctx, p.OrgID)
		if err != nil {
			return nil, err
		}
		return &CheckoutResult{
			Subscription: sub,
			Invoice:      existing,
			PaymentURL:   *existing.PaymentURL,
			Mode:         s.defaultGateway.Name(),
		}, nil
	}

	var customerEmail, customerName string
	if err := s.db.QueryRow(ctx, `SELECT email, full_name FROM users WHERE id = $1`, p.UserID).Scan(&customerEmail, &customerName); err != nil {
		return nil, err
	}

	now := s.now().UTC()
	periodEnd := now.AddDate(0, 1, 0)
	invNo := generateInvoiceNumber(now)
	finishURL := ""
	if s.publicURL != "" {
		finishURL = s.publicURL + "/billing"
	}

	// Panggil payment gateway di luar transaksi database agar tidak menahan lock/koneksi selama HTTP call.
	sess, err := s.defaultGateway.CreateCheckout(ctx, CheckoutRequest{
		InvoiceNumber: invNo,
		AmountIDR:     priceIDR,
		PlanCode:      planCode,
		PlanName:      planName,
		OrgID:         p.OrgID,
		CustomerEmail: customerEmail,
		CustomerName:  customerName,
		FinishURL:     finishURL,
	})
	if err != nil {
		return nil, err
	}

	var res *CheckoutResult
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		// Kunci baris langganan dan cek ulang invoice 'open' untuk mencegah race condition concurrent checkout (VULN-02).
		var lockOrg string
		if err := tx.QueryRow(ctx, `SELECT organization_id FROM organization_subscriptions WHERE organization_id = $1 FOR UPDATE`, p.OrgID).Scan(&lockOrg); err != nil {
			return err
		}
		if existing, err := s.findRecentOpenInvoice(ctx, tx, p.OrgID, planCode, sess.Provider); err != nil {
			return err
		} else if existing != nil && existing.PaymentURL != nil && *existing.PaymentURL != "" {
			sub, err := s.getWith(ctx, tx, p.OrgID)
			if err != nil {
				return err
			}
			res = &CheckoutResult{
				Subscription: sub,
				Invoice:      existing,
				PaymentURL:   *existing.PaymentURL,
				Mode:         sess.Provider,
			}
			return nil
		}

		var inv Invoice
		if err := tx.QueryRow(ctx, `INSERT INTO subscription_invoices
			(organization_id, plan_code, invoice_number, amount_idr, currency, status, period_start, period_end, payment_url, provider, provider_invoice_id)
			VALUES ($1, $2, $3, $4, 'IDR', 'open', $5, $6, $7, $8, $9)
			RETURNING id, plan_code, invoice_number, amount_idr, currency, status, period_start, period_end, payment_url, paid_at, provider, created_at`,
			p.OrgID, planCode, invNo, priceIDR, now, periodEnd, sess.PaymentURL, sess.Provider, sess.ProviderInvoiceID,
		).Scan(&inv.ID, &inv.PlanCode, &inv.InvoiceNumber, &inv.AmountIDR, &inv.Currency,
			&inv.Status, &inv.PeriodStart, &inv.PeriodEnd, &inv.PaymentURL, &inv.PaidAt, &inv.Provider, &inv.CreatedAt); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{
			OrgID:             p.OrgID,
			ActorUserID:       p.UserID,
			ActorMembershipID: p.MembershipID,
			Action:            "subscription.checkout_created",
			EntityType:        "subscription_invoice",
			EntityID:          inv.ID,
			Metadata: map[string]any{
				"plan_code":      planCode,
				"invoice_number": invNo,
				"amount_idr":     priceIDR,
				"provider":       sess.Provider,
			},
		}); err != nil {
			return err
		}
		sub, err := s.getWith(ctx, tx, p.OrgID)
		if err != nil {
			return err
		}
		res = &CheckoutResult{
			Subscription: sub,
			Invoice:      &inv,
			PaymentURL:   sess.PaymentURL,
			Mode:         sess.Provider,
		}
		return nil
	})
	return res, err
}

func (s *Service) findRecentOpenInvoice(ctx context.Context, q Querier, orgID, planCode, provider string) (*Invoice, error) {
	var inv Invoice
	err := q.QueryRow(ctx, `SELECT id, plan_code, invoice_number, amount_idr, currency, status, period_start, period_end,
			payment_url, paid_at, provider, created_at
		FROM subscription_invoices
		WHERE organization_id = $1 AND plan_code = $2 AND provider = $3
		  AND status = 'open' AND payment_url IS NOT NULL
		  AND created_at > now() - interval '23 hours'
		ORDER BY created_at DESC LIMIT 1`, orgID, planCode, provider).Scan(
		&inv.ID, &inv.PlanCode, &inv.InvoiceNumber, &inv.AmountIDR, &inv.Currency,
		&inv.Status, &inv.PeriodStart, &inv.PeriodEnd, &inv.PaymentURL, &inv.PaidAt, &inv.Provider, &inv.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &inv, nil
}

// HandleWebhook memverifikasi signature webhook payment gateway lalu memprosesnya secara idempoten.
func (s *Service) HandleWebhook(ctx context.Context, provider string, rawBody []byte) (*WebhookResult, error) {
	provider = strings.TrimSpace(strings.ToLower(provider))
	gw, ok := s.gateways[provider]
	if !ok {
		return nil, ErrUnknownProvider
	}
	ev, err := gw.ParseWebhook(rawBody)
	if err != nil {
		return nil, err
	}
	return s.applyEvent(ctx, ev)
}

type ReconcileResult struct {
	InvoiceID        string `json:"invoice_id"`
	OrganizationID   string `json:"organization_id"`
	InvoiceNumber    string `json:"invoice_number"`
	PreviousStatus   string `json:"previous_status"`
	CurrentStatus    string `json:"current_status"`
	GatewayStatus    string `json:"gateway_status"`
	AlreadyProcessed bool   `json:"already_processed"`
}

// ReconcileInvoice menyinkronkan status satu invoice langsung ke payment gateway (mis. Midtrans Status API)
// untuk menangani kasus webhook yang hilang/terlambat. Dipanggil dari Platform Management (Superadmin).
func (s *Service) ReconcileInvoice(ctx context.Context, invoiceID string) (*ReconcileResult, error) {
	if !dbx.IsUUID(invoiceID) {
		return nil, ErrNotFound
	}
	var orgID, invNo, prevStatus string
	var provider, providerInvID *string
	err := s.db.QueryRow(ctx, `SELECT organization_id, invoice_number, status, provider, provider_invoice_id
		FROM subscription_invoices WHERE id = $1`, invoiceID).Scan(
		&orgID, &invNo, &prevStatus, &provider, &providerInvID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if provider == nil || providerInvID == nil || *providerInvID == "" {
		return nil, ErrInvalidState
	}
	gw, ok := s.gateways[strings.ToLower(*provider)]
	if !ok {
		return nil, ErrUnknownProvider
	}

	// Panggil API status payment gateway di luar transaksi database.
	ev, err := gw.CheckTransactionStatus(ctx, *providerInvID)
	if err != nil {
		return nil, err
	}
	whRes, err := s.applyEvent(ctx, ev)
	if err != nil {
		return nil, err
	}

	var curStatus string
	if err := s.db.QueryRow(ctx, `SELECT status FROM subscription_invoices WHERE id = $1`, invoiceID).Scan(&curStatus); err != nil {
		return nil, err
	}
	return &ReconcileResult{
		InvoiceID:        invoiceID,
		OrganizationID:   orgID,
		InvoiceNumber:    invNo,
		PreviousStatus:   prevStatus,
		CurrentStatus:    curStatus,
		GatewayStatus:    ev.EventType,
		AlreadyProcessed: whRes.AlreadyProcessed,
	}, nil
}

func (s *Service) applyEvent(ctx context.Context, ev *WebhookEvent) (*WebhookResult, error) {
	var result *WebhookResult
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		// 1. Idempotensi: abaikan jika (provider, event_id) sudah pernah diproses.
		var insertedID string
		err := tx.QueryRow(ctx, `INSERT INTO billing_webhook_events (provider, event_id, event_type, payload)
			VALUES ($1, $2, $3, $4::jsonb)
			ON CONFLICT (provider, event_id) DO NOTHING
			RETURNING event_id`, ev.Provider, ev.EventID, ev.EventType, string(ev.RawPayload)).Scan(&insertedID)
		if errors.Is(err, pgx.ErrNoRows) {
			result = &WebhookResult{
				Provider:         ev.Provider,
				EventID:          ev.EventID,
				EventType:        ev.EventType,
				Processed:        false,
				AlreadyProcessed: true,
			}
			return nil
		}
		if err != nil {
			return err
		}

		// 2. Kunci baris invoice dan pastikan nominal sesuai.
		var invID, orgID, invPlan, invStatus string
		var invAmount int64
		var periodStart, periodEnd time.Time
		err = tx.QueryRow(ctx, `SELECT id, organization_id, plan_code, amount_idr, status, period_start, period_end
			FROM subscription_invoices
			WHERE provider = $1 AND provider_invoice_id = $2
			FOR UPDATE`, ev.Provider, ev.ProviderInvoiceID).Scan(
			&invID, &orgID, &invPlan, &invAmount, &invStatus, &periodStart, &periodEnd)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if ev.GrossAmountIDR != invAmount {
			return ErrAmountMismatch
		}

		// 3. Kunci baris langganan organisasi.
		var curPlan, curStatus string
		var curPeriodEnd *time.Time
		if err := tx.QueryRow(ctx, `SELECT plan_code, status, current_period_end FROM organization_subscriptions
			WHERE organization_id = $1 FOR UPDATE`, orgID).Scan(&curPlan, &curStatus, &curPeriodEnd); err != nil {
			return err
		}

		now := s.now().UTC()
		switch ev.Outcome {
		case OutcomePaid:
			if invStatus == "open" {
				if _, err := tx.Exec(ctx, `UPDATE subscription_invoices
					SET status = 'paid', paid_at = $2, updated_at = now()
					WHERE id = $1`, invID, now); err != nil {
					return err
				}
				// Cegah webhook lama menimpa periode yang sudah lebih baru (out-of-order protection: VULN-02).
				effPeriodEnd := periodEnd
				if curPeriodEnd != nil && curPeriodEnd.After(periodEnd) {
					effPeriodEnd = *curPeriodEnd
				}
				if _, err := tx.Exec(ctx, `UPDATE organization_subscriptions
					SET plan_code = $2,
					    status = 'active',
					    current_period_start = $3,
					    current_period_end = $4,
					    grace_period_ends_at = NULL,
					    cancel_at_period_end = false,
					    provider = $5,
					    updated_at = now()
					WHERE organization_id = $1`, orgID, invPlan, periodStart, effPeriodEnd, ev.Provider); err != nil {
					return err
				}
				if err := audit.Record(ctx, tx, audit.Entry{
					OrgID:      orgID,
					Action:     "subscription.invoice_paid",
					EntityType: "subscription_invoice",
					EntityID:   invID,
					Metadata: map[string]any{
						"provider":            ev.Provider,
						"provider_invoice_id": ev.ProviderInvoiceID,
						"plan_code":           invPlan,
						"amount_idr":          invAmount,
						"event_id":            ev.EventID,
					},
				}); err != nil {
					return err
				}
				if curPlan != invPlan || curStatus != "active" {
					if err := audit.Record(ctx, tx, audit.Entry{
						OrgID:      orgID,
						Action:     "subscription.plan_change",
						EntityType: "subscription",
						EntityID:   orgID,
						Metadata: map[string]any{
							"from_plan":   curPlan,
							"to_plan":     invPlan,
							"from_status": curStatus,
							"to_status":   "active",
							"provider":    ev.Provider,
							"invoice_id":  invID,
						},
					}); err != nil {
						return err
					}
				}
				if err := s.notifyOrgManagers(ctx, tx, orgID,
					"subscription.invoice_paid",
					"Pembayaran langganan berhasil",
					fmt.Sprintf("Tagihan %s sebesar Rp %d telah lunas. Paket %s kini aktif.", ev.ProviderInvoiceID, invAmount, invPlan),
					"subscription_invoice", invID,
				); err != nil {
					return err
				}
			}
		case OutcomeFailed:
			if invStatus == "open" {
				if _, err := tx.Exec(ctx, `UPDATE subscription_invoices
					SET status = 'failed', updated_at = now()
					WHERE id = $1`, invID); err != nil {
					return err
				}
				if err := audit.Record(ctx, tx, audit.Entry{
					OrgID:      orgID,
					Action:     "subscription.invoice_failed",
					EntityType: "subscription_invoice",
					EntityID:   invID,
					Metadata: map[string]any{
						"provider":            ev.Provider,
						"provider_invoice_id": ev.ProviderInvoiceID,
						"plan_code":           invPlan,
						"event_type":          ev.EventType,
						"event_id":            ev.EventID,
					},
				}); err != nil {
					return err
				}
				// Hanya tandai past_due jika invoice gagal ini memang untuk perpanjangan periode lebih baru (VULN-02).
				isRenewalForNewerPeriod := curPeriodEnd == nil || periodEnd.After(*curPeriodEnd)
				if curPlan != PlanStarter && curStatus == "active" && isRenewalForNewerPeriod {
					graceEnd := now.Add(gracePeriodDuration)
					if _, err := tx.Exec(ctx, `UPDATE organization_subscriptions
						SET status = 'past_due', grace_period_ends_at = $2, updated_at = now()
						WHERE organization_id = $1`, orgID, graceEnd); err != nil {
						return err
					}
					if err := audit.Record(ctx, tx, audit.Entry{
						OrgID:      orgID,
						Action:     "subscription.past_due",
						EntityType: "subscription",
						EntityID:   orgID,
						Metadata: map[string]any{
							"plan_code":            curPlan,
							"grace_period_ends_at": graceEnd.Format(time.RFC3339),
							"invoice_id":           invID,
						},
					}); err != nil {
						return err
					}
					if err := s.notifyOrgManagers(ctx, tx, orgID,
						"subscription.past_due",
						"Pembayaran gagal — masa tenggang 7 hari dimulai",
						fmt.Sprintf("Pembayaran tagihan %s gagal. Selesaikan sebelum %s agar paket tidak turun ke Starter.",
							ev.ProviderInvoiceID, graceEnd.Format("02 Jan 2006")),
						"subscription_invoice", invID,
					); err != nil {
						return err
					}
				} else {
					if err := s.notifyOrgManagers(ctx, tx, orgID,
						"subscription.invoice_failed",
						"Pembayaran tagihan tidak berhasil",
						fmt.Sprintf("Pembayaran tagihan %s (%s) tidak berhasil. Anda dapat mencoba ulang dari halaman Langganan.",
							ev.ProviderInvoiceID, ev.EventType),
						"subscription_invoice", invID,
					); err != nil {
						return err
					}
				}
			}
		case OutcomeRefunded:
			if invStatus != "void" {
				if _, err := tx.Exec(ctx, `UPDATE subscription_invoices
					SET status = 'void', updated_at = now()
					WHERE id = $1`, invID); err != nil {
					return err
				}
				if err := audit.Record(ctx, tx, audit.Entry{
					OrgID:      orgID,
					Action:     "subscription.invoice_refunded",
					EntityType: "subscription_invoice",
					EntityID:   invID,
					Metadata: map[string]any{
						"provider":            ev.Provider,
						"provider_invoice_id": ev.ProviderInvoiceID,
						"plan_code":           invPlan,
						"event_type":          ev.EventType,
						"event_id":            ev.EventID,
					},
				}); err != nil {
					return err
				}
				if curPlan != PlanStarter && curPlan == invPlan {
					if _, err := tx.Exec(ctx, `UPDATE organization_subscriptions
						SET plan_code = 'starter',
						    status = 'active',
						    current_period_start = $2,
						    current_period_end = NULL,
						    grace_period_ends_at = NULL,
						    cancel_at_period_end = false,
						    provider = NULL,
						    updated_at = now()
						WHERE organization_id = $1`, orgID, now); err != nil {
						return err
					}
					if err := audit.Record(ctx, tx, audit.Entry{
						OrgID:      orgID,
						Action:     "subscription.plan_change",
						EntityType: "subscription",
						EntityID:   orgID,
						Metadata: map[string]any{
							"from_plan":  curPlan,
							"to_plan":    PlanStarter,
							"reason":     "refund_or_chargeback",
							"event_type": ev.EventType,
							"invoice_id": invID,
						},
					}); err != nil {
						return err
					}
				}
				if err := s.notifyOrgManagers(ctx, tx, orgID,
					"subscription.invoice_refunded",
					"Pembayaran dikembalikan — paket disesuaikan ke Starter",
					fmt.Sprintf("Tagihan %s berstatus %s sehingga paket dikembalikan ke Starter. Seluruh data historis tetap aman.",
						ev.ProviderInvoiceID, ev.EventType),
					"subscription_invoice", invID,
				); err != nil {
					return err
				}
			}
		case OutcomePending:
			// Status tetap 'open'; tidak ada perubahan langganan.
		}

		result = &WebhookResult{
			Provider:         ev.Provider,
			EventID:          ev.EventID,
			EventType:        ev.EventType,
			Processed:        true,
			AlreadyProcessed: false,
		}
		return nil
	})
	return result, err
}

// ChangePlan mengganti paket organisasi secara internal (downgrade ke Starter atau mode dev tanpa gateway).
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
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return fmt.Sprintf("INV-%s-%s", now.Format("200601"), strings.ToUpper(hex.EncodeToString(b)))
}
