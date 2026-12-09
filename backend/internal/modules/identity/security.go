package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/platform/auth"
)

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

const PasswordResetTTL = 30 * time.Minute

var (
	ErrWeakPassword   = errors.New("password terlalu umum atau lemah; gunakan kombinasi yang lebih unik")
	ErrMFARequired    = errors.New("kode autentikasi dua faktor (MFA) diperlukan")
	ErrInvalidMFACode = errors.New("kode MFA atau recovery code tidak valid")
)

var commonPasswords = map[string]struct{}{
	"password123":  {},
	"password1234": {},
	"1234567890":   {},
	"12345678901":  {},
	"123456789012": {},
	"qwerty12345":  {},
	"qwertyuiop":   {},
	"admin12345":   {},
	"admin123456":  {},
	"procura123":   {},
	"procura1234":  {},
	"welcome123":   {},
	"letmein123":   {},
	"iloveyou123":  {},
	"indonesia123": {},
	"rahasia123":   {},
	"abcdefghij":   {},
}

func validatePassword(pw string) error {
	if len(pw) < MinPasswordLen || len(pw) > MaxPasswordLen {
		return ErrInvalidInput
	}
	lower := strings.ToLower(strings.TrimSpace(pw))
	if _, bad := commonPasswords[lower]; bad {
		return ErrWeakPassword
	}
	// Tolak password pendek yang seluruh karakternya sama (mis. "aaaaaaaaaa" atau "0000000000").
	if len(pw) <= 20 {
		allSame := true
		for i := 1; i < len(pw); i++ {
			if pw[i] != pw[0] {
				allSame = false
				break
			}
		}
		if allSame {
			return ErrWeakPassword
		}
	}
	return nil
}

// ---------- Password Reset ----------

type ResetRequestResult struct {
	Status string `json:"status"`
	// Token hanya dikembalikan di pengembangan lokal tanpa SMTP (sama seperti InviteDelivery).
	Token string `json:"token,omitempty"`
}

// RequestPasswordReset selalu mengembalikan status ok tanpa mengungkap apakah email terdaftar.
func (s *Service) RequestPasswordReset(ctx context.Context, email string, meta Meta) (*ResetRequestResult, error) {
	email = normalizeEmail(email)
	if !validEmail(email) {
		return nil, ErrInvalidInput
	}
	res := &ResetRequestResult{Status: "ok"}

	var userID, fullName, status string
	err := s.db.QueryRow(ctx, `SELECT id, full_name, status FROM users WHERE email=$1`, email).
		Scan(&userID, &fullName, &status)
	if errors.Is(err, pgx.ErrNoRows) || status != "active" {
		return res, nil
	}
	if err != nil {
		return nil, err
	}

	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return nil, err
	}
	rawToken := base64.RawURLEncoding.EncodeToString(rawBytes)
	hash := sha256Hex(rawToken)
	exp := s.now().UTC().Add(PasswordResetTTL)

	err = s.inTx(ctx, func(tx pgx.Tx) error {
		var ip any
		if meta.IP != "" {
			ip = meta.IP
		}
		if _, err := tx.Exec(ctx, `INSERT INTO password_reset_tokens (user_id, token_hash, expires_at, request_ip)
			VALUES ($1, $2, $3, $4::inet)`, userID, hash, exp, ip); err != nil {
			return err
		}
		if s.invite.Email {
			body := fmt.Sprintf("Halo %s,\n\nKami menerima permintaan reset password untuk akun Procura Anda.\nToken reset password: %s\n", fullName, rawToken)
			if s.invite.PublicURL != "" {
				body += fmt.Sprintf("Tautan reset: %s/reset-password#token=%s\n", s.invite.PublicURL, rawToken)
			}
			body += "\nToken berlaku 30 menit dan hanya dapat dipakai satu kali. Abaikan email ini bila Anda tidak memintanya."
			if _, err := tx.Exec(ctx, `INSERT INTO outbound_emails (purpose, entity_type, entity_id, to_email, subject, body)
				VALUES ('password_reset', 'user', $1, $2, 'Reset Password Akun Procura', $3)`, userID, email, body); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, audit.Entry{
			ActorUserID: userID,
			Action:      "auth.password_reset_requested",
			EntityType:  "user",
			EntityID:    userID,
		})
	})
	if err != nil {
		return nil, err
	}
	if s.invite.ExposeToken {
		res.Token = rawToken
	}
	return res, nil
}

