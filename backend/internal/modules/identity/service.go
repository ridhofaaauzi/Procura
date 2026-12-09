// Package identity: registrasi, login, sesi, organisasi aktif, membership, dan invitation.
package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/modules/subscription"
	"github.com/procura/procura/backend/internal/platform/auth"
)

var (
	ErrInvalidInput       = errors.New("input tidak valid")
	ErrEmailTaken         = errors.New("email sudah terdaftar")
	ErrInvalidCredentials = errors.New("email atau password salah")
	ErrInvalidToken       = errors.New("token tidak valid atau kedaluwarsa")
	ErrUnauthenticated    = errors.New("autentikasi diperlukan")
	ErrForbidden          = errors.New("tidak memiliki akses")
	ErrNotFound           = errors.New("data tidak ditemukan")
	ErrConflict           = errors.New("data sudah ada")
	ErrEmailNotConfigured = errors.New("pengiriman email belum dikonfigurasi, undangan tidak dapat dikirim")
)

const (
	RefreshTTL     = 30 * 24 * time.Hour
	InvitationTTL  = 7 * 24 * time.Hour
	MinPasswordLen = 10
	MaxPasswordLen = 128 // byte; membatasi biaya hashing argon2id untuk input yang tidak wajar
)

// Role sistem yang di-seed pada setiap organisasi baru (PRD 3.1).
var systemRoles = []struct{ Code, Name string }{
	{"owner", "Owner"},
	{"admin", "Admin"},
	{"requester", "Employee / Requester"},
	{"dept_manager", "Department Manager"},
	{"procurement", "Procurement"},
	{"finance", "Finance"},
}

type Service struct {
	db     *pgxpool.Pool
	tokens *auth.TokenIssuer
	now    func() time.Time
	sub    *subscription.Service

	maxFailures int           // login gagal berturut-turut sebelum akun dikunci; 0 = nonaktif
	lockout     time.Duration // lama penguncian
	invite      InviteDelivery
}

// InviteDelivery menentukan cara token undangan sampai ke penerima. Token adalah rahasia yang memungkinkan
// pembuatan akun untuk email undangan, sehingga tidak boleh dikembalikan ke pembuat undangan pada produksi.
type InviteDelivery struct {
	Email       bool   // kirim lewat outbox email (butuh SMTP + worker)
	ExposeToken bool   // kembalikan token di respons: hanya untuk pengembangan lokal tanpa SMTP
	PublicURL   string // opsional; basis tautan penerimaan di email (token di fragmen, tidak dikirim ke server)
}

// NewService: default mengembalikan token di respons (mode pengembangan) agar tes dan alur lokal tetap sederhana.
// Produksi harus memanggil WithInvitationDelivery.
func NewService(db *pgxpool.Pool, tokens *auth.TokenIssuer) *Service {
	return &Service{db: db, tokens: tokens, now: time.Now, invite: InviteDelivery{ExposeToken: true}}
}

func (s *Service) WithInvitationDelivery(d InviteDelivery) *Service {
	s.invite = d
	return s
}

// WithLockout mengaktifkan penguncian akun sementara setelah max login gagal berturut-turut.
func (s *Service) WithLockout(max int, d time.Duration) *Service {
	s.maxFailures, s.lockout = max, d
	return s
}

// WithSubscription memasang penegakan kuota anggota berdasarkan paket langganan organisasi.
func (s *Service) WithSubscription(sub *subscription.Service) *Service {
	s.sub = sub
	return s
}

type dbtx interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type Session struct {
	AccessToken    string    `json:"access_token"`
	AccessExpires  time.Time `json:"access_expires_at"`
	RefreshToken   string    `json:"refresh_token"`
	OrganizationID string    `json:"organization_id"`
}

type Meta struct{ UserAgent, IP string }

// ---------- Register ----------

type RegisterInput struct {
	Email, Password, FullName, OrganizationName string
}

