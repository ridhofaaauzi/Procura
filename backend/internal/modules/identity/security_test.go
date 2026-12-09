package identity_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/testutil"
)

func TestPasswordPolicyAndResetPasswordFlow(t *testing.T) {
	e := testutil.New(t, "../../../migrations")

	// 1. Password umum ditolak 422.
	st, _, _ := e.Call(t, "POST", "/auth/register", "", map[string]string{
		"email":             testutil.Uniq("weak"),
		"password":          "password123",
		"full_name":         "User Lemah",
		"organization_name": "PT Lemah",
	})
	if st != 422 {
		t.Fatalf("expected 422 for common password, got %d", st)
	}

	// 2. Register dengan password kuat.
	email := testutil.Uniq("reset")
	st, reg, raw := e.Call(t, "POST", "/auth/register", "", map[string]string{
		"email":             email,
		"password":          "KuatSekali!2026",
		"full_name":         "Pemilik Reset",
		"organization_name": "PT Reset Aman",
	})
	if st != 201 {
		t.Fatalf("register: %d %s", st, raw)
	}
	oldRefresh := reg["refresh_token"].(string)

	// 3. Forgot password untuk email tidak terdaftar tetap 200 (anti-enumerasi).
	st, _, _ = e.Call(t, "POST", "/auth/forgot-password", "", map[string]string{
		"email": "tidak-ada@example.com",
	})
	if st != 200 {
		t.Fatalf("expected 200 for unknown email, got %d", st)
	}

	// 4. Forgot password untuk email terdaftar -> token masuk ke outbox email.
	st, _, _ = e.Call(t, "POST", "/auth/forgot-password", "", map[string]string{"email": email})
	if st != 200 {
		t.Fatalf("forgot password: %d", st)
	}
	var body string
	if err := e.Pool.QueryRow(context.Background(),
		`SELECT body FROM outbound_emails WHERE to_email=$1 AND purpose='password_reset' ORDER BY created_at DESC LIMIT 1`,
		email).Scan(&body); err != nil {
		t.Fatalf("reset email not in outbox: %v", err)
	}
	var resetToken string
	for _, line := range strings.Split(body, "\n") {
		if tok, ok := strings.CutPrefix(line, "Token reset password: "); ok {
			resetToken = strings.TrimSpace(tok)
		}
	}
	if resetToken == "" {
		t.Fatalf("reset token missing in email: %q", body)
	}

	// 5. Reset password sukses -> password baru bekerja, token tidak bisa dipakai ulang, refresh token lama dicabut!
	st, _, raw = e.Call(t, "POST", "/auth/reset-password", "", map[string]string{
		"token":        resetToken,
		"new_password": "PasswordBaru!2026",
	})
	if st != 200 {
		t.Fatalf("reset password: %d %s", st, raw)
	}
	// Token bekas ditolak 401.
	st, _, _ = e.Call(t, "POST", "/auth/reset-password", "", map[string]string{
		"token":        resetToken,
		"new_password": "PasswordLain!2026",
	})
	if st != 401 {
		t.Fatalf("expected 401 reused reset token, got %d", st)
	}
	// Refresh token lama dicabut (401).
	st, _, _ = e.Call(t, "POST", "/auth/refresh", "", map[string]string{"refresh_token": oldRefresh})
	if st != 401 {
		t.Fatalf("expected 401 old refresh token after reset, got %d", st)
	}
	// Login dengan password baru berhasil.
	st, _, _ = e.Call(t, "POST", "/auth/login", "", map[string]string{
		"email":    email,
		"password": "PasswordBaru!2026",
	})
	if st != 200 {
		t.Fatalf("login with new password failed: %d", st)
	}
}

func TestTenantMFAAndActiveSessions(t *testing.T) {
	e := testutil.New(t, "../../../migrations")
	email := testutil.Uniq("mfa")
	st, reg, raw := e.Call(t, "POST", "/auth/register", "", map[string]string{
		"email":             email,
		"password":          "KuatSekali!2026",
		"full_name":         "Owner MFA",
		"organization_name": "PT MFA Aman",
	})
	if st != 201 {
		t.Fatalf("register: %d %s", st, raw)
	}
	tok := reg["access_token"].(string)

	// 1. Cek daftar sesi aktif & revoke-all.
	st, sessList, _ := e.Call(t, "GET", "/auth/sessions", tok, nil)
	if st != 200 || len(sessList["items"].([]any)) < 1 {
		t.Fatalf("list sessions: %d %+v", st, sessList)
	}

	// 2. Setup MFA & Enable dengan kode TOTP valid.
	st, setup, raw := e.Call(t, "POST", "/auth/mfa/setup", tok, nil)
	if st != 200 {
		t.Fatalf("mfa setup: %d %s", st, raw)
	}
	secret := setup["secret"].(string)
	code, err := auth.ComputeTOTP(secret, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	st, enabled, raw := e.Call(t, "POST", "/auth/mfa/enable", tok, map[string]string{"code": code})
	if st != 200 {
		t.Fatalf("mfa enable: %d %s", st, raw)
	}
	recoveryCodes := enabled["recovery_codes"].([]any)
	if len(recoveryCodes) != 8 {
		t.Fatalf("expected 8 recovery codes, got %d", len(recoveryCodes))
	}

	// 3. Login tanpa mfa_code -> 401 mfa_required.
	st, errBody, _ := e.Call(t, "POST", "/auth/login", "", map[string]string{
		"email":    email,
		"password": "KuatSekali!2026",
	})
	if st != 401 || errBody["error"].(map[string]any)["code"] != "mfa_required" {
		t.Fatalf("expected 401 mfa_required, got %d %+v", st, errBody)
	}

	// 4. Login dengan TOTP valid -> 200.
	st, _, raw = e.Call(t, "POST", "/auth/login", "", map[string]string{
		"email":    email,
		"password": "KuatSekali!2026",
		"mfa_code": code,
	})
	if st != 200 {
		t.Fatalf("login with totp: %d %s", st, raw)
	}

	// 5. Login dengan recovery code -> berhasil sekali, pemakaian ulang ditolak.
	rc := recoveryCodes[0].(string)
	st, _, raw = e.Call(t, "POST", "/auth/login", "", map[string]string{
		"email":    email,
		"password": "KuatSekali!2026",
		"mfa_code": rc,
	})
	if st != 200 {
		t.Fatalf("login with recovery code: %d %s", st, raw)
	}
	st, _, _ = e.Call(t, "POST", "/auth/login", "", map[string]string{
		"email":    email,
		"password": "KuatSekali!2026",
		"mfa_code": rc,
	})
	if st != 401 {
		t.Fatalf("expected 401 reused recovery code, got %d", st)
	}

	// 6. Disable MFA & revoke all sessions.
	st, _, raw = e.Call(t, "POST", "/auth/mfa/disable", tok, map[string]string{
		"password": "KuatSekali!2026",
		"code":     code,
	})
	if st != 200 {
		t.Fatalf("mfa disable: %d %s", st, raw)
	}
	st, _, raw = e.Call(t, "POST", "/auth/sessions/revoke-all", tok, nil)
	if st != 200 {
		t.Fatalf("revoke all sessions: %d %s", st, raw)
	}
}
