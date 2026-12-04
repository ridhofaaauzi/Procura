package subscription_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/procura/procura/backend/internal/modules/subscription"
	"github.com/procura/procura/backend/internal/testutil"
)

func TestSecurityFailClosedWithoutGateway(t *testing.T) {
	e := testutil.New(t, migrations)
	// Simulasi mode staging/production tanpa payment gateway (VULN-01)
	e.Subscription.WithAllowInternalPaidUpgrade(false)

	owner := e.Register(t, "PT FailClosed")
	st, body, raw := e.Call(t, "POST", "/billing/checkout", owner.Token, map[string]string{"plan_code": "growth"})
	if st != http.StatusServiceUnavailable || errCode(body) != "billing_unavailable" {
		t.Fatalf("expected 503 billing_unavailable without gateway in prod mode, got %d %s", st, raw)
	}

	st, sub, raw := e.Call(t, "GET", "/billing/subscription", owner.Token, nil)
	if st != http.StatusOK || sub["plan_code"] != "starter" {
		t.Fatalf("org must remain on starter after rejected upgrade: %d %s", st, raw)
	}
}

func TestSecurityConcurrentCheckoutAndOutOfOrderWebhook(t *testing.T) {
	const serverKey = "SB-Mid-server-sec-test-key"

	snapMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			TransactionDetails struct {
				OrderID string `json:"order_id"`
			} `json:"transaction_details"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		time.Sleep(40 * time.Millisecond) // perlebar jendela race condition
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"token":        "tok-" + req.TransactionDetails.OrderID,
			"redirect_url": "https://app.sandbox.midtrans.com/snap/v2/vtweb/" + req.TransactionDetails.OrderID,
		})
	}))
	defer snapMock.Close()

	e := testutil.New(t, migrations)
	gw := subscription.NewMidtransGateway(serverKey, false)
	gw.BaseURL = snapMock.URL
	e.Subscription.WithGateway(gw, "https://app.procura.id")

	owner := e.Register(t, "PT Concurrent Checkout")

	// 1. Kirim 2 request checkout paralel -> hanya boleh ada 1 invoice 'open' di database (VULN-02)
	var wg sync.WaitGroup
	results := make([]map[string]any, 2)
	statuses := make([]int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			statuses[idx], results[idx], _ = e.Call(t, "POST", "/billing/checkout", owner.Token, map[string]string{"plan_code": "growth"})
		}(i)
	}
	wg.Wait()

	for i := 0; i < 2; i++ {
		if statuses[i] != http.StatusOK {
			t.Fatalf("concurrent checkout #%d failed: %d %v", i, statuses[i], results[i])
		}
	}
	inv0 := results[0]["invoice"].(map[string]any)["invoice_number"].(string)
	inv1 := results[1]["invoice"].(map[string]any)["invoice_number"].(string)
	if inv0 != inv1 {
		t.Fatalf("concurrent checkouts should return the same open invoice, got %s vs %s", inv0, inv1)
	}
	var openCount int
	if err := e.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM subscription_invoices WHERE organization_id=$1 AND status='open'`, owner.Org).Scan(&openCount); err != nil {
		t.Fatal(err)
	}
	if openCount != 1 {
		t.Fatalf("expected exactly 1 open invoice, got %d", openCount)
	}

	// 2. Bayar invoice utama -> paket aktif Growth
	settle := map[string]any{
		"order_id":           inv0,
		"status_code":        "200",
		"gross_amount":       "1490000.00",
		"currency":           "IDR",
		"signature_key":      subscription.MidtransSignature(inv0, "200", "1490000.00", serverKey),
		"transaction_id":     "tx-conc-settle-" + inv0,
		"transaction_status": "settlement",
	}
	if st, _, raw := e.Call(t, "POST", "/webhooks/billing/midtrans", "", settle); st != http.StatusOK {
		t.Fatalf("settle: %d %s", st, raw)
	}

	// 3. Simulasikan invoice lama (periode lebih lama dari current_period_end) yang expire ->
	// TIDAK boleh menandai pelanggan aktif sebagai past_due (VULN-02)
	staleOrder := "INV-STALE-" + inv0
	if _, err := e.Pool.Exec(context.Background(), `INSERT INTO subscription_invoices
		(organization_id, plan_code, invoice_number, amount_idr, currency, status, period_start, period_end, provider, provider_invoice_id)
		VALUES ($1, 'growth', $2, 1490000, 'IDR', 'open', now() - interval '2 days', now() + interval '20 days', 'midtrans', $2)`,
		owner.Org, staleOrder); err != nil {
		t.Fatal(err)
	}
	expireStale := map[string]any{
		"order_id":           staleOrder,
		"status_code":        "202",
		"gross_amount":       "1490000.00",
		"currency":           "IDR",
		"signature_key":      subscription.MidtransSignature(staleOrder, "202", "1490000.00", serverKey),
		"transaction_id":     "tx-stale-exp-" + inv0,
		"transaction_status": "expire",
	}
	if st, _, raw := e.Call(t, "POST", "/webhooks/billing/midtrans", "", expireStale); st != http.StatusOK {
		t.Fatalf("expire stale: %d %s", st, raw)
	}
	st, sub, raw := e.Call(t, "GET", "/billing/subscription", owner.Token, nil)
	if st != http.StatusOK || sub["status"] != "active" || sub["plan_code"] != "growth" {
		t.Fatalf("stale expired invoice must NOT mark active subscriber past_due: %d %s", st, raw)
	}
}