func (s *Service) Register(ctx context.Context, in RegisterInput, meta Meta) (*Session, error) {
	in.Email = normalizeEmail(in.Email)
	in.FullName = strings.TrimSpace(in.FullName)
	in.OrganizationName = strings.TrimSpace(in.OrganizationName)
	if !validEmail(in.Email) || in.FullName == "" || in.OrganizationName == "" {
		return nil, ErrInvalidInput
	}
	if err := validatePassword(in.Password); err != nil {
		return nil, err
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		return nil, err
	}

	var sess *Session
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		var userID string
		if err := tx.QueryRow(ctx,
			`INSERT INTO users (email, password_hash, full_name) VALUES ($1,$2,$3) RETURNING id`,
			in.Email, hash, in.FullName).Scan(&userID); err != nil {
			if isUnique(err) {
				return ErrEmailTaken
			}
			return err
		}
		orgID, ownerRoleID, err := s.createOrganization(ctx, tx, in.OrganizationName)
		if err != nil {
			return err
		}
		var memID string
		if err := tx.QueryRow(ctx,
			`INSERT INTO memberships (organization_id, user_id, role_id) VALUES ($1,$2,$3) RETURNING id`,
			orgID, userID, ownerRoleID).Scan(&memID); err != nil {
			return err
		}
		for _, e := range []audit.Entry{
			{Action: "user.register", EntityType: "user", EntityID: userID},
			{Action: "organization.create", EntityType: "organization", EntityID: orgID, Metadata: map[string]any{"name": in.OrganizationName}},
		} {
			e.OrgID, e.ActorUserID, e.ActorMembershipID = orgID, userID, memID
			if err := audit.Record(ctx, tx, e); err != nil {
				return err
			}
		}
		sess, err = s.issueSession(ctx, tx, auth.Principal{UserID: userID, OrgID: orgID, MembershipID: memID}, meta)
		return err
	})
	return sess, err
}

// createOrganization membuat organisasi + role sistem; mengembalikan id org dan id role owner.
func (s *Service) createOrganization(ctx context.Context, tx dbtx, name string) (orgID, ownerRoleID string, err error) {
	slug := slugify(name) + "-" + randHex(3)
	if err = tx.QueryRow(ctx, `INSERT INTO organizations (name, slug) VALUES ($1,$2) RETURNING id`, name, slug).Scan(&orgID); err != nil {
		return
	}
	for _, r := range systemRoles {
		var id string
		if err = tx.QueryRow(ctx,
			`INSERT INTO roles (organization_id, code, name, is_system) VALUES ($1,$2,$3,true) RETURNING id`,
			orgID, r.Code, r.Name).Scan(&id); err != nil {
			return
		}
		if r.Code == "owner" {
			ownerRoleID = id
		}
		// salin template permission default untuk role sistem ini
		if _, err = tx.Exec(ctx, `INSERT INTO role_permissions (organization_id, role_id, permission_code)
			SELECT $1, $2, permission_code FROM role_template_permissions WHERE role_code=$3`, orgID, id, r.Code); err != nil {
			return
		}
	}
	// Setiap organisasi baru otomatis mulai pada paket Starter aktif (OQ-04).
	if _, err = tx.Exec(ctx, `INSERT INTO organization_subscriptions (organization_id, plan_code, status)
		VALUES ($1, 'starter', 'active')`, orgID); err != nil {
		return
	}
	return
}

// ---------- Login / Refresh / Logout / Switch ----------

// dummyHash dipakai agar waktu respons login tidak membocorkan keberadaan email.
var dummyHash, _ = auth.HashPassword("dummy-password-for-timing")

func (s *Service) Login(ctx context.Context, email, password, orgID string, meta Meta) (*Session, error) {
	return s.LoginWithMFA(ctx, email, password, orgID, "", meta)
}

