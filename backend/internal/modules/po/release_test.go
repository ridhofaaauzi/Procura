package po_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/procura/procura/backend/internal/testutil"
)

// ---------- TBD-03 / TBD-04 (diputuskan 1 Des 2026) ----------

func (w *world) cancelPR(t *testing.T, pr string) (int, map[string]any) {
	t.Helper()
	st, m, _ := w.e.Call(t, "POST", "/purchase-requests/"+pr+"/cancel", w.req.Token, map[string]string{"reason": "tidak jadi"})
	return st, m
}

func (w *world) ledgerCount(t *testing.T, typ string) int {
	t.Helper()
	var n int
	if err := w.e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM budget_transactions WHERE budget_id=$1 AND type=$2`, w.budgetID, typ).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCancelApprovedPRWithoutIssuedPO(t *testing.T) {
	w := newWorld(t, "PO CancelPR Org")
	pr, ids := w.pr(t, true)
	v := w.vendor(t, "V1")
	draft := w.createPO(t, pr, v, line(ids[0], 4, 90))["id"].(string)
	if r, _, _ := w.budget(t); r != "2000.00" {
		t.Fatalf("reservation sebelum batal: %s", r)
	}

	st, m := w.cancelPR(t, pr)
	if st != 200 || m["status"] != "cancelled" {
		t.Fatalf("cancel PR approved: %d %v", st, m)
	}
	// reservation dilepas penuh; PO draft ikut batal dengan alasan dan jejak audit
	if r, u, a := w.budget(t); r != "0.00" || u != "0.00" || a != "10000.00" {
		t.Fatalf("budget setelah batal: reserved=%s used=%s available=%s", r, u, a)
	}
	_, po, _ := w.e.Call(t, "GET", "/purchase-orders/"+draft, w.proc.Token, nil)
	if po["status"] != "cancelled" || po["cancelled_at"] == nil || po["cancel_reason"] != "PR dibatalkan oleh pemohon" {
		t.Fatalf("PO draft harus ikut batal: %v", po)
	}
	var viaPR int
	if err := w.e.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_logs WHERE entity_type='purchase_order' AND entity_id=$1 AND action='po.cancel' AND metadata->>'via'='pr_cancel'`,
		draft).Scan(&viaPR); err != nil || viaPR != 1 {
		t.Fatalf("audit po.cancel via pr_cancel: %d %v", viaPR, err)
	}
	if w.ledgerCount(t, "release") != 1 {
		t.Fatalf("ledger harus mencatat satu release")
	}
	w.reconcile(t)

	// PR batal tidak dapat dibuatkan PO lagi dan tidak dapat dibatalkan dua kali
	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+pr+"/purchase-orders", w.proc.Token,
		map[string]any{"vendor_id": v, "items": []any{line(ids[0], 1, 10)}}); st != 409 {
		t.Fatalf("PO untuk PR batal want 409, got %d", st)
	}
	if st, _ := w.cancelPR(t, pr); st != 409 {
		t.Fatalf("batal dua kali want 409, got %d", st)
	}
	// pemegang po.manage diberi tahu agar tidak memesan PR yang sudah batal
	var n int
	if err := w.e.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM notifications WHERE type='pr.cancelled_after_approval' AND entity_id=$1 AND recipient_membership_id=$2`,
		pr, w.proc.Membership).Scan(&n); err != nil || n != 1 {
		t.Fatalf("notifikasi ke procurement: %d %v", n, err)
	}
}

func TestCancelApprovedPRBlockedByIssuedPO(t *testing.T) {
	w := newWorld(t, "PO CancelPR Block Org")
	pr, ids := w.pr(t, true)
	v := w.vendor(t, "V1")
	issued := w.createPO(t, pr, v, line(ids[0], 4, 90))["id"].(string) // 360
	if st, _, raw := w.e.Call(t, "POST", "/purchase-orders/"+issued+"/issue", w.proc.Token, nil); st != 200 {
		t.Fatalf("issue: %d %s", st, raw)
	}
	draft := w.createPO(t, pr, v, line(ids[1], 2, 100))["id"].(string)

	st, m := w.cancelPR(t, pr)
	if e, _ := m["error"].(map[string]any); st != 409 || e["code"] != "po_issued" {
		t.Fatalf("PR dengan PO terbit harus ditolak 409 po_issued: %d %v", st, m)
	}
	// seluruh pembatalan dibatalkan: PR tetap approved, PO draft tetap draft, budget tidak berubah
	if s := w.status(t, draft); s != "draft" {
		t.Fatalf("PO draft tidak boleh berubah saat penolakan: %s", s)
	}
	if r, u, _ := w.budget(t); r != "1640.00" || u != "360.00" {
		t.Fatalf("budget tidak boleh berubah: reserved=%s used=%s", r, u)
	}
	_, d, _ := w.e.Call(t, "GET", "/purchase-requests/"+pr, w.owner.Token, nil)
	if d["status"] != "approved" {
		t.Fatalf("PR harus tetap approved: %v", d["status"])
	}

	// setelah PO terbit dibatalkan, PR dapat dibatalkan dan seluruh reservation dilepas
	if st, _, raw := w.e.Call(t, "POST", "/purchase-orders/"+issued+"/cancel", w.proc.Token, map[string]string{"reason": "salah vendor"}); st != 200 {
		t.Fatalf("cancel PO: %d %s", st, raw)
	}
	if st, m := w.cancelPR(t, pr); st != 200 || m["status"] != "cancelled" {
		t.Fatalf("cancel PR setelah PO dibatalkan: %d %v", st, m)
	}
	if r, u, a := w.budget(t); r != "0.00" || u != "0.00" || a != "10000.00" {
		t.Fatalf("budget akhir: reserved=%s used=%s available=%s", r, u, a)
	}
	w.reconcile(t)
}

func TestOnlyRequesterCancelsApprovedPR(t *testing.T) {
	w := newWorld(t, "PO CancelPR Authz Org")
	pr, _ := w.pr(t, true)
	for name, a := range map[string]testutil.Actor{"procurement": w.proc, "owner": w.owner, "manajer": w.mgr} {
		if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+pr+"/cancel", a.Token, nil); st != 403 && st != 404 {
			t.Fatalf("%s tidak boleh membatalkan PR milik orang lain: %d", name, st)
		}
	}
	if r, _, _ := w.budget(t); r != "2000.00" {
		t.Fatalf("reservation tidak boleh berubah: %s", r)
	}
}

func TestAutoReleaseOnlyWhenFullyOrdered(t *testing.T) {
	w := newWorld(t, "PO AutoRelease Org")
	pr, ids := w.pr(t, true) // 10 x 100 + 5 x 200 = 2000
	v := w.vendor(t, "V1")
	issue := func(po string) {
		st, _, raw := w.e.Call(t, "POST", "/purchase-orders/"+po+"/issue", w.proc.Token, nil)
		if st != 200 {
			t.Fatalf("issue: %d %s", st, raw)
		}
	}

	// baru sebagian item tercakup PO terbit: reservation belum dilepas
	a := w.createPO(t, pr, v, line(ids[0], 10, 80))["id"].(string) // 800
	b := w.createPO(t, pr, v, line(ids[1], 5, 150))["id"].(string) // 750
	issue(a)
	if r, u, _ := w.budget(t); r != "1200.00" || u != "800.00" || w.ledgerCount(t, "release") != 0 {
		t.Fatalf("belum boleh dilepas: reserved=%s used=%s release=%d", r, u, w.ledgerCount(t, "release"))
	}
	issue(b) // kini seluruh item tercakup: sisa 450 dilepas
	if r, u, av := w.budget(t); r != "0.00" || u != "1550.00" || av != "8450.00" {
		t.Fatalf("setelah semua terpesan: reserved=%s used=%s available=%s", r, u, av)
	}
	if w.ledgerCount(t, "release") != 1 {
		t.Fatalf("harus satu release di ledger")
	}
	var released bool
	if err := w.e.Pool.QueryRow(context.Background(),
		`SELECT (metadata->>'reservation_released')::boolean FROM audit_logs WHERE entity_type='purchase_order' AND entity_id=$1 AND action='po.issue'`,
		b).Scan(&released); err != nil || !released {
		t.Fatalf("audit po.issue harus menandai reservation_released: %v %v", released, err)
	}
	w.reconcile(t)

	// membatalkan PO terbit setelah pelepasan: nilainya kembali menjadi reservation dan saldo tetap konsisten
	if st, _, raw := w.e.Call(t, "POST", "/purchase-orders/"+b+"/cancel", w.proc.Token, map[string]string{"reason": "ganti harga"}); st != 200 {
		t.Fatalf("cancel: %d %s", st, raw)
	}
	if r, u, _ := w.budget(t); r != "750.00" || u != "800.00" {
		t.Fatalf("setelah batal PO: reserved=%s used=%s", r, u)
	}
	w.reconcile(t)
	// PO pengganti hanya boleh sebesar reservation yang dikembalikan (750)
	c := w.createPO(t, pr, v, line(ids[1], 5, 160))["id"].(string) // 800 > 750
	st, m, _ := w.e.Call(t, "POST", "/purchase-orders/"+c+"/issue", w.proc.Token, nil)
	if e, _ := m["error"].(map[string]any); st != 409 || e["code"] != "budget_unavailable" {
		t.Fatalf("melebihi reservation yang dikembalikan: %d %v", st, m)
	}
	w.e.Call(t, "PATCH", "/purchase-orders/"+c, w.proc.Token, map[string]any{"items": []any{line(ids[1], 5, 150)}})
	issue(c)
	if r, u, _ := w.budget(t); r != "0.00" || u != "1550.00" {
		t.Fatalf("setelah PO pengganti: reserved=%s used=%s", r, u)
	}
	w.reconcile(t)
}

// PR dibatalkan dan PO diterbitkan bersamaan: hasil akhir selalu konsisten (tidak pernah PR batal dengan PO terbit,
// tidak ada reservation tertinggal, ledger sama dengan saldo).
func TestConcurrentCancelPRAndIssuePO(t *testing.T) {
	for round := 0; round < 4; round++ {
		w := newWorld(t, fmt.Sprint("PO RaceCancel Org ", round))
		pr, ids := w.pr(t, true)
		v := w.vendor(t, "V1")
		po := w.createPO(t, pr, v, line(ids[0], 4, 90))["id"].(string)

		var wg sync.WaitGroup
		var cancelSt, issueSt int
		wg.Add(2)
		go func() { defer wg.Done(); cancelSt, _ = w.cancelPR(t, pr) }()
		go func() {
			defer wg.Done()
			issueSt, _, _ = w.e.Call(t, "POST", "/purchase-orders/"+po+"/issue", w.proc.Token, nil)
		}()
		wg.Wait()

		_, d, _ := w.e.Call(t, "GET", "/purchase-requests/"+pr, w.owner.Token, nil)
		poStatus := w.status(t, po)
		r, u, _ := w.budget(t)
		switch {
		case cancelSt == 200 && issueSt == 409:
			// batal lebih dulu: PO ikut batal, budget bebas
			if d["status"] != "cancelled" || poStatus != "cancelled" || r != "0.00" || u != "0.00" {
				t.Fatalf("batal menang: pr=%v po=%s reserved=%s used=%s", d["status"], poStatus, r, u)
			}
		case cancelSt == 409 && issueSt == 200:
			// terbit lebih dulu: PR tetap approved, PO terbit, 360 terpakai
			if d["status"] != "approved" || poStatus != "issued" || u != "360.00" || r != "1640.00" {
				t.Fatalf("terbit menang: pr=%v po=%s reserved=%s used=%s", d["status"], poStatus, r, u)
			}
		default:
			t.Fatalf("hasil tak konsisten: cancel=%d issue=%d pr=%v po=%s", cancelSt, issueSt, d["status"], poStatus)
		}
		w.reconcile(t)
	}
}