// ResetPassword memvalidasi token sekali pakai, mengganti password, dan mencabut seluruh sesi refresh aktif.
func (s *Service) ResetPassword(ctx context.Context, rawToken, newPassword string, _ Meta) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return ErrInvalidToken
	}
	if err := validatePassword(newPassword); err != nil {
		return err
	}
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return err
	}
	tokenHash := sha256Hex(rawToken)

	return s.inTx(ctx, func(tx pgx.Tx) error {
		var tokenID, userID string
		var expiresAt time.Time
		var usedAt *time.Time
		err := tx.QueryRow(ctx, `SELECT id, user_id, expires_at, used_at
			FROM password_reset_tokens WHERE token_hash=$1 FOR UPDATE`, tokenHash).
			Scan(&tokenID, &userID, &expiresAt, &usedAt)
		if errors.Is(err, pgx.ErrNoRows) || usedAt != nil || !expiresAt.After(s.now().UTC()) {
			return ErrInvalidToken
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE password_reset_tokens SET used_at=now() WHERE id=$1`, tokenID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET password_hash=$2, failed_login_count=0, locked_until=NULL, updated_at=now() WHERE id=$1`,
			userID, hash); err != nil {
			return err
		}
		// Cabut seluruh sesi refresh aktif agar perangkat lama wajib login ulang.
		if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, userID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			ActorUserID: userID,
			Action:      "auth.password_reset",
			EntityType:  "user",
			EntityID:    userID,
		})
	})
}

// ---------- Active Sessions ----------

type ActiveSession struct {
	ID             string    `json:"id"`
	OrganizationID *string   `json:"organization_id"`
	UserAgent      *string   `json:"user_agent"`
	IP             *string   `json:"ip"`
	CreatedAt      time.Time `json:"created_at"`
	ExpiresAt      time.Time `json:"expires_at"`
}

func (s *Service) ListSessions(ctx context.Context, userID string) ([]ActiveSession, error) {
	rows, err := s.db.Query(ctx, `SELECT id, organization_id, user_agent, host(ip), created_at, expires_at
		FROM refresh_tokens
		WHERE user_id=$1 AND revoked_at IS NULL AND expires_at > now()
		ORDER BY created_at DESC LIMIT 50`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ActiveSession{}
	for rows.Next() {
		var it ActiveSession
		if err := rows.Scan(&it.ID, &it.OrganizationID, &it.UserAgent, &it.IP, &it.CreatedAt, &it.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Service) RevokeAllSessions(ctx context.Context, p auth.Principal) (int64, error) {
	var count int64
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, p.UserID)
		if err != nil {
			return err
		}
		count = tag.RowsAffected()
		return audit.Record(ctx, tx, audit.Entry{
			OrgID:             p.OrgID,
			ActorUserID:       p.UserID,
			ActorMembershipID: p.MembershipID,
			Action:            "auth.sessions_revoked",
			EntityType:        "user",
			EntityID:          p.UserID,
			Metadata:          map[string]any{"revoked_count": count},
		})
	})
	return count, err
}

// ---------- MFA (TOTP + Recovery Codes) ----------

type MFAStatus struct {
	Enabled             bool       `json:"enabled"`
	EnabledAt           *time.Time `json:"enabled_at"`
	RecoveryCodesRemain int        `json:"recovery_codes_remaining"`
}

type MFASetup struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauth_uri"`
}

type MFAEnabledResult struct {
	Enabled       bool     `json:"enabled"`
	RecoveryCodes []string `json:"recovery_codes"`
}