func (s *Service) LoginWithMFA(ctx context.Context, email, password, orgID, mfaCode string, meta Meta) (*Session, error) {
	email = normalizeEmail(email)
	if len(password) > MaxPasswordLen { // tidak mungkin benar; jangan habiskan CPU/memori untuk hashing input raksasa
		return nil, ErrInvalidCredentials
	}
	var userID, hash, status string
	var locked, totpEnabled bool
	var totpSecret *string
	var recoveryHashes []string
	err := s.db.QueryRow(ctx, `SELECT id, password_hash, status, (locked_until IS NOT NULL AND locked_until > now()),
			totp_enabled, totp_secret, recovery_code_hashes
		FROM users WHERE email=$1`, email).Scan(&userID, &hash, &status, &locked, &totpEnabled, &totpSecret, &recoveryHashes)
	if errors.Is(err, pgx.ErrNoRows) {
		_, _ = auth.VerifyPassword(password, dummyHash)
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	if locked {
		// Akun terkunci: jangan memverifikasi password sungguhan (agar penguncian tidak menjadi oracle tebakan)
		// dan tetap pakai respons serta waktu yang sama dengan kegagalan biasa.
		_, _ = auth.VerifyPassword(password, dummyHash)
		return nil, ErrInvalidCredentials
	}
	ok, _ := auth.VerifyPassword(password, hash)
	if !ok || status != "active" {
		s.recordLoginFailure(ctx, userID)
		return nil, ErrInvalidCredentials
	}
	var consumedRecovery []string
	usedRecovery := false
	if totpEnabled {
		if strings.TrimSpace(mfaCode) == "" {
			return nil, ErrMFARequired
		}
		validTOTP := totpSecret != nil && auth.VerifyTOTP(*totpSecret, mfaCode, s.now().UTC())
		if !validTOTP {
			rem, recOK := auth.ConsumeRecoveryCode(mfaCode, recoveryHashes)
			if !recOK {
				s.recordLoginFailure(ctx, userID)
				return nil, ErrInvalidMFACode
			}
			consumedRecovery = rem
			usedRecovery = true
		}
	}
	if _, err := s.db.Exec(ctx, `UPDATE users SET failed_login_count=0, locked_until=NULL
		WHERE id=$1 AND (failed_login_count<>0 OR locked_until IS NOT NULL)`, userID); err != nil {
		return nil, err
	}
	var sess *Session
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		if usedRecovery {
			if _, err := tx.Exec(ctx, `UPDATE users SET recovery_code_hashes=$2, updated_at=now() WHERE id=$1`, userID, consumedRecovery); err != nil {
				return err
			}
		}
		p, err := s.pickMembership(ctx, tx, userID, orgID)
		if err != nil {
			return err
		}
		sess, err = s.issueSession(ctx, tx, p, meta)
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: userID, ActorMembershipID: p.MembershipID,
			Action: "auth.login", EntityType: "user", EntityID: userID,
			Metadata: map[string]any{"mfa": totpEnabled, "recovery_used": usedRecovery}})
	})
	return sess, err
}

// recordLoginFailure mencatat kegagalan dan, bila ambang tercapai, mengunci akun sementara. Penghitungan dilakukan
// dalam satu statement atomik dengan row lock sehingga percobaan paralel tidak melewati ambang.
func (s *Service) recordLoginFailure(ctx context.Context, userID string) {
	_ = audit.Record(ctx, s.db, audit.Entry{ActorUserID: userID, Action: "auth.login_failed", EntityType: "user", EntityID: userID})
	if s.maxFailures <= 0 {
		return
	}
	var count int
	var lockedNow bool
	err := s.db.QueryRow(ctx, `WITH cur AS (
			SELECT id, CASE WHEN locked_until IS NOT NULL AND locked_until <= now() THEN 0 ELSE failed_login_count END AS c
			FROM users WHERE id=$1 FOR UPDATE)
		UPDATE users u SET failed_login_count = cur.c + 1,
			locked_until = CASE WHEN cur.c + 1 >= $2 THEN now() + ($3 * interval '1 second') ELSE NULL END
		FROM cur WHERE u.id = cur.id
		RETURNING u.failed_login_count, (cur.c + 1 >= $2)`, userID, s.maxFailures, s.lockout.Seconds()).Scan(&count, &lockedNow)
	if err != nil || !lockedNow {
		return
	}
	_ = audit.Record(ctx, s.db, audit.Entry{ActorUserID: userID, Action: "auth.account_locked", EntityType: "user", EntityID: userID,
		Metadata: map[string]any{"failed_attempts": count, "lock_seconds": int(s.lockout.Seconds())}})
}