func TestSecurityExpiredEntitlementWithoutWorker(t *testing.T) {
	e := testutil.New(t, migrations)
	owner := e.Register(t, "PT Expired No Worker")
	req := e.Invite(t, owner, "requester")
	e.UpgradeToGrowth(t, owner)

	// Kasus A: cancel_at_period_end=true dan current_period_end sudah lewat (tanpa menjalankan worker!)
	if _, err := e.Pool.Exec(context.Background(),
		`UPDATE organization_subscriptions SET cancel_at_period_end=true, current_period_end=now() - interval '5 minutes' WHERE organization_id=$1`,
		owner.Org); err != nil {
		t.Fatal(err)
	}
	st, body, raw := e.Call(t, "PUT", "/members/"+req.Membership+"/overrides/vendor.read", owner.Token, map[string]string{"effect": "grant"})
	if st != http.StatusForbidden || errCode(body) != "plan_feature_unavailable" {
		t.Fatalf("expired cancelled growth must be blocked immediately without worker: %d %s", st, raw)
	}

	// Kasus B: status trialing dengan trial_ends_at sudah lewat
	if _, err := e.Pool.Exec(context.Background(),
		`UPDATE organization_subscriptions SET status='trialing', cancel_at_period_end=false, current_period_end=now() + interval '10 days', trial_ends_at=now() - interval '1 minute' WHERE organization_id=$1`,
		owner.Org); err != nil {
		t.Fatal(err)
	}
	st, body, raw = e.Call(t, "PUT", "/members/"+req.Membership+"/overrides/vendor.read", owner.Token, map[string]string{"effect": "grant"})
	if st != http.StatusForbidden || errCode(body) != "plan_feature_unavailable" {
		t.Fatalf("expired trial must be blocked immediately without worker: %d %s", st, raw)
	}
}

