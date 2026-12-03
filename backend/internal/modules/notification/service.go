// Package notification: notifikasi in-app per membership dan pengiriman eksternal (email) lewat outbox.
//
// Notify dipanggil modul lain di dalam transaksi event-nya, sehingga notifikasi pasti ada jika dan hanya
// jika event commit. Pengiriman email diproses worker terpisah dengan retry bertahap; kegagalan tercatat
// pada notification_deliveries (AC-14, NFR-07).
package notification

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/modules/subscription"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/dbx"
)

var (
	ErrNotFound     = errors.New("data tidak ditemukan")
	ErrInvalidInput = errors.New("input tidak valid")
	ErrInvalidState = errors.New("status pengiriman tidak mengizinkan aksi ini")
)

type Service struct {
	db           *pgxpool.Pool
	emailEnabled bool
	sub          *subscription.Service
}

// NewService: emailEnabled = true membuat baris pengiriman email untuk setiap notifikasi baru
// (diproses worker); false = hanya in-app.
func NewService(db *pgxpool.Pool, emailEnabled bool) *Service {
	return &Service{db: db, emailEnabled: emailEnabled}
}

// WithSubscription memasang pengecekan fitur paket (email_notifications) sebelum membuat outbox email.
func (s *Service) WithSubscription(sub *subscription.Service) *Service {
	s.sub = sub
	return s
}

type Message struct {
	Type       string // mis. approval.task_assigned
	Title      string
	Body       string
	EntityType string
	EntityID   string
}

