package subscription_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/procura/procura/backend/internal/modules/subscription"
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

	// GET /billing/entitlements tersedia untuk anggota terautentikasi (tanpa data harga/tagihan)
	st, ent, raw := e.Call(t, "GET", "/billing/entitlements", req.Token, nil)
	if st != http.StatusOK || ent["plan_code"] != "starter" {
		t.Fatalf("requester entitlements: %d %s", st, raw)
	}
	if _, hasPrice := ent["price_idr"]; hasPrice {
		t.Fatalf("entitlements should not expose billing pricing: %v", ent)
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

	// Upgrade ke growth berhasil (mode internal tanpa gateway), membuat invoice lunas, dan mencatat audit log
	st, checkoutRes, raw := e.Call(t, "POST", "/billing/checkout", owner.Token, map[string]string{"plan_code": "growth"})
	if st != http.StatusOK {
		t.Fatalf("checkout growth: %d %s", st, raw)
	}
	sub = checkoutRes["subscription"].(map[string]any)
	if checkoutRes["mode"] != "internal" || sub["plan_code"] != "growth" || sub["current_period_end"] == nil {
		t.Fatalf("expected internal growth with period end: %v", checkoutRes)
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

func TestMidtransCheckoutAndWebhookFlow(t *testing.T) {
	const serverKey = "SB-Mid-server-test-secret-key-123"

	// Mock Midtrans Snap server
	var lastOrderID string
	snapMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/snap/v1/transactions" || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		user, _, ok := r.BasicAuth()
		if !ok || user != serverKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req struct {
			TransactionDetails struct {
				OrderID     string `json:"order_id"`
				GrossAmount int64  `json:"gross_amount"`
			} `json:"transaction_details"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		lastOrderID = req.TransactionDetails.OrderID
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"token":        "snap-token-abc",
			"redirect_url": "https://app.sandbox.midtrans.com/snap/v2/vtweb/" + lastOrderID,
		})
	}))
	defer snapMock.Close()

	e := testutil.New(t, migrations)
	gw := subscription.NewMidtransGateway(serverKey, false)
	gw.BaseURL = snapMock.URL
	e.Subscription.WithGateway(gw, "https://app.procura.id")

	owner := e.Register(t, "PT Midtrans")

	// 1. Checkout Growth via Midtrans -> membuat invoice 'open' + payment_url, paket masih 'starter'
	st, res, raw := e.Call(t, "POST", "/billing/checkout", owner.Token, map[string]string{"plan_code": "growth"})
	if st != http.StatusOK {
		t.Fatalf("checkout midtrans: %d %s", st, raw)
	}
	if res["mode"] != "midtrans" || res["payment_url"] == "" {
		t.Fatalf("expected midtrans mode with payment_url: %v", res)
	}
	sub := res["subscription"].(map[string]any)
	inv := res["invoice"].(map[string]any)
	if sub["plan_code"] != "starter" {
		t.Fatalf("plan should remain starter before webhook settlement, got %v", sub["plan_code"])
	}
	if inv["status"] != "open" || inv["invoice_number"] != lastOrderID {
		t.Fatalf("unexpected open invoice: %v", inv)
	}

	// 2. Provider tidak dikenal -> 404
	st, body, _ := e.Call(t, "POST", "/webhooks/billing/unknown", "", map[string]any{"order_id": lastOrderID})
	if st != http.StatusNotFound || errCode(body) != "unknown_provider" {
		t.Fatalf("expected 404 unknown_provider, got %d %v", st, body)
	}

	// 3. Signature tidak valid -> 401
	badPayload := map[string]any{
		"order_id":           lastOrderID,
		"status_code":        "200",
		"gross_amount":       "1490000.00",
		"signature_key":      "invalid-signature",
		"transaction_id":     "tx-1",
		"transaction_status": "settlement",
	}
	st, body, _ = e.Call(t, "POST", "/webhooks/billing/midtrans", "", badPayload)
	if st != http.StatusUnauthorized || errCode(body) != "invalid_signature" {
		t.Fatalf("expected 401 invalid_signature, got %d %v", st, body)
	}

	// 4. Nominal tidak sesuai (valid signature, nominal salah) -> 422 amount_mismatch
	wrongAmtPayload := map[string]any{
		"order_id":           lastOrderID,
		"status_code":        "200",
		"gross_amount":       "1000.00",
		"signature_key":      subscription.MidtransSignature(lastOrderID, "200", "1000.00", serverKey),
		"transaction_id":     "tx-wrong",
		"transaction_status": "settlement",
	}
	st, body, _ = e.Call(t, "POST", "/webhooks/billing/midtrans", "", wrongAmtPayload)
	if st != http.StatusUnprocessableEntity || errCode(body) != "amount_mismatch" {
		t.Fatalf("expected 422 amount_mismatch, got %d %v", st, body)
	}

	// 5. Webhook settlement valid -> invoice paid, paket aktif menjadi growth
	okPayload := map[string]any{
		"order_id":           lastOrderID,
		"status_code":        "200",
		"gross_amount":       "1490000.00",
		"signature_key":      subscription.MidtransSignature(lastOrderID, "200", "1490000.00", serverKey),
		"transaction_id":     "tx-settle-" + lastOrderID,
		"transaction_status": "settlement",
	}
	st, whRes, raw := e.Call(t, "POST", "/webhooks/billing/midtrans", "", okPayload)
	if st != http.StatusOK || whRes["processed"] != true || whRes["already_processed"] != false {
		t.Fatalf("settlement webhook: %d %s", st, raw)
	}

	st, sub, raw = e.Call(t, "GET", "/billing/subscription", owner.Token, nil)
	if st != http.StatusOK || sub["plan_code"] != "growth" || sub["status"] != "active" {
		t.Fatalf("expected active growth after settlement: %d %s", st, raw)
	}

	// 6. Replay webhook identik -> idempoten (already_processed: true), audit log tidak bertambah
	var auditBefore int
	if err := e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE organization_id=$1`, owner.Org).Scan(&auditBefore); err != nil {
		t.Fatal(err)
	}
	st, whDup, raw := e.Call(t, "POST", "/webhooks/billing/midtrans", "", okPayload)
	if st != http.StatusOK || whDup["already_processed"] != true || whDup["processed"] != false {
		t.Fatalf("duplicate webhook should be idempotent: %d %s", st, raw)
	}
	var auditAfter int
	if err := e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE organization_id=$1`, owner.Org).Scan(&auditAfter); err != nil {
		t.Fatal(err)
	}
	if auditAfter != auditBefore {
		t.Fatalf("duplicate webhook should not write new audit logs: before=%d after=%d", auditBefore, auditAfter)
	}

	// 7. Webhook gagal (expire) pada tagihan perpanjangan periode berikutnya saat sudah Growth -> invoice failed & status past_due + grace period 7 hari
	renewalOrder := "INV-REN-" + lastOrderID
	if _, err := e.Pool.Exec(context.Background(), `INSERT INTO subscription_invoices
		(organization_id, plan_code, invoice_number, amount_idr, currency, status, period_start, period_end, provider, provider_invoice_id)
		VALUES ($1, 'growth', $2, 1490000, 'IDR', 'open', now() + interval '1 month', now() + interval '2 months', 'midtrans', $2)`,
		owner.Org, renewalOrder); err != nil {
		t.Fatal(err)
	}
	failPayload := map[string]any{
		"order_id":           renewalOrder,
		"status_code":        "202",
		"gross_amount":       "1490000.00",
		"signature_key":      subscription.MidtransSignature(renewalOrder, "202", "1490000.00", serverKey),
		"transaction_id":     "tx-expire-" + lastOrderID,
		"transaction_status": "expire",
	}
	st, _, raw = e.Call(t, "POST", "/webhooks/billing/midtrans", "", failPayload)
	if st != http.StatusOK {
		t.Fatalf("expire webhook: %d %s", st, raw)
	}
	st, sub, raw = e.Call(t, "GET", "/billing/subscription", owner.Token, nil)
	if st != http.StatusOK || sub["status"] != "past_due" || sub["grace_period_ends_at"] == nil {
		t.Fatalf("expected past_due with grace period after failed renewal: %d %s", st, raw)
	}

	// Pastikan notifikasi invoice_paid & past_due tercatat untuk owner (pemegang org.manage)
	var notifPaid, notifPastDue int
	if err := e.Pool.QueryRow(context.Background(), `SELECT
		count(*) FILTER (WHERE type = 'subscription.invoice_paid'),
		count(*) FILTER (WHERE type = 'subscription.past_due')
		FROM notifications WHERE organization_id=$1 AND recipient_membership_id=$2`,
		owner.Org, owner.Membership).Scan(&notifPaid, &notifPastDue); err != nil {
		t.Fatal(err)
	}
	if notifPaid != 1 || notifPastDue != 1 {
		t.Fatalf("expected 1 invoice_paid and 1 past_due notification, got paid=%d past_due=%d", notifPaid, notifPastDue)
	}
}

func TestBillingCycleWorkerAndNotifications(t *testing.T) {
	e := testutil.New(t, migrations)
	w := subscription.NewWorker(e.Subscription, subscription.WorkerConfig{BatchSize: 20}, nil)

	// Org A: past_due dengan grace period sudah habis -> turun otomatis ke Starter (OQ-02)
	ownerA := e.Register(t, "PT Grace Habis")
	reqA := e.Invite(t, ownerA, "requester")
	e.UpgradeToGrowth(t, ownerA)
	if _, err := e.Pool.Exec(context.Background(),
		`UPDATE organization_subscriptions SET status='past_due', grace_period_ends_at=now() - interval '1 hour' WHERE organization_id=$1`,
		ownerA.Org); err != nil {
		t.Fatal(err)
	}

	// Org B: active Growth dengan cancel_at_period_end=true dan periode habis -> turun ke Starter
	ownerB := e.Register(t, "PT Batal Periode")
	e.UpgradeToGrowth(t, ownerB)
	if _, err := e.Pool.Exec(context.Background(),
		`UPDATE organization_subscriptions SET cancel_at_period_end=true, current_period_end=now() - interval '1 hour' WHERE organization_id=$1`,
		ownerB.Org); err != nil {
		t.Fatal(err)
	}

	// Org C: active Growth tanpa cancel_at_period_end dan periode habis -> masuk past_due (grace 7 hari)
	ownerC := e.Register(t, "PT Periode Habis")
	e.UpgradeToGrowth(t, ownerC)
	if _, err := e.Pool.Exec(context.Background(),
		`UPDATE organization_subscriptions SET cancel_at_period_end=false, current_period_end=now() - interval '1 hour' WHERE organization_id=$1`,
		ownerC.Org); err != nil {
		t.Fatal(err)
	}

	// Org D: active Growth akan habis dalam 2 hari -> kirim pengingat expiring_soon (tepat 1 kali)
	ownerD := e.Register(t, "PT Segera Habis")
	e.UpgradeToGrowth(t, ownerD)
	if _, err := e.Pool.Exec(context.Background(),
		`UPDATE organization_subscriptions SET current_period_end=now() + interval '48 hours' WHERE organization_id=$1`,
		ownerD.Org); err != nil {
		t.Fatal(err)
	}

	// Jalankan worker siklus pertama
	sum, err := w.ProcessOnce(context.Background())
	if err != nil {
		t.Fatalf("ProcessOnce #1: %v", err)
	}
	if sum.DowngradedAfterGrace < 1 || sum.DowngradedAfterCancel < 1 || sum.MarkedPastDue < 1 || sum.ExpiringRemindersCreated < 1 {
		t.Fatalf("unexpected worker summary: %+v", sum)
	}

	// Verifikasi Org A turun ke Starter, owner menerima notifikasi downgraded, requester tidak menerima
	st, subA, raw := e.Call(t, "GET", "/billing/subscription", ownerA.Token, nil)
	if st != http.StatusOK || subA["plan_code"] != "starter" || subA["status"] != "active" {
		t.Fatalf("Org A should downgrade to starter: %d %s", st, raw)
	}
	var ownerANotif, reqANotif int
	_ = e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM notifications WHERE organization_id=$1 AND recipient_membership_id=$2 AND type='subscription.downgraded'`, ownerA.Org, ownerA.Membership).Scan(&ownerANotif)
	_ = e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM notifications WHERE organization_id=$1 AND recipient_membership_id=$2 AND type='subscription.downgraded'`, ownerA.Org, reqA.Membership).Scan(&reqANotif)
	if ownerANotif != 1 || reqANotif != 0 {
		t.Fatalf("only org.manage should receive downgrade notif: owner=%d req=%d", ownerANotif, reqANotif)
	}

	// Verifikasi Org B turun ke Starter
	st, subB, raw := e.Call(t, "GET", "/billing/subscription", ownerB.Token, nil)
	if st != http.StatusOK || subB["plan_code"] != "starter" || subB["status"] != "active" {
		t.Fatalf("Org B should downgrade to starter: %d %s", st, raw)
	}

	// Verifikasi Org C masuk past_due dengan grace period + notifikasi
	st, subC, raw := e.Call(t, "GET", "/billing/subscription", ownerC.Token, nil)
	if st != http.StatusOK || subC["plan_code"] != "growth" || subC["status"] != "past_due" || subC["grace_period_ends_at"] == nil {
		t.Fatalf("Org C should enter past_due: %d %s", st, raw)
	}

	// Verifikasi Org D menerima pengingat tepat 1 kali + outbox email (karena paket Growth), dan siklus ke-2 tidak menduplikasi
	var remBefore, emailBefore int
	_ = e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM notifications WHERE organization_id=$1 AND type='subscription.expiring_soon'`, ownerD.Org).Scan(&remBefore)
	_ = e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM notification_deliveries nd JOIN notifications n ON n.id=nd.notification_id WHERE n.organization_id=$1 AND n.type='subscription.expiring_soon' AND nd.channel='email'`, ownerD.Org).Scan(&emailBefore)
	if remBefore != 1 || emailBefore != 1 {
		t.Fatalf("Org D should get 1 expiring_soon notif + 1 email delivery, got notif=%d email=%d", remBefore, emailBefore)
	}

	// Jalankan siklus ke-2: tidak boleh ada pengingat ganda untuk Org D
	if _, err := w.ProcessOnce(context.Background()); err != nil {
		t.Fatalf("ProcessOnce #2: %v", err)
	}
	var remAfter int
	_ = e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM notifications WHERE organization_id=$1 AND type='subscription.expiring_soon'`, ownerD.Org).Scan(&remAfter)
	if remAfter != 1 {
		t.Fatalf("expiring_soon should be deduplicated per period, got %d", remAfter)
	}
}