func TestSecurityRefundChargebackCurrencyAndSanitization(t *testing.T) {
	const serverKey = "SB-Mid-server-refund-key"

	snapMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			TransactionDetails struct {
				OrderID string `json:"order_id"`
			} `json:"transaction_details"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"token":        "tok-ref",
			"redirect_url": "https://app.sandbox.midtrans.com/snap/v2/vtweb/" + req.TransactionDetails.OrderID,
		})
	}))
	defer snapMock.Close()

	e := testutil.New(t, migrations)
	gw := subscription.NewMidtransGateway(serverKey, false)
	gw.BaseURL = snapMock.URL
	e.Subscription.WithGateway(gw, "https://app.procura.id")

	owner := e.Register(t, "PT Refund")
	st, res, raw := e.Call(t, "POST", "/billing/checkout", owner.Token, map[string]string{"plan_code": "growth"})
	if st != http.StatusOK {
		t.Fatalf("checkout: %d %s", st, raw)
	}
	orderID := res["invoice"].(map[string]any)["invoice_number"].(string)

	// 1. Mata uang non-IDR ditolak 422 currency_mismatch (VULN-04)
	usdPayload := map[string]any{
		"order_id":           orderID,
		"status_code":        "200",
		"gross_amount":       "1490000.00",
		"currency":           "USD",
		"signature_key":      subscription.MidtransSignature(orderID, "200", "1490000.00", serverKey),
		"transaction_id":     "tx-usd-" + orderID,
		"transaction_status": "settlement",
	}
	st, body, raw := e.Call(t, "POST", "/webhooks/billing/midtrans", "", usdPayload)
	if st != http.StatusUnprocessableEntity || errCode(body) != "currency_mismatch" {
		t.Fatalf("expected 422 currency_mismatch, got %d %s", st, raw)
	}

	// 2. Settlement IDR berhasil + payload di DB tidak menyimpan signature_key (HARD-02)
	settle := map[string]any{
		"order_id":           orderID,
		"status_code":        "200",
		"gross_amount":       "1490000.00",
		"currency":           "IDR",
		"signature_key":      subscription.MidtransSignature(orderID, "200", "1490000.00", serverKey),
		"transaction_id":     "tx-ok-" + orderID,
		"transaction_status": "settlement",
	}
	if st, _, raw := e.Call(t, "POST", "/webhooks/billing/midtrans", "", settle); st != http.StatusOK {
		t.Fatalf("settle: %d %s", st, raw)
	}
	var savedPayload string
	if err := e.Pool.QueryRow(context.Background(),
		`SELECT payload::text FROM billing_webhook_events WHERE provider='midtrans' AND event_id=$1`,
		"tx-ok-"+orderID+":settlement:").Scan(&savedPayload); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(savedPayload, "signature_key") {
		t.Fatalf("stored webhook payload should not contain signature_key: %s", savedPayload)
	}

	// 3. Chargeback -> invoice menjadi void, paket turun ke starter, audit log & notifikasi tercatat (VULN-04)
	cb := map[string]any{
		"order_id":           orderID,
		"status_code":        "200",
		"gross_amount":       "1490000.00",
		"currency":           "IDR",
		"signature_key":      subscription.MidtransSignature(orderID, "200", "1490000.00", serverKey),
		"transaction_id":     "tx-cb-" + orderID,
		"transaction_status": "chargeback",
	}
	if st, _, raw := e.Call(t, "POST", "/webhooks/billing/midtrans", "", cb); st != http.StatusOK {
		t.Fatalf("chargeback webhook: %d %s", st, raw)
	}
	st, sub, raw := e.Call(t, "GET", "/billing/subscription", owner.Token, nil)
	if st != http.StatusOK || sub["plan_code"] != "starter" || sub["status"] != "active" {
		t.Fatalf("expected downgrade to starter after chargeback: %d %s", st, raw)
	}
	var invStatus string
	if err := e.Pool.QueryRow(context.Background(),
		`SELECT status FROM subscription_invoices WHERE invoice_number=$1`, orderID).Scan(&invStatus); err != nil {
		t.Fatal(err)
	}
	if invStatus != "void" {
		t.Fatalf("expected invoice status void after chargeback, got %s", invStatus)
	}
}

func TestSecurityTenantIsolationAndMassAssignment(t *testing.T) {
	e := testutil.New(t, migrations)
	ownerA := e.Register(t, "PT Isolasi A")
	ownerB := e.Register(t, "PT Isolasi B")
	empA := e.Invite(t, ownerA, "requester")

	// Employee tanpa org.manage ditolak pada semua endpoint mutasi & baca billing
	for _, tc := range []struct{ method, path string }{
		{"GET", "/billing/subscription"},
		{"POST", "/billing/checkout"},
		{"POST", "/billing/cancel"},
		{"GET", "/billing/invoices"},
	} {
		st, _, _ := e.Call(t, tc.method, tc.path, empA.Token, map[string]any{"plan_code": "growth"})
		if st != http.StatusForbidden {
			t.Fatalf("employee %s %s expected 403, got %d", tc.method, tc.path, st)
		}
	}

	// Owner A mencoba mass assignment (organization_id milik B, price_idr: 0, status: active)
	st, res, raw := e.Call(t, "POST", "/billing/checkout", ownerA.Token, map[string]any{
		"plan_code":       "growth",
		"organization_id": ownerB.Org,
		"price_idr":       0,
		"status":          "active",
	})
	if st != http.StatusOK {
		t.Fatalf("checkout A: %d %s", st, raw)
	}
	subA := res["subscription"].(map[string]any)
	if subA["organization_id"] != ownerA.Org || int64(subA["price_idr"].(float64)) != 1490000 {
		t.Fatalf("mass assignment must be ignored: %v", subA)
	}

	// Org B tetap di starter dan tidak melihat invoice Org A
	st, subB, raw := e.Call(t, "GET", "/billing/subscription", ownerB.Token, nil)
	if st != http.StatusOK || subB["plan_code"] != "starter" || subB["organization_id"] != ownerB.Org {
		t.Fatalf("Org B must remain isolated on starter: %d %s", st, raw)
	}
	st, invB, raw := e.Call(t, "GET", "/billing/invoices", ownerB.Token, nil)
	if st != http.StatusOK || len(invB["items"].([]any)) != 0 {
		t.Fatalf("Org B must not see Org A invoices: %d %s", st, raw)
	}
}
