package platformadmin_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/procura/procura/backend/internal/testutil"
)

const migrations = "../../../migrations"

func TestPlatformAdminAuthIsolationAndOperations(t *testing.T) {
	e := testutil.New(t, migrations)

	// Buat 1 organisasi tenant
	tenantOwner := e.Register(t, "PT Tenant Enterprise")

	// 1. Token tenant (bahkan Owner) TIDAK BOLEH mengakses /api/v1/admin/*
	if st, _, _ := e.Call(t, "GET", "/admin/overview", tenantOwner.Token, nil); st != http.StatusUnauthorized {
		t.Fatalf("tenant token must be rejected on /admin/overview, got %d", st)
	}

	// 2. Buat akun platform admin & login
	adminEmail := testutil.Uniq("superadmin")
	if _, err := e.PlatformAdmin.CreateAdmin(context.Background(), adminEmail, "super-admin-password-123", "Super Admin"); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	st, sess, raw := e.Call(t, "POST", "/admin/auth/login", "", map[string]string{
		"email":    adminEmail,
		"password": "super-admin-password-123",
	})
	if st != http.StatusOK {
		t.Fatalf("admin login: %d %s", st, raw)
	}
	adminTok := sess["access_token"].(string)

	// 3. Token platform admin TIDAK BOLEH mengakses endpoint tenant (/me)
	if st, _, _ := e.Call(t, "GET", "/me", adminTok, nil); st != http.StatusUnauthorized {
		t.Fatalf("platform admin token must be rejected on tenant /me, got %d", st)
	}

	// 4. Overview & list organizations
	st, ov, raw := e.Call(t, "GET", "/admin/overview", adminTok, nil)
	if st != http.StatusOK || int(ov["total_organizations"].(float64)) < 1 {
		t.Fatalf("overview: %d %s", st, raw)
	}
	st, orgs, raw := e.Call(t, "GET", "/admin/organizations?q=PT+Tenant+Enterprise", adminTok, nil)
	if st != http.StatusOK || len(orgs["items"].([]any)) < 1 {
		t.Fatalf("list orgs: %d %s", st, raw)
	}

	// 5. Override paket organisasi menjadi Enterprise (365 hari)
	st, updated, raw := e.Call(t, "PUT", "/admin/organizations/"+tenantOwner.Org+"/subscription", adminTok, map[string]any{
		"plan_code":   "enterprise",
		"status":      "active",
		"period_days": 365,
		"note":        "Kontrak tahunan Enterprise",
	})
	if st != http.StatusOK || updated["plan_code"] != "enterprise" {
		t.Fatalf("override enterprise: %d %s", st, raw)
	}

	// Verifikasi di sisi tenant bahwa paket kini Enterprise tanpa batas anggota
	st, sub, raw := e.Call(t, "GET", "/billing/subscription", tenantOwner.Token, nil)
	if st != http.StatusOK || sub["plan_code"] != "enterprise" {
		t.Fatalf("tenant subscription should reflect enterprise: %d %s", st, raw)
	}

	// 6. Suspend organisasi -> token tenant langsung ditolak 401
	st, susp, raw := e.Call(t, "PATCH", "/admin/organizations/"+tenantOwner.Org+"/status", adminTok, map[string]string{
		"status": "suspended",
		"reason": "Pelanggaran kebijakan uji",
	})
	if st != http.StatusOK || susp["status"] != "suspended" {
		t.Fatalf("suspend org: %d %s", st, raw)
	}
	if st, _, _ := e.Call(t, "GET", "/me", tenantOwner.Token, nil); st != http.StatusUnauthorized {
		t.Fatalf("suspended tenant must be rejected with 401, got %d", st)
	}

	// Aktifkan kembali -> tenant bisa akses lagi
	st, act, raw := e.Call(t, "PATCH", "/admin/organizations/"+tenantOwner.Org+"/status", adminTok, map[string]string{
		"status": "active",
		"reason": "Masalah selesai",
	})
	if st != http.StatusOK || act["status"] != "active" {
		t.Fatalf("reactivate org: %d %s", st, raw)
	}
	if st, _, _ := e.Call(t, "GET", "/me", tenantOwner.Token, nil); st != http.StatusOK {
		t.Fatalf("reactivated tenant should access /me, got %d", st)
	}

	// 7. Audit log platform admin mencatat login, plan override, suspend, & reactivate
	st, logs, raw := e.Call(t, "GET", "/admin/audit-logs?limit=20", adminTok, nil)
	if st != http.StatusOK || len(logs["items"].([]any)) < 4 {
		t.Fatalf("expected at least 4 platform admin audit logs: %d %s", st, raw)
	}
}