// pickMembership memilih membership aktif: organisasi yang diminta, atau yang terbaru.
func (s *Service) pickMembership(ctx context.Context, q dbtx, userID, orgID string) (auth.Principal, error) {
	var memID, org string
	var err error
	if orgID != "" {
		err = q.QueryRow(ctx, `SELECT m.id, m.organization_id FROM memberships m JOIN organizations o ON o.id=m.organization_id
			WHERE m.user_id=$1 AND m.organization_id=$2 AND m.status='active' AND o.status='active'`, userID, orgID).Scan(&memID, &org)
	} else {
		err = q.QueryRow(ctx, `SELECT m.id, m.organization_id FROM memberships m JOIN organizations o ON o.id=m.organization_id
			WHERE m.user_id=$1 AND m.status='active' AND o.status='active' ORDER BY m.created_at DESC LIMIT 1`, userID).Scan(&memID, &org)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Principal{}, ErrForbidden
	}
	if err != nil {
		return auth.Principal{}, err
	}
	return auth.Principal{UserID: userID, OrgID: org, MembershipID: memID}, nil
}

// Refresh merotasi refresh token. Pemakaian ulang token yang sudah dicabut dianggap
// pencurian token: seluruh sesi user dicabut.
func (s *Service) Refresh(ctx context.Context, refreshToken string, meta Meta) (*Session, error) {
	return s.rotate(ctx, refreshToken, "", meta)
}

// SwitchOrg memindahkan organisasi aktif dan merotasi refresh token.
func (s *Service) SwitchOrg(ctx context.Context, refreshToken, orgID string, meta Meta) (*Session, error) {
	if orgID == "" {
		return nil, ErrInvalidInput
	}
	return s.rotate(ctx, refreshToken, orgID, meta)
}

func (s *Service) rotate(ctx context.Context, refreshToken, newOrgID string, meta Meta) (*Session, error) {
	var sess *Session
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var id, userID string
		var orgID *string
		var expires time.Time
		var revoked *time.Time
		err := tx.QueryRow(ctx, `SELECT id, user_id, organization_id, expires_at, revoked_at FROM refresh_tokens
			WHERE token_hash=$1 FOR UPDATE`, hashToken(refreshToken)).Scan(&id, &userID, &orgID, &expires, &revoked)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidToken
		}
		if err != nil {
			return err
		}
		if revoked != nil {
			// reuse detection: cabut semua sesi aktif user
			_, _ = tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, userID)
			return errReuse
		}
		if !expires.After(s.now()) {
			return ErrInvalidToken
		}
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM users WHERE id=$1`, userID).Scan(&status); err != nil || status != "active" {
			return ErrInvalidToken
		}
		target := newOrgID
		if target == "" && orgID != nil {
			target = *orgID
		}
		p, err := s.pickMembership(ctx, tx, userID, target)
		if err != nil {
			if newOrgID == "" {
				return ErrInvalidToken
			}
			return err
		}
		sess, err = s.issueSession(ctx, tx, p, meta)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at=now(),
			replaced_by=(SELECT id FROM refresh_tokens WHERE token_hash=$2) WHERE id=$1`, id, hashToken(sess.RefreshToken)); err != nil {
			return err
		}
		if newOrgID != "" {
			md := map[string]any{}
			if orgID != nil {
				md["from_organization_id"] = *orgID
			}
			return audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: userID, ActorMembershipID: p.MembershipID,
				Action: "auth.switch_org", EntityType: "organization", EntityID: p.OrgID, Metadata: md})
		}
		return nil
	})
	if errors.Is(err, errReuse) {
		// transaksi di-rollback oleh inTx; ulangi pencabutan di luar transaksi
		s.revokeAllForToken(ctx, refreshToken)
		return nil, ErrInvalidToken
	}
	return sess, err
}

var errReuse = errors.New("refresh token reuse")