func (s *Service) GetMFAStatus(ctx context.Context, userID string) (*MFAStatus, error) {
	var st MFAStatus
	var hashes []string
	err := s.db.QueryRow(ctx, `SELECT totp_enabled, totp_enabled_at, recovery_code_hashes FROM users WHERE id=$1`, userID).
		Scan(&st.Enabled, &st.EnabledAt, &hashes)
	if err != nil {
		return nil, err
	}
	st.RecoveryCodesRemain = len(hashes)
	return &st, nil
}

func (s *Service) SetupMFA(ctx context.Context, userID string) (*MFASetup, error) {
	var email string
	var enabled bool
	if err := s.db.QueryRow(ctx, `SELECT email, totp_enabled FROM users WHERE id=$1`, userID).Scan(&email, &enabled); err != nil {
		return nil, err
	}
	if enabled {
		return nil, ErrConflict
	}
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		return nil, err
	}
	if _, err := s.db.Exec(ctx, `UPDATE users SET totp_secret=$2, updated_at=now() WHERE id=$1`, userID, secret); err != nil {
		return nil, err
	}
	return &MFASetup{
		Secret:     secret,
		OTPAuthURI: auth.BuildOTPAuthURI("Procura", email, secret),
	}, nil
}

func (s *Service) EnableMFA(ctx context.Context, p auth.Principal, code string) (*MFAEnabledResult, error) {
	var secret *string
	var enabled bool
	if err := s.db.QueryRow(ctx, `SELECT totp_secret, totp_enabled FROM users WHERE id=$1`, p.UserID).Scan(&secret, &enabled); err != nil {
		return nil, err
	}
	if enabled {
		return nil, ErrConflict
	}
	if secret == nil || *secret == "" || !auth.VerifyTOTP(*secret, code, s.now().UTC()) {
		return nil, ErrInvalidMFACode
	}
	plain, hashes, err := auth.GenerateRecoveryCodes(8)
	if err != nil {
		return nil, err
	}
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE users
			SET totp_enabled=true, totp_enabled_at=now(), recovery_code_hashes=$2, updated_at=now()
			WHERE id=$1`, p.UserID, hashes); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			OrgID:             p.OrgID,
			ActorUserID:       p.UserID,
			ActorMembershipID: p.MembershipID,
			Action:            "auth.mfa_enabled",
			EntityType:        "user",
			EntityID:          p.UserID,
		})
	})
	if err != nil {
		return nil, err
	}
	return &MFAEnabledResult{Enabled: true, RecoveryCodes: plain}, nil
}

func (s *Service) DisableMFA(ctx context.Context, p auth.Principal, password, code string) error {
	var hash string
	var secret *string
	var enabled bool
	var hashes []string
	if err := s.db.QueryRow(ctx, `SELECT password_hash, totp_secret, totp_enabled, recovery_code_hashes
		FROM users WHERE id=$1`, p.UserID).Scan(&hash, &secret, &enabled, &hashes); err != nil {
		return err
	}
	if !enabled {
		return ErrInvalidInput
	}
	ok, _ := auth.VerifyPassword(password, hash)
	if !ok {
		return ErrInvalidCredentials
	}
	validTOTP := secret != nil && auth.VerifyTOTP(*secret, code, s.now().UTC())
	_, validRecovery := auth.ConsumeRecoveryCode(code, hashes)
	if !validTOTP && !validRecovery {
		return ErrInvalidMFACode
	}
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE users
			SET totp_enabled=false, totp_secret=NULL, totp_enabled_at=NULL, recovery_code_hashes='{}', updated_at=now()
			WHERE id=$1`, p.UserID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			OrgID:             p.OrgID,
			ActorUserID:       p.UserID,
			ActorMembershipID: p.MembershipID,
			Action:            "auth.mfa_disabled",
			EntityType:        "user",
			EntityID:          p.UserID,
		})
	})
}
