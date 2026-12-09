package platformadmin_test

import (
	"context"
	"testing"
	"time"

	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/testutil"
)

func TestPlatformAdminMFAFlow(t *testing.T) {
	e := testutil.New(t, "../../../migrations")
	email := testutil.Uniq("admin-mfa")
	if _, err := e.PlatformAdmin.CreateAdmin(context.Background(), email, "AdminStrong!2026", "Admin MFA"); err != nil {
		t.Fatalf("create admin: %v", err)
	}

	st, loginRes, raw := e.Call(t, "POST", "/admin/auth/login", "", map[string]string{
		"email":    email,
		"password": "AdminStrong!2026",
	})
	if st != 200 {
		t.Fatalf("admin login: %d %s", st, raw)
	}
	tok := loginRes["access_token"].(string)

	// Setup & enable MFA.
	st, setup, raw := e.Call(t, "POST", "/admin/mfa/setup", tok, nil)
	if st != 200 {
		t.Fatalf("admin mfa setup: %d %s", st, raw)
	}
	secret := setup["secret"].(string)
	code, err := auth.ComputeTOTP(secret, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	st, enabled, raw := e.Call(t, "POST", "/admin/mfa/enable", tok, map[string]string{"code": code})
	if st != 200 || len(enabled["recovery_codes"].([]any)) != 8 {
		t.Fatalf("admin mfa enable: %d %s", st, raw)
	}

	// Login tanpa mfa_code -> 401 mfa_required.
	st, errBody, _ := e.Call(t, "POST", "/admin/auth/login", "", map[string]string{
		"email":    email,
		"password": "AdminStrong!2026",
	})
	if st != 401 || errBody["error"].(map[string]any)["code"] != "mfa_required" {
		t.Fatalf("expected 401 mfa_required, got %d %+v", st, errBody)
	}

	// Login dengan TOTP -> 200.
	st, _, raw = e.Call(t, "POST", "/admin/auth/login", "", map[string]string{
		"email":    email,
		"password": "AdminStrong!2026",
		"mfa_code": code,
	})
	if st != 200 {
		t.Fatalf("admin login with totp: %d %s", st, raw)
	}

	// Disable MFA.
	st, _, raw = e.Call(t, "POST", "/admin/mfa/disable", tok, map[string]string{
		"password": "AdminStrong!2026",
		"code":     code,
	})
	if st != 200 {
		t.Fatalf("admin mfa disable: %d %s", st, raw)
	}
}