func (s *Service) revokeAllForToken(ctx context.Context, refreshToken string) {
	var userID string
	if err := s.db.QueryRow(ctx, `SELECT user_id FROM refresh_tokens WHERE token_hash=$1`, hashToken(refreshToken)).Scan(&userID); err != nil {
		return
	}
	_, _ = s.db.Exec(ctx, `UPDATE refresh_tokens SET revoked_at=now() WHERE revoked_at IS NULL AND user_id=$1`, userID)
	_ = audit.Record(ctx, s.db, audit.Entry{ActorUserID: userID, Action: "auth.refresh_reuse_detected", EntityType: "user", EntityID: userID})
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		var userID string
		var orgID *string
		err := tx.QueryRow(ctx, `UPDATE refresh_tokens SET revoked_at=now() WHERE token_hash=$1 AND revoked_at IS NULL
			RETURNING user_id, organization_id`, hashToken(refreshToken)).Scan(&userID, &orgID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // idempoten
		}
		if err != nil {
			return err
		}
		e := audit.Entry{ActorUserID: userID, Action: "auth.logout", EntityType: "user", EntityID: userID}
		if orgID != nil {
			e.OrgID = *orgID
		}
		return audit.Record(ctx, tx, e)
	})
}

func (s *Service) issueSession(ctx context.Context, q dbtx, p auth.Principal, meta Meta) (*Session, error) {
	now := s.now()
	access, exp, err := s.tokens.Issue(p, now)
	if err != nil {
		return nil, err
	}
	refresh := randToken()
	var ip any
	if meta.IP != "" {
		ip = meta.IP
	}
	_, err = q.Exec(ctx, `INSERT INTO refresh_tokens (user_id, organization_id, token_hash, expires_at, user_agent, ip)
		VALUES ($1,$2,$3,$4,$5,$6)`, p.UserID, p.OrgID, hashToken(refresh), now.Add(RefreshTTL), nullIfEmpty(meta.UserAgent), ip)
	if err != nil {
		return nil, err
	}
	return &Session{AccessToken: access, AccessExpires: exp, RefreshToken: refresh, OrganizationID: p.OrgID}, nil
}

// ---------- Principal validation & profile ----------

// Authenticate memvalidasi status user, organisasi, dan membership pada setiap request (FR-AUTH-04).
func (s *Service) Authenticate(ctx context.Context, p auth.Principal) error {
	var ok bool
	err := s.db.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM memberships m
		JOIN users u ON u.id=m.user_id JOIN organizations o ON o.id=m.organization_id
		WHERE m.id=$1 AND m.user_id=$2 AND m.organization_id=$3
		  AND m.status='active' AND u.status='active' AND o.status='active')`,
		p.MembershipID, p.UserID, p.OrgID).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return ErrUnauthenticated
	}
	return nil
}

type MembershipInfo struct {
	MembershipID   string `json:"membership_id"`
	OrganizationID string `json:"organization_id"`
	Organization   string `json:"organization_name"`
	Role           string `json:"role"`
}

type Profile struct {
	ID          string           `json:"id"`
	Email       string           `json:"email"`
	FullName    string           `json:"full_name"`
	ActiveOrgID string           `json:"active_organization_id"`
	Memberships []MembershipInfo `json:"memberships"`
}

func (s *Service) Me(ctx context.Context, p auth.Principal) (*Profile, error) {
	prof := &Profile{ActiveOrgID: p.OrgID, Memberships: []MembershipInfo{}}
	if err := s.db.QueryRow(ctx, `SELECT id, email, full_name FROM users WHERE id=$1`, p.UserID).
		Scan(&prof.ID, &prof.Email, &prof.FullName); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT m.id, o.id, o.name, r.code FROM memberships m
		JOIN organizations o ON o.id=m.organization_id
		JOIN roles r ON r.organization_id=m.organization_id AND r.id=m.role_id
		WHERE m.user_id=$1 AND m.status='active' AND o.status='active' ORDER BY o.name`, p.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var mi MembershipInfo
		if err := rows.Scan(&mi.MembershipID, &mi.OrganizationID, &mi.Organization, &mi.Role); err != nil {
			return nil, err
		}
		prof.Memberships = append(prof.Memberships, mi)
	}
	return prof, rows.Err()
}

// ---------- Invitations ----------

type Invitation struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	Token     string    `json:"token,omitempty"` // hanya diisi pada mode dev tanpa SMTP; selain itu dikirim lewat email
	ExpiresAt time.Time `json:"expires_at"`
}

