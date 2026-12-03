package subscription_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/procura/procura/backend/internal/testutil"
)

const migrations = "../../../migrations"

func errCode(m map[string]any) string {
	if e, ok := m["error"].(map[string]any); ok {
		if c, ok := e["code"].(string); ok {
			return c
		}
	}
	return ""
}

func TestSubscriptionLifecycleAndPermissions(t *testing.T) {
	e := testutil.New(t, migrations)
	owner := e.Register(t, "PT Langganan")
	req := e.Invite(t, owner, "requester")

	// GET /billing/plans tersedia untuk semua pengguna terautentikasi
	st, body, raw := e.Call(t, "GET", "/billing/plans", req.Token, nil)
	if st != http.StatusOK {
		t.Fatalf("list plans requester: %d %s", st, raw)
	}
	plans := body["plans"].([]any)
	if len(plans) != 3 {
		t.Fatalf("expected 3 plans, got %d", len(plans))
	}

	// GET /billing/subscription hanya untuk pemegang org.manage (OQ-03)
	st, _, _ = e.Call(t, "GET", "/billing/subscription", req.Token, nil)
	if st != http.StatusForbidden {
		t.Fatalf("requester should get 403 on /billing/subscription, got %d", st)
	}

	// Organisasi baru mulai di starter aktif (OQ-04) dengan 2 anggota aktif (owner + requester)
	st, sub, raw := e.Call(t, "GET", "/billing/subscription", owner.Token, nil)
	if st != http.StatusOK {
		t.Fatalf("get subscription: %d %s", st, raw)
	}
	if sub["plan_code"] != "starter" || sub["status"] != "active" {
		t.Fatalf("unexpected default sub: %v", sub)
	}
	usage := sub["usage"].(map[string]any)
	if int(usage["active_members"].(float64)) != 2 || int(usage["max_active_members"].(float64)) != 10 {
		t.Fatalf("unexpected usage: %v", usage)
	}

	// Cancel pada starter ditolak (409)
	st, body, _ = e.Call(t, "POST", "/billing/cancel", owner.Token, nil)
	if st != http.StatusConflict || errCode(body) != "invalid_state" {
		t.Fatalf("cancel starter: expected 409 invalid_state, got %d %v", st, body)
	}

	// Upgrade ke enterprise lewat self-service ditolak (422)
	st, body, _ = e.Call(t, "POST", "/billing/checkout", owner.Token, map[string]string{"plan_code": "enterprise"})
	if st != http.StatusUnprocessableEntity || errCode(body) != "invalid_input" {
		t.Fatalf("checkout enterprise: expected 422 invalid_input, got %d %v", st, body)
	}

	// Upgrade ke growth berhasil, membuat invoice lunas, dan mencatat audit log
	st, sub, raw = e.Call(t, "POST", "/billing/checkout", owner.Token, map[string]string{"plan_code": "growth"})
	if st != http.StatusOK {
		t.Fatalf("checkout growth: %d %s", st, raw)
	}
	if sub["plan_code"] != "growth" || sub["current_period_end"] == nil {
		t.Fatalf("expected growth with period end: %v", sub)
	}

	st, invPage, raw := e.Call(t, "GET", "/billing/invoices?limit=10", owner.Token, nil)
	if st != http.StatusOK {
		t.Fatalf("list invoices: %d %s", st, raw)
	}
	items := invPage["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected 1 invoice after upgrade, got %d", len(items))
	}
	inv0 := items[0].(map[string]any)
	if inv0["plan_code"] != "growth" || inv0["status"] != "paid" || int64(inv0["amount_idr"].(float64)) != 1490000 {
		t.Fatalf("unexpected invoice: %v", inv0)
	}

	// Jadwalkan pembatalan pada growth
	st, sub, raw = e.Call(t, "POST", "/billing/cancel", owner.Token, nil)
	if st != http.StatusOK || sub["cancel_at_period_end"] != true {
		t.Fatalf("cancel growth: %d %s", st, raw)
	}

	// Audit log mencatat plan_change & cancel_scheduled
	var auditCount int
	if err := e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs
		WHERE organization_id=$1 AND action IN ('subscription.plan_change', 'subscription.cancel_scheduled')`, owner.Org).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 2 {
		t.Fatalf("expected 2 subscription audit logs, got %d", auditCount)
	}
}

func TestMemberQuotaEnforcementAndSafeDowngrade(t *testing.T) {
	e := testutil.New(t, migrations)
	owner := e.Register(t, "PT Kuota")

	// Owner = 1 anggota aktif. Buat 8 undangan diterima + 1 undangan pending => total 10/10.
	for i := 0; i < 8; i++ {
		e.Invite(t, owner, "requester")
	}
	pendingEmail := testutil.Uniq("pending")
	st, _, raw := e.Call(t, "POST", "/invitations", owner.Token, map[string]string{"email": pendingEmail, "role": "requester"})
	if st != http.StatusCreated {
		t.Fatalf("9th invite (10/10): %d %s", st, raw)
	}

	// Undangan ke-10 (akan jadi 11/10) ditolak dengan 409 plan_limit_exceeded
	st, body, raw := e.Call(t, "POST", "/invitations", owner.Token, map[string]string{"email": testutil.Uniq("over"), "role": "requester"})
	if st != http.StatusConflict || errCode(body) != "plan_limit_exceeded" {
		t.Fatalf("expected 409 plan_limit_exceeded, got %d %s", st, raw)
	}

	// Menerima undangan pending yang sudah masuk hitungan 10/10 tetap berhasil (tidak dihitung ganda)
	st, _, raw = e.Call(t, "POST", "/invitations/accept", "", map[string]string{
		"token":     e.InvitationToken(t, pendingEmail),
		"password":  "password-panjang-1",
		"full_name": "Pending Accepted",
	})
	if st != http.StatusOK {
		t.Fatalf("accept existing pending at 10/10 should succeed: %d %s", st, raw)
	}

	// Upgrade ke growth -> bisa mengundang anggota ke-11
	st, _, raw = e.Call(t, "POST", "/billing/checkout", owner.Token, map[string]string{"plan_code": "growth"})
	if st != http.StatusOK {
		t.Fatalf("upgrade growth: %d %s", st, raw)
	}
	eleventh := e.Invite(t, owner, "requester")

	// Downgrade kembali ke starter (11 anggota aktif > batas 10):
	// data & login anggota ke-11 tetap aman, namun undangan baru ditolak 409 plan_limit_exceeded
	st, _, raw = e.Call(t, "POST", "/billing/checkout", owner.Token, map[string]string{"plan_code": "starter"})
	if st != http.StatusOK {
		t.Fatalf("downgrade starter: %d %s", st, raw)
	}
	st, _, raw = e.Call(t, "GET", "/me", eleventh.Token, nil)
	if st != http.StatusOK {
		t.Fatalf("11th member should remain able to access after downgrade: %d %s", st, raw)
	}
	st, body, raw = e.Call(t, "POST", "/invitations", owner.Token, map[string]string{"email": testutil.Uniq("afterdown"), "role": "requester"})
	if st != http.StatusConflict || errCode(body) != "plan_limit_exceeded" {
		t.Fatalf("expected 409 plan_limit_exceeded after downgrade, got %d %s", st, raw)
	}
}

func TestFeatureGatingStarterVsGrowthAndPastDue(t *testing.T) {
	e := testutil.New(t, migrations)
	owner := e.Register(t, "PT Fitur")
	mgr := e.Invite(t, owner, "dept_manager")
	req := e.Invite(t, owner, "requester")

	// Buat departemen
	st, dept, raw := e.Call(t, "POST", "/departments", owner.Token, map[string]any{"code": "IT", "name": "IT"})
	if st != http.StatusCreated {
		t.Fatalf("create dept: %d %s", st, raw)
	}
	deptID := dept["id"].(string)

	wfBody := map[string]any{
		"stages": []map[string]any{
			{"name": "Manajer", "approvers": []map[string]any{{"type": "membership", "membership_id": mgr.Membership}}},
		},
	}

	// 1. Workflow default tetap boleh pada starter (OQ-01)
	st, _, raw = e.Call(t, "PUT", "/workflows/default", owner.Token, wfBody)
	if st != http.StatusOK {
		t.Fatalf("default workflow on starter should succeed: %d %s", st, raw)
	}

	// 2. Workflow override departemen ditolak pada starter (403 plan_feature_unavailable)
	st, body, raw := e.Call(t, "PUT", "/workflows/departments/"+deptID, owner.Token, wfBody)
	if st != http.StatusForbidden || errCode(body) != "plan_feature_unavailable" {
		t.Fatalf("dept workflow override on starter: expected 403 plan_feature_unavailable, got %d %s", st, raw)
	}

	// 3. Custom RBAC (setRolePermissions & setOverride) ditolak pada starter
	st, _, raw = e.Call(t, "GET", "/roles", owner.Token, nil)
	if st != http.StatusOK {
		t.Fatalf("list roles: %d %s", st, raw)
	}
	st, body, raw = e.Call(t, "PUT", "/members/"+req.Membership+"/overrides/vendor.read", owner.Token, map[string]string{"effect": "grant"})
	if st != http.StatusForbidden || errCode(body) != "plan_feature_unavailable" {
		t.Fatalf("override on starter: expected 403 plan_feature_unavailable, got %d %s", st, raw)
	}

	// Upgrade ke growth -> workflow override & custom RBAC diizinkan
	st, _, raw = e.Call(t, "POST", "/billing/checkout", owner.Token, map[string]string{"plan_code": "growth"})
	if st != http.StatusOK {
		t.Fatalf("upgrade growth: %d %s", st, raw)
	}
	st, _, raw = e.Call(t, "PUT", "/workflows/departments/"+deptID, owner.Token, wfBody)
	if st != http.StatusOK {
		t.Fatalf("dept workflow override on growth: %d %s", st, raw)
	}
	st, _, raw = e.Call(t, "PUT", "/members/"+req.Membership+"/overrides/vendor.read", owner.Token, map[string]string{"effect": "grant"})
	if st != http.StatusNoContent {
		t.Fatalf("override on growth: %d %s", st, raw)
	}

	// Simulasi past_due melewati grace period -> otomatis jatuh ke hak starter (OQ-02)
	if _, err := e.Pool.Exec(context.Background(),
		`UPDATE organization_subscriptions SET status='past_due', grace_period_ends_at=now() - interval '1 hour' WHERE organization_id=$1`,
		owner.Org); err != nil {
		t.Fatal(err)
	}
	st, body, raw = e.Call(t, "PUT", "/workflows/departments/"+deptID, owner.Token, wfBody)
	if st != http.StatusForbidden || errCode(body) != "plan_feature_unavailable" {
		t.Fatalf("expired past_due should enforce starter limits, got %d %s", st, raw)
	}
}
