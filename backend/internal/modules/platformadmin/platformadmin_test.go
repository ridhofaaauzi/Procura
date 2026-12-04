package platformadmin_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/procura/procura/backend/internal/modules/subscription"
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

func TestPlatformAdminReconcileMidtransInvoice(t *testing.T) {
	const serverKey = "SB-Mid-server-reconcile-key"

	var lastOrderID string
	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _, ok := r.BasicAuth()
		if !ok || user != serverKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && r.URL.Path == "/snap/v1/transactions" {
			var req struct {
				TransactionDetails struct {
					OrderID string `json:"order_id"`
				} `json:"transaction_details"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			lastOrderID = req.TransactionDetails.OrderID
			_ = json.NewEncoder(w).Encode(map[string]string{
				"token":        "tok-rec",
				"redirect_url": "https://app.sandbox.midtrans.com/snap/v2/vtweb/" + lastOrderID,
			})
			return
		}
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v2/") && strings.HasSuffix(r.URL.Path, "/status") {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"order_id":           lastOrderID,
				"status_code":        "200",
				"gross_amount":       "1490000.00",
				"currency":           "IDR",
				"transaction_id":     "tx-rec-" + lastOrderID,
				"transaction_status": "settlement",
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockSrv.Close()

	e := testutil.New(t, migrations)
	gw := subscription.NewMidtransGateway(serverKey, false)
	gw.BaseURL = mockSrv.URL
	gw.StatusBaseURL = mockSrv.URL
	e.Subscription.WithGateway(gw, "https://app.procura.id")

	// Tenant membuat checkout Growth (webhook tidak datang -> invoice tetap 'open')
	owner := e.Register(t, "PT Rekonsiliasi")
	st, checkoutRes, raw := e.Call(t, "POST", "/billing/checkout", owner.Token, map[string]string{"plan_code": "growth"})
	if st != http.StatusOK {
		t.Fatalf("checkout: %d %s", st, raw)
	}
	invID := checkoutRes["invoice"].(map[string]any)["id"].(string)

	// Superadmin login & memanggil rekonsiliasi manual -> invoice menjadi paid & paket aktif Growth
	adminEmail := testutil.Uniq("recadmin")
	if _, err := e.PlatformAdmin.CreateAdmin(context.Background(), adminEmail, "super-admin-password-123", "Reconcile Admin"); err != nil {
		t.Fatal(err)
	}
	st, sess, raw := e.Call(t, "POST", "/admin/auth/login", "", map[string]string{"email": adminEmail, "password": "super-admin-password-123"})
	if st != http.StatusOK {
		t.Fatalf("admin login: %d %s", st, raw)
	}
	adminTok := sess["access_token"].(string)

	st, rec, raw := e.Call(t, "POST", "/admin/invoices/"+invID+"/reconcile", adminTok, nil)
	if st != http.StatusOK || rec["previous_status"] != "open" || rec["current_status"] != "paid" || rec["gateway_status"] != "settlement" {
		t.Fatalf("reconcile: %d %s", st, raw)
	}

	// Paket tenant sekarang Growth aktif
	st, sub, raw := e.Call(t, "GET", "/billing/subscription", owner.Token, nil)
	if st != http.StatusOK || sub["plan_code"] != "growth" || sub["status"] != "active" {
		t.Fatalf("tenant should be active growth after reconcile: %d %s", st, raw)
	}
}