// CreateInvitation: pemeriksaan permission (member.invite) dan eskalasi role dilakukan di lapisan HTTP (modul access).
func (s *Service) CreateInvitation(ctx context.Context, p auth.Principal, email, roleCode string) (*Invitation, error) {
	email = normalizeEmail(email)
	if !validEmail(email) || roleCode == "" || roleCode == "owner" {
		return nil, ErrInvalidInput
	}
	if !s.invite.Email && !s.invite.ExposeToken {
		return nil, ErrEmailNotConfigured // tanpa jalur pengiriman, undangan tidak akan pernah bisa diterima
	}
	var roleID string
	if err := s.db.QueryRow(ctx, `SELECT id FROM roles WHERE organization_id=$1 AND code=$2`, p.OrgID, roleCode).Scan(&roleID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvalidInput
		}
		return nil, err
	}
	var already bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM memberships m JOIN users u ON u.id=m.user_id
		WHERE m.organization_id=$1 AND u.email=$2 AND m.status<>'removed')`, p.OrgID, email).Scan(&already); err != nil {
		return nil, err
	}
	if already {
		return nil, ErrConflict
	}
	token := randToken()
	inv := &Invitation{Email: email, Role: roleCode, Token: token, ExpiresAt: s.now().Add(InvitationTTL)}
	// undangan pending yang sudah kedaluwarsa tidak boleh menghalangi undangan baru
	_, _ = s.db.Exec(ctx, `UPDATE invitations SET status='expired' WHERE organization_id=$1 AND email=$2 AND status='pending' AND expires_at<=now()`, p.OrgID, email)
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		if s.sub != nil {
			if err := s.sub.CheckMemberQuota(ctx, tx, p.OrgID, ""); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, `INSERT INTO invitations (organization_id, email, role_id, token_hash, invited_by, expires_at)
			VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, p.OrgID, email, roleID, hashToken(token), p.MembershipID, inv.ExpiresAt).Scan(&inv.ID); err != nil {
			if isUnique(err) {
				return ErrConflict
			}
			return err
		}
		if s.invite.Email {
			if err := s.queueInvitationEmail(ctx, tx, p, inv, roleCode, token); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
			Action: "invitation.create", EntityType: "invitation", EntityID: inv.ID,
			Metadata: map[string]any{"email": email, "role": roleCode, "delivery": s.deliveryMode()}})
	})
	if err != nil {
		return nil, err
	}
	if !s.invite.ExposeToken {
		inv.Token = "" // jangan pernah membocorkan token ke pembuat undangan
	}
	return inv, nil
}

func (s *Service) deliveryMode() string {
	if s.invite.Email {
		return "email"
	}
	return "response_dev"
}

// queueInvitationEmail menulis email undangan ke outbox dalam transaksi yang sama dengan undangannya,
// sehingga keduanya ada atau tidak sama sekali; pengiriman dilakukan worker dengan retry.
func (s *Service) queueInvitationEmail(ctx context.Context, tx pgx.Tx, p auth.Principal, inv *Invitation, roleCode, token string) error {
	var org, inviter string
	if err := tx.QueryRow(ctx, `SELECT o.name, u.full_name FROM organizations o, users u WHERE o.id=$1 AND u.id=$2`, p.OrgID, p.UserID).Scan(&org, &inviter); err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Halo,\n\n%s mengundang Anda bergabung ke organisasi \"%s\" di Procura dengan peran %s.\n\n", inviter, org, roleCode)
	fmt.Fprintf(&b, "Token undangan: %s\n", token)
	if u := strings.TrimRight(s.invite.PublicURL, "/"); u != "" {
		fmt.Fprintf(&b, "Atau buka tautan berikut untuk menerima undangan: %s/accept-invitation#token=%s\n", u, token)
	}
	fmt.Fprintf(&b, "\nUndangan berlaku sampai %s UTC. Jika Anda tidak merasa diundang, abaikan email ini.\n", inv.ExpiresAt.UTC().Format("2006-01-02 15:04"))
	subject := "Undangan bergabung ke " + truncateRunes(org, 150) + " di Procura"
	_, err := tx.Exec(ctx, `INSERT INTO outbound_emails (organization_id, purpose, entity_type, entity_id, to_email, subject, body)
		VALUES ($1,'invitation','invitation',$2,$3,$4,$5)`, p.OrgID, inv.ID, inv.Email, subject, b.String())
	return err
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