// Notify membuat notifikasi untuk setiap membership aktif (dan user aktif) pada daftar penerima, dalam transaksi
// pemanggil. Penerima ganda dibuang; penerima tidak aktif atau milik organisasi lain dilewati.
func (s *Service) Notify(ctx context.Context, tx pgx.Tx, orgID string, recipients []string, m Message) error {
	seen := map[string]bool{}
	ids := make([]string, 0, len(recipients))
	for _, r := range recipients {
		r = strings.ToLower(r)
		if !dbx.IsUUID(r) || seen[r] {
			continue
		}
		seen[r] = true
		ids = append(ids, r)
	}
	if len(ids) == 0 {
		return nil
	}
	var entityID any
	if m.EntityID != "" {
		entityID = m.EntityID
	}
	var entityType any
	if m.EntityType != "" {
		entityType = m.EntityType
	}
	rows, err := tx.Query(ctx, `INSERT INTO notifications (organization_id, recipient_membership_id, type, title, body, entity_type, entity_id)
		SELECT $1, mb.id, $2, $3, $4, $5, $6 FROM memberships mb JOIN users u ON u.id=mb.user_id
		WHERE mb.organization_id=$1 AND mb.status='active' AND u.status='active' AND mb.id=ANY($7::uuid[])
		RETURNING id`, orgID, m.Type, truncate(m.Title, 300), truncate(m.Body, 4000), entityType, entityID, ids)
	if err != nil {
		return err
	}
	var created []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		created = append(created, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if !s.emailEnabled || len(created) == 0 {
		return nil
	}
	if s.sub != nil {
		ok, err := s.sub.HasFeatureTx(ctx, tx, orgID, subscription.FeatureEmailNotifications)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO notification_deliveries (organization_id, notification_id, channel)
		SELECT $1, n, 'email' FROM unnest($2::uuid[]) AS n`, orgID, created)
	return err
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// ---------- baca (milik sendiri) ----------

type Notification struct {
	ID         string     `json:"id"`
	Type       string     `json:"type"`
	Title      string     `json:"title"`
	Body       string     `json:"body"`
	EntityType *string    `json:"entity_type"`
	EntityID   *string    `json:"entity_id"`
	ReadAt     *time.Time `json:"read_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

type Page struct {
	Items      []Notification `json:"items"`
	NextCursor string         `json:"next_cursor,omitempty"`
}

func (s *Service) List(ctx context.Context, p auth.Principal, unreadOnly bool, limit int, cursor string) (*Page, error) {
	limit = dbx.ClampLimit(limit)
	q := `SELECT id, type, title, body, entity_type, entity_id, read_at, created_at FROM notifications
		WHERE organization_id=$1 AND recipient_membership_id=$2`
	args := []any{p.OrgID, p.MembershipID}
	if unreadOnly {
		q += ` AND read_at IS NULL`
	}
	if cursor != "" {
		parts, ok := dbx.DecodeCursor(cursor, 2)
		ts, err := time.Parse(time.RFC3339Nano, first(parts))
		if !ok || err != nil || !dbx.IsUUID(parts[1]) {
			return nil, ErrInvalidInput
		}
		q += ` AND (created_at, id) < ($3, $4::uuid)`
		args = append(args, ts, parts[1])
	}
	q += ` ORDER BY created_at DESC, id DESC LIMIT ` + strconv.Itoa(limit+1)
	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := &Page{Items: []Notification{}}
	for rows.Next() {
		var n Notification
		if err := rows.Scan(&n.ID, &n.Type, &n.Title, &n.Body, &n.EntityType, &n.EntityID, &n.ReadAt, &n.CreatedAt); err != nil {
			return nil, err
		}
		page.Items = append(page.Items, n)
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

func first(p []string) string {
	if len(p) > 0 {
		return p[0]
	}
	return ""
}

func (s *Service) UnreadCount(ctx context.Context, p auth.Principal) (int, error) {
	var n int
	err := s.db.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE organization_id=$1 AND recipient_membership_id=$2 AND read_at IS NULL`,
		p.OrgID, p.MembershipID).Scan(&n)
	return n, err
}

// MarkRead idempoten; notifikasi milik orang lain atau organisasi lain = tidak ditemukan.
func (s *Service) MarkRead(ctx context.Context, p auth.Principal, id string) (*Notification, error) {
	if !dbx.IsUUID(id) {
		return nil, ErrNotFound
	}
	var n Notification
	err := s.db.QueryRow(ctx, `UPDATE notifications SET read_at=COALESCE(read_at, now())
		WHERE id=$1 AND organization_id=$2 AND recipient_membership_id=$3
		RETURNING id, type, title, body, entity_type, entity_id, read_at, created_at`, id, p.OrgID, p.MembershipID).
		Scan(&n.ID, &n.Type, &n.Title, &n.Body, &n.EntityType, &n.EntityID, &n.ReadAt, &n.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &n, err
}

func (s *Service) MarkAllRead(ctx context.Context, p auth.Principal) (int64, error) {
	tag, err := s.db.Exec(ctx, `UPDATE notifications SET read_at=now()
		WHERE organization_id=$1 AND recipient_membership_id=$2 AND read_at IS NULL`, p.OrgID, p.MembershipID)
	return tag.RowsAffected(), err
}

// ---------- pemantauan pengiriman ----------

type Delivery struct {
	ID             string     `json:"id"`
	NotificationID string     `json:"notification_id"`
	Channel        string     `json:"channel"`
	Status         string     `json:"status"`
	Attempts       int        `json:"attempts"`
	NextAttemptAt  time.Time  `json:"next_attempt_at"`
	LastError      *string    `json:"last_error"`
	SentAt         *time.Time `json:"sent_at"`
	Type           string     `json:"notification_type"`
	Title          string     `json:"notification_title"`
	RecipientName  string     `json:"recipient_name"`
	CreatedAt      time.Time  `json:"created_at"`
}

type DeliveryPage struct {
	Items      []Delivery `json:"items"`
	NextCursor string     `json:"next_cursor,omitempty"`
}

func (s *Service) Deliveries(ctx context.Context, orgID, status string, limit int, cursor string) (*DeliveryPage, error) {
	switch status {
	case "", "pending", "sending", "sent", "failed", "dead":
	default:
		return nil, ErrInvalidInput
	}
	limit = dbx.ClampLimit(limit)
	q := `SELECT d.id, d.notification_id, d.channel, d.status, d.attempts, d.next_attempt_at, d.last_error, d.sent_at,
			n.type, n.title, u.full_name, d.created_at
		FROM notification_deliveries d
		JOIN notifications n ON n.organization_id=d.organization_id AND n.id=d.notification_id
		JOIN memberships m ON m.organization_id=n.organization_id AND m.id=n.recipient_membership_id
		JOIN users u ON u.id=m.user_id
		WHERE d.organization_id=$1 AND ($2='' OR d.status=$2)`
	args := []any{orgID, status}
	if cursor != "" {
		parts, ok := dbx.DecodeCursor(cursor, 2)
		ts, err := time.Parse(time.RFC3339Nano, first(parts))
		if !ok || err != nil || !dbx.IsUUID(parts[1]) {
			return nil, ErrInvalidInput
		}
		q += ` AND (d.created_at, d.id) < ($3, $4::uuid)`
		args = append(args, ts, parts[1])
	}
	q += ` ORDER BY d.created_at DESC, d.id DESC LIMIT ` + strconv.Itoa(limit+1)
	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := &DeliveryPage{Items: []Delivery{}}
	for rows.Next() {
		var d Delivery
		if err := rows.Scan(&d.ID, &d.NotificationID, &d.Channel, &d.Status, &d.Attempts, &d.NextAttemptAt, &d.LastError, &d.SentAt,
			&d.Type, &d.Title, &d.RecipientName, &d.CreatedAt); err != nil {
			return nil, err
		}
		page.Items = append(page.Items, d)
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

// Retry mengantrekan ulang pengiriman yang failed/dead dengan jatah percobaan baru.
func (s *Service) Retry(ctx context.Context, p auth.Principal, id string) error {
	if !dbx.IsUUID(id) {
		return ErrNotFound
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM notification_deliveries WHERE id=$1 AND organization_id=$2 FOR UPDATE`, id, p.OrgID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != "failed" && status != "dead" {
		return ErrInvalidState
	}
	if _, err := tx.Exec(ctx, `UPDATE notification_deliveries SET status='pending', attempts=0, next_attempt_at=now(), locked_until=NULL, updated_at=now()
		WHERE id=$1`, id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "notification.delivery_retry", EntityType: "notification_delivery", EntityID: id,
		Metadata: map[string]any{"from_status": status}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ---------- outbox email umum (mis. undangan) ----------

type OutboundEmail struct {
	ID            string     `json:"id"`
	Purpose       string     `json:"purpose"`
	ToEmail       string     `json:"to_email"`
	Subject       string     `json:"subject"`
	Status        string     `json:"status"`
	Attempts      int        `json:"attempts"`
	NextAttemptAt time.Time  `json:"next_attempt_at"`
	LastError     *string    `json:"last_error"`
	SentAt        *time.Time `json:"sent_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

type OutboundPage struct {
	Items      []OutboundEmail `json:"items"`
	NextCursor string          `json:"next_cursor,omitempty"`
}

// OutboundEmails memantau email umum organisasi. Isi pesan (yang dapat memuat token) tidak pernah ditampilkan.
func (s *Service) OutboundEmails(ctx context.Context, orgID, status string, limit int, cursor string) (*OutboundPage, error) {
	switch status {
	case "", "pending", "sending", "sent", "failed", "dead":
	default:
		return nil, ErrInvalidInput
	}
	limit = dbx.ClampLimit(limit)
	q := `SELECT id, purpose, to_email::text, subject, status, attempts, next_attempt_at, last_error, sent_at, created_at
		FROM outbound_emails WHERE organization_id=$1 AND ($2='' OR status=$2)`
	args := []any{orgID, status}
	if cursor != "" {
		parts, ok := dbx.DecodeCursor(cursor, 2)
		ts, err := time.Parse(time.RFC3339Nano, first(parts))
		if !ok || err != nil || !dbx.IsUUID(parts[1]) {
			return nil, ErrInvalidInput
		}
		q += ` AND (created_at, id) < ($3, $4::uuid)`
		args = append(args, ts, parts[1])
	}
	q += ` ORDER BY created_at DESC, id DESC LIMIT ` + strconv.Itoa(limit+1)
	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := &OutboundPage{Items: []OutboundEmail{}}
	for rows.Next() {
		var e OutboundEmail
		if err := rows.Scan(&e.ID, &e.Purpose, &e.ToEmail, &e.Subject, &e.Status, &e.Attempts, &e.NextAttemptAt, &e.LastError, &e.SentAt, &e.CreatedAt); err != nil {
			return nil, err
		}
		page.Items = append(page.Items, e)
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

// RetryOutbound mengantrekan ulang email failed/dead dengan jatah percobaan baru.
func (s *Service) RetryOutbound(ctx context.Context, p auth.Principal, id string) error {
	if !dbx.IsUUID(id) {
		return ErrNotFound
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM outbound_emails WHERE id=$1 AND organization_id=$2 FOR UPDATE`, id, p.OrgID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != "failed" && status != "dead" {
		return ErrInvalidState
	}
	if _, err := tx.Exec(ctx, `UPDATE outbound_emails SET status='pending', attempts=0, next_attempt_at=now(), locked_until=NULL, updated_at=now() WHERE id=$1`, id); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "notification.outbound_retry", EntityType: "outbound_email", EntityID: id, Metadata: map[string]any{"from_status": status}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
