package platformadmin

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/procura/procura/backend/internal/platform/auth"
)

var (
	ErrMFARequired    = errors.New("kode autentikasi dua faktor (MFA) diperlukan")
	ErrInvalidMFACode = errors.New("kode MFA atau recovery code tidak valid")
	ErrConflict       = errors.New("MFA sudah aktif")
)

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

func (s *Service) LoginWithMFA(ctx context.Context, email, password, mfaCode string, meta Meta) (*AdminSession, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(password) > MaxPasswordLen {
		return nil, ErrInvalidCredentials
	}
	var prof AdminProfile
	var hash string
	var locked bool
	var totpSecret *string
	var recoveryHashes []string
	err := s.db.QueryRow(ctx, `SELECT id, email, full_name, status, last_login_at, totp_enabled, password_hash,
			(locked_until IS NOT NULL AND locked_until > now()), totp_secret, recovery_code_hashes
		FROM platform_admins WHERE email = $1`, email).Scan(
		&prof.ID, &prof.Email, &prof.FullName, &prof.Status, &prof.LastLoginAt, &prof.TOTPEnabled,
		&hash, &locked, &totpSecret, &recoveryHashes)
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

	usedRecovery := false
	var remainingHashes []string
	if prof.TOTPEnabled {
		if strings.TrimSpace(mfaCode) == "" {
			return nil, ErrMFARequired
		}
		validTOTP := totpSecret != nil && auth.VerifyTOTP(*totpSecret, mfaCode, s.now().UTC())
		if !validTOTP {
			rem, recOK := auth.ConsumeRecoveryCode(mfaCode, recoveryHashes)
			if !recOK {
				s.recordLoginFailure(ctx, prof.ID, meta)
				return nil, ErrInvalidMFACode
			}
			remainingHashes = rem
			usedRecovery = true
		}
	}

	now := s.now().UTC()
	if usedRecovery {
		if _, err := s.db.Exec(ctx, `UPDATE platform_admins
			SET failed_login_count = 0, locked_until = NULL, last_login_at = $2, recovery_code_hashes = $3, updated_at = now()
			WHERE id = $1`, prof.ID, now, remainingHashes); err != nil {
			return nil, err
		}
	} else {
		if _, err := s.db.Exec(ctx, `UPDATE platform_admins
			SET failed_login_count = 0, locked_until = NULL, last_login_at = $2, updated_at = now()
			WHERE id = $1`, prof.ID, now); err != nil {
			return nil, err
		}
	}
	prof.LastLoginAt = &now

	tok, exp, err := s.tokens.Issue(auth.PlatformPrincipal{AdminID: prof.ID, Email: prof.Email}, now)
	if err != nil {
		return nil, err
	}
	_ = s.recordAudit(ctx, s.db, prof.ID, "admin.login", nil, "platform_admin", prof.ID,
		map[string]any{"mfa": prof.TOTPEnabled, "recovery_used": usedRecovery}, meta)
	return &AdminSession{AccessToken: tok, AccessExpires: exp, Admin: prof}, nil
}

func (s *Service) GetMFAStatus(ctx context.Context, adminID string) (*MFAStatus, error) {
	var st MFAStatus
	var hashes []string
	err := s.db.QueryRow(ctx, `SELECT totp_enabled, totp_enabled_at, recovery_code_hashes
		FROM platform_admins WHERE id = $1`, adminID).Scan(&st.Enabled, &st.EnabledAt, &hashes)
	if err != nil {
		return nil, err
	}
	st.RecoveryCodesRemain = len(hashes)
	return &st, nil
}

func (s *Service) SetupMFA(ctx context.Context, adminID string) (*MFASetup, error) {
	var email string
	var enabled bool
	if err := s.db.QueryRow(ctx, `SELECT email, totp_enabled FROM platform_admins WHERE id = $1`, adminID).
		Scan(&email, &enabled); err != nil {
		return nil, err
	}
	if enabled {
		return nil, ErrConflict
	}
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		return nil, err
	}
	if _, err := s.db.Exec(ctx, `UPDATE platform_admins SET totp_secret = $2, updated_at = now() WHERE id = $1`, adminID, secret); err != nil {
		return nil, err
	}
	return &MFASetup{
		Secret:     secret,
		OTPAuthURI: auth.BuildOTPAuthURI("Procura Platform", email, secret),
	}, nil
}

func (s *Service) EnableMFA(ctx context.Context, adminID, code string, meta Meta) (*MFAEnabledResult, error) {
	var secret *string
	var enabled bool
	if err := s.db.QueryRow(ctx, `SELECT totp_secret, totp_enabled FROM platform_admins WHERE id = $1`, adminID).
		Scan(&secret, &enabled); err != nil {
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
	if _, err := s.db.Exec(ctx, `UPDATE platform_admins
		SET totp_enabled = true, totp_enabled_at = now(), recovery_code_hashes = $2, updated_at = now()
		WHERE id = $1`, adminID, hashes); err != nil {
		return nil, err
	}
	_ = s.recordAudit(ctx, s.db, adminID, "admin.mfa_enabled", nil, "platform_admin", adminID, map[string]any{}, meta)
	return &MFAEnabledResult{Enabled: true, RecoveryCodes: plain}, nil
}

func (s *Service) DisableMFA(ctx context.Context, adminID, password, code string, meta Meta) error {
	var hash string
	var secret *string
	var enabled bool
	var hashes []string
	if err := s.db.QueryRow(ctx, `SELECT password_hash, totp_secret, totp_enabled, recovery_code_hashes
		FROM platform_admins WHERE id = $1`, adminID).Scan(&hash, &secret, &enabled, &hashes); err != nil {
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
	if _, err := s.db.Exec(ctx, `UPDATE platform_admins
		SET totp_enabled = false, totp_secret = NULL, totp_enabled_at = NULL, recovery_code_hashes = '{}', updated_at = now()
		WHERE id = $1`, adminID); err != nil {
		return err
	}
	_ = s.recordAudit(ctx, s.db, adminID, "admin.mfa_disabled", nil, "platform_admin", adminID, map[string]any{}, meta)
	return nil
}