type AcceptInput struct {
	Token, Password, FullName string
	CallerUserID              string // terisi jika request membawa access token valid
}

// AcceptInvitation: akun yang sudah ada harus login sebagai pemilik email undangan;
// akun baru dibuat bila password dan nama diberikan (tanpa akun duplikat, PRD 3.3).
func (s *Service) AcceptInvitation(ctx context.Context, in AcceptInput, meta Meta) (*Session, error) {
	var sess *Session
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var invID, orgID, email, roleID, status string
		var expires time.Time
		err := tx.QueryRow(ctx, `SELECT id, organization_id, email, role_id, status, expires_at FROM invitations
			WHERE token_hash=$1 FOR UPDATE`, hashToken(in.Token)).Scan(&invID, &orgID, &email, &roleID, &status, &expires)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidToken
		}
		if err != nil {
			return err
		}
		if status != "pending" || !expires.After(s.now()) {
			return ErrInvalidToken
		}
		if s.sub != nil {
			if err := s.sub.CheckMemberQuota(ctx, tx, orgID, invID); err != nil {
				return err
			}
		}

		var userID string
		err = tx.QueryRow(ctx, `SELECT id FROM users WHERE email=$1`, email).Scan(&userID)
		switch {
		case err == nil:
			if in.CallerUserID != userID {
				return ErrUnauthenticated
			}
		case errors.Is(err, pgx.ErrNoRows):
			if len(in.Password) < MinPasswordLen || len(in.Password) > MaxPasswordLen || strings.TrimSpace(in.FullName) == "" {
				return ErrInvalidInput
			}
			hash, herr := auth.HashPassword(in.Password)
			if herr != nil {
				return herr
			}
			if err := tx.QueryRow(ctx, `INSERT INTO users (email, password_hash, full_name) VALUES ($1,$2,$3) RETURNING id`,
				email, hash, strings.TrimSpace(in.FullName)).Scan(&userID); err != nil {
				return err
			}
		default:
			return err
		}

		var memID string
		err = tx.QueryRow(ctx, `INSERT INTO memberships (organization_id, user_id, role_id) VALUES ($1,$2,$3)
			ON CONFLICT (organization_id, user_id) DO UPDATE SET role_id=EXCLUDED.role_id, status='active', updated_at=now()
			WHERE memberships.status='removed' RETURNING id`, orgID, userID, roleID).Scan(&memID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict // sudah menjadi anggota aktif
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE invitations SET status='accepted', accepted_at=now() WHERE id=$1`, invID); err != nil {
			return err
		}
		// Token sudah terpakai: hapus salinannya dari outbox (jika belum terkirim/masih tersimpan).
		if _, err := tx.Exec(ctx, `UPDATE outbound_emails SET body='[isi dihapus: undangan sudah diterima]', updated_at=now()
			WHERE purpose='invitation' AND entity_id=$1`, invID); err != nil {
			return err
		}
		for _, e := range []audit.Entry{
			{Action: "invitation.accept", EntityType: "invitation", EntityID: invID},
			{Action: "membership.create", EntityType: "membership", EntityID: memID, Metadata: map[string]any{"role_id": roleID}},
		} {
			e.OrgID, e.ActorUserID, e.ActorMembershipID = orgID, userID, memID
			if err := audit.Record(ctx, tx, e); err != nil {
				return err
			}
		}
		sess, err = s.issueSession(ctx, tx, auth.Principal{UserID: userID, OrgID: orgID, MembershipID: memID}, meta)
		return err
	})
	return sess, err
}

// ---------- helpers ----------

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

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

func normalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }
func validEmail(e string) bool       { return len(e) <= 254 && emailRe.MatchString(e) }

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.Trim(nonAlnum.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if s == "" {
		return "org"
	}
	if len(s) > 40 {
		s = strings.Trim(s[:40], "-")
	}
	return s
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func randToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
