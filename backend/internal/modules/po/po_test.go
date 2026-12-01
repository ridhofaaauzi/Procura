package po_test

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/procura/procura/backend/internal/testutil"
)

const migrations = "../../../migrations"

var year = time.Now().UTC().Year()

type world struct {
	e               *testutil.Env
	owner, req, mgr testutil.Actor
	proc, fin       testutil.Actor
	dept, budgetID  string
}

func newWorld(t *testing.T, org string) *world {
	t.Helper()
	e := testutil.New(t, migrations)
	w := &world{e: e, owner: e.Register(t, org)}
	w.req = e.Invite(t, w.owner, "requester")
	w.mgr = e.Invite(t, w.owner, "dept_manager")
	w.proc = e.Invite(t, w.owner, "procurement")
	w.fin = e.Invite(t, w.owner, "finance")
	_, m, _ := e.Call(t, "POST", "/departments", w.owner.Token, map[string]string{"code": "OPS", "name": "Ops"})
	w.dept = m["id"].(string)
	e.Call(t, "PUT", "/departments/"+w.dept+"/members/"+w.req.Membership, w.owner.Token, nil)
	e.Call(t, "PUT", "/workflows/default", w.owner.Token, map[string]any{"stages": []any{map[string]any{
		"name": "Manajer", "approvers": []any{map[string]any{"type": "membership", "membership_id": w.mgr.Membership}}}}})
	st, m, raw := e.Call(t, "POST", "/budgets", w.owner.Token, map[string]any{"fiscal_year": year, "department_id": w.dept, "amount": 10000})
	if st != 201 {
		t.Fatalf("budget: %d %s", st, raw)
	}
	w.budgetID = m["id"].(string)
	return w
}

func (w *world) vendor(t *testing.T, code string) string {
	t.Helper()
	st, m, raw := w.e.Call(t, "POST", "/vendors", w.proc.Token, map[string]string{"code": code, "name": "Vendor " + code})
	if st != 201 {
		t.Fatalf("vendor: %d %s", st, raw)
	}
	return m["id"].(string)
}

// pr membuat PR (item1: 10 x 100.00, item2: 5 x 200.00; total 2000.00), menyubmit, dan bila approve=true menyetujuinya.
func (w *world) pr(t *testing.T, approve bool) (string, [2]string) {
	t.Helper()
	st, m, raw := w.e.Call(t, "POST", "/purchase-requests", w.req.Token, map[string]any{
		"department_id": w.dept, "title": "Pengadaan",
		"items": []map[string]any{
			{"description": "Laptop", "quantity": 10, "unit": "unit", "unit_price": "100"},
			{"description": "Monitor", "quantity": 5, "unit": "unit", "unit_price": "200"}}})
	if st != 201 {
		t.Fatalf("pr: %d %s", st, raw)
	}
	id := m["id"].(string)
	if st, _, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/submit", w.req.Token, nil); st != 200 {
		t.Fatalf("submit: %d %s", st, raw)
	}
	if approve {
		if st, _, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/approve", w.mgr.Token, nil); st != 200 {
			t.Fatalf("approve: %d %s", st, raw)
		}
	}
	_, d, _ := w.e.Call(t, "GET", "/purchase-requests/"+id, w.owner.Token, nil)
	its := d["revision"].(map[string]any)["items"].([]any)
	return id, [2]string{its[0].(map[string]any)["id"].(string), its[1].(map[string]any)["id"].(string)}
}

func line(prItem string, qty any, price any) map[string]any {
	return map[string]any{"pr_item_id": prItem, "quantity": qty, "unit_price": price}
}

func (w *world) createPO(t *testing.T, prID, vendor string, items ...map[string]any) map[string]any {
	t.Helper()
	st, m, raw := w.e.Call(t, "POST", "/purchase-requests/"+prID+"/purchase-orders", w.proc.Token, map[string]any{"vendor_id": vendor, "items": items})
	if st != 201 {
		t.Fatalf("create po: %d %s", st, raw)
	}
	return m
}

func (w *world) budget(t *testing.T) (reserved, used, available string) {
	t.Helper()
	_, m, _ := w.e.Call(t, "GET", "/budgets/"+w.budgetID, w.owner.Token, nil)
	return m["reserved_amount"].(string), m["used_amount"].(string), m["available_amount"].(string)
}

func (w *world) reconcile(t *testing.T) {
	t.Helper()
	var bad int
	err := w.e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM budgets b WHERE b.id=$1 AND (
		b.reserved_amount <> COALESCE((SELECT SUM(CASE type WHEN 'reserve' THEN amount WHEN 'restore' THEN amount ELSE -amount END)
			FROM budget_transactions WHERE budget_id=b.id),0)
		OR b.used_amount <> COALESCE((SELECT SUM(CASE type WHEN 'consume' THEN amount WHEN 'restore' THEN -amount ELSE 0 END)
			FROM budget_transactions WHERE budget_id=b.id),0))`, w.budgetID).Scan(&bad)
	if err != nil || bad != 0 {
		t.Fatalf("saldo budget tidak cocok dengan ledger: bad=%d err=%v", bad, err)
	}
}

func (w *world) status(t *testing.T, id string) string {
	t.Helper()
	_, m, _ := w.e.Call(t, "GET", "/purchase-orders/"+id, w.proc.Token, nil)
	return fmt.Sprint(m["status"])
}

func TestPermissions(t *testing.T) {
	w := newWorld(t, "PO Perm Org")
	pr, ids := w.pr(t, true)
	v := w.vendor(t, "V1")
	po := w.createPO(t, pr, v, line(ids[0], 1, 90))["id"].(string)

	if st, _, _ := w.e.Call(t, "GET", "/purchase-orders", "", nil); st != 401 {
		t.Fatalf("tanpa token want 401, got %d", st)
	}
	for _, a := range []testutil.Actor{w.req, w.mgr, w.fin} {
		for _, c := range []struct{ method, path string }{
			{"GET", "/purchase-orders"}, {"GET", "/purchase-orders/" + po}, {"GET", "/purchase-requests/" + pr + "/purchase-orders"},
			{"GET", "/purchase-requests/" + pr + "/order-status"}, {"POST", "/purchase-requests/" + pr + "/purchase-orders"},
			{"PATCH", "/purchase-orders/" + po}, {"POST", "/purchase-orders/" + po + "/issue"}, {"POST", "/purchase-orders/" + po + "/cancel"},
		} {
			if a.Membership == w.fin.Membership && c.method == "GET" && (c.path == "/purchase-orders" || strings.HasSuffix(c.path, po) || strings.HasSuffix(c.path, "/purchase-orders") || strings.HasSuffix(c.path, "order-status")) {
				continue // finance memiliki po.read
			}
			if st, _, _ := w.e.Call(t, c.method, c.path, a.Token, map[string]any{}); st != 403 {
				t.Fatalf("%s %s want 403, got %d", c.method, c.path, st)
			}
		}
	}
	if st, _, _ := w.e.Call(t, "GET", "/purchase-orders/"+po, w.fin.Token, nil); st != 200 {
		t.Fatalf("finance baca want 200, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "POST", "/purchase-orders/"+po+"/issue", w.fin.Token, nil); st != 403 {
		t.Fatalf("finance issue want 403, got %d", st)
	}
}

func TestCreateRulesAndQuantities(t *testing.T) {
	w := newWorld(t, "PO Create Org")
	other := newWorld(t, "PO Create Org B")
	unapproved, uIDs := w.pr(t, false)
	pr, ids := w.pr(t, true)
	v1, v2 := w.vendor(t, "V1"), w.vendor(t, "V2")

	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+unapproved+"/purchase-orders", w.proc.Token, map[string]any{"vendor_id": v1, "items": []any{line(uIDs[0], 1, 1)}}); st != 409 {
		t.Fatalf("PR belum approved want 409, got %d", st)
	}

	po := w.createPO(t, pr, v1, line(ids[0], 4, "90"))
	if po["status"] != "draft" || po["number"] != nil || po["total_amount"] != "360.00" || po["item_count"] != float64(1) || po["vendor_name"] != "Vendor V1" || po["pr_number"] == nil {
		t.Fatalf("po: %v", po)
	}
	_, d, _ := w.e.Call(t, "GET", "/purchase-orders/"+po["id"].(string), w.proc.Token, nil)
	it := d["items"].([]any)[0].(map[string]any)
	if it["description"] != "Laptop" || it["quantity"] != "4.000" || it["unit_price"] != "90.00" || it["line_total"] != "360.00" ||
		it["pr_quantity"] != "10.000" || it["pr_estimated_unit_price"] != "100.00" || it["line_no"] != float64(1) {
		t.Fatalf("item: %v", it)
	}

	// kuantitas kumulatif (draft ikut menahan kuantitas): sisa 6
	over := func(vendor string, qty any) int {
		st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+pr+"/purchase-orders", w.proc.Token, map[string]any{"vendor_id": vendor, "items": []any{line(ids[0], qty, 1)}})
		return st
	}
	if st := over(v2, 7); st != 409 {
		t.Fatalf("melebihi sisa want 409, got %d", st)
	}
	if st := over(v2, 6); st != 201 {
		t.Fatalf("tepat sisa want 201, got %d", st)
	}
	if st := over(v2, "0.001"); st != 409 {
		t.Fatalf("sudah habis want 409, got %d", st)
	}
	_, os, _ := w.e.Call(t, "GET", "/purchase-requests/"+pr+"/order-status", w.proc.Token, nil)
	l0 := os["lines"].([]any)[0].(map[string]any)
	l1 := os["lines"].([]any)[1].(map[string]any)
	if l0["ordered_quantity"] != "10.000" || l0["remaining_quantity"] != "0.000" || l0["issued_quantity"] != "0.000" ||
		l1["ordered_quantity"] != "0.000" || l1["remaining_quantity"] != "5.000" || os["fully_ordered"] != false {
		t.Fatalf("order-status: %v", os)
	}
	w.createPO(t, pr, v1, line(ids[1], 5, 200))
	_, os, _ = w.e.Call(t, "GET", "/purchase-requests/"+pr+"/order-status", w.proc.Token, nil)
	if os["fully_ordered"] != true {
		t.Fatalf("seluruh item sudah dipesan: %v", os)
	}

	// validasi
	pr2, ids2 := w.pr(t, true)
	vb := w.vendor(t, "VB")
	w.e.Call(t, "PATCH", "/vendors/"+vb, w.proc.Token, map[string]string{"status": "blocked"})
	vo := other.vendor(t, "V1")
	create := func(body map[string]any) int {
		st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+pr2+"/purchase-orders", w.proc.Token, body)
		return st
	}
	good := []any{line(ids2[0], 1, 1)}
	for name, body := range map[string]map[string]any{
		"vendor blocked": {"vendor_id": vb, "items": good}, "vendor org lain": {"vendor_id": vo, "items": good},
		"vendor bukan uuid": {"vendor_id": "x", "items": good}, "tanpa item": {"vendor_id": v1, "items": []any{}},
		"item ganda":           {"vendor_id": v1, "items": []any{line(ids2[0], 1, 1), line(ids2[0], 1, 1)}},
		"item PR lain":         {"vendor_id": v1, "items": []any{line(ids[0], 1, 1)}},
		"qty nol":              {"vendor_id": v1, "items": []any{line(ids2[0], 0, 1)}},
		"qty 4 desimal":        {"vendor_id": v1, "items": []any{line(ids2[0], "1.2345", 1)}},
		"qty negatif":          {"vendor_id": v1, "items": []any{line(ids2[0], -1, 1)}},
		"harga negatif":        {"vendor_id": v1, "items": []any{line(ids2[0], 1, -1)}},
		"harga hilang":         {"vendor_id": v1, "items": []any{map[string]any{"pr_item_id": ids2[0], "quantity": 1}}},
		"tanggal salah":        {"vendor_id": v1, "expected_delivery": "31-12-2026", "items": good},
		"quotation bukan uuid": {"vendor_id": v1, "quotation_id": "x", "items": good},
		"quotation tak ada":    {"vendor_id": v1, "quotation_id": "00000000-0000-4000-8000-000000000000", "items": good},
	} {
		if st := create(body); st != 422 {
			t.Fatalf("%s want 422, got %d", name, st)
		}
	}

	// quotation rujukan: harus milik vendor dan revision yang sama, dan tidak withdrawn
	mkQuote := func(vendor string) string {
		st, m, raw := w.e.Call(t, "POST", "/purchase-requests/"+pr2+"/quotations", w.proc.Token, map[string]any{
			"vendor_id": vendor, "items": []any{map[string]any{"pr_item_id": ids2[0], "unit_price": 95}}})
		if st != 201 {
			t.Fatalf("quotation: %d %s", st, raw)
		}
		return m["id"].(string)
	}
	q1, q2 := mkQuote(v1), mkQuote(v2)
	if st := create(map[string]any{"vendor_id": v1, "quotation_id": q2, "items": good}); st != 422 {
		t.Fatalf("quotation vendor lain want 422, got %d", st)
	}
	st, m, raw := w.e.Call(t, "POST", "/purchase-requests/"+pr2+"/purchase-orders", w.proc.Token, map[string]any{"vendor_id": v1, "quotation_id": q1, "notes": " n ", "expected_delivery": "2027-02-01", "items": good})
	if st != 201 || m["quotation_id"] != q1 || m["notes"] != "n" || m["expected_delivery"] != "2027-02-01" {
		t.Fatalf("po dengan quotation: %d %s", st, raw)
	}
	w.e.Call(t, "POST", "/quotations/"+q2+"/withdraw", w.proc.Token, nil)
	if st := create(map[string]any{"vendor_id": v2, "quotation_id": q2, "items": good}); st != 422 {
		t.Fatalf("quotation withdrawn want 422, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/bukan-uuid/purchase-orders", w.proc.Token, map[string]any{}); st != 404 {
		t.Fatalf("PR bukan uuid want 404, got %d", st)
	}
}

func TestIssueConsumesReservation(t *testing.T) {
	w := newWorld(t, "PO Issue Org")
	pr, ids := w.pr(t, true)
	v := w.vendor(t, "V1")
	if r, u, a := w.budget(t); r != "2000.00" || u != "0.00" || a != "8000.00" {
		t.Fatalf("setelah approval: %s %s %s", r, u, a)
	}

	po1 := w.createPO(t, pr, v, line(ids[0], 4, 90))["id"].(string) // 360
	st, m, raw := w.e.Call(t, "POST", "/purchase-orders/"+po1+"/issue", w.proc.Token, nil)
	if st != 200 || m["status"] != "issued" || m["number"] != fmt.Sprintf("PO-%d-00001", year) || m["issued_at"] == nil {
		t.Fatalf("issue: %d %s", st, raw)
	}
	if r, u, a := w.budget(t); r != "1640.00" || u != "360.00" || a != "8000.00" {
		t.Fatalf("setelah PO1: reserved=%s used=%s available=%s", r, u, a)
	}
	if st, _, _ := w.e.Call(t, "POST", "/purchase-orders/"+po1+"/issue", w.proc.Token, nil); st != 409 {
		t.Fatalf("issue ulang want 409, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "PATCH", "/purchase-orders/"+po1, w.proc.Token, map[string]any{"notes": "x"}); st != 409 {
		t.Fatalf("edit PO issued want 409, got %d", st)
	}
	// PO issued immutable di database
	ctx := context.Background()
	for name, q := range map[string]string{
		"update item":  `UPDATE po_items SET quantity=1 WHERE organization_id=$1`,
		"delete item":  `DELETE FROM po_items WHERE organization_id=$1`,
		"ubah catatan": `UPDATE purchase_orders SET notes='hack' WHERE organization_id=$1`,
		"ubah vendor":  `UPDATE purchase_orders SET number='PO-X' WHERE organization_id=$1`,
		"hapus PO":     `DELETE FROM purchase_orders WHERE organization_id=$1`,
	} {
		if _, err := w.e.Pool.Exec(ctx, q, w.owner.Org); err == nil {
			t.Fatalf("%s harus ditolak trigger", name)
		}
	}

	po2 := w.createPO(t, pr, v, line(ids[1], 5, 250))["id"].(string) // 1250
	if st, _, raw := w.e.Call(t, "POST", "/purchase-orders/"+po2+"/issue", w.proc.Token, nil); st != 200 {
		t.Fatalf("issue po2: %d %s", st, raw)
	}
	if r, u, _ := w.budget(t); r != "390.00" || u != "1610.00" {
		t.Fatalf("setelah PO2: reserved=%s used=%s", r, u)
	}

	// PO3 (540) melebihi sisa reservation (390): ditolak, tetap draft, nomor tidak terpakai
	po3 := w.createPO(t, pr, v, line(ids[0], 6, 90))["id"].(string)
	st, m, raw = w.e.Call(t, "POST", "/purchase-orders/"+po3+"/issue", w.proc.Token, nil)
	if e, _ := m["error"].(map[string]any); st != 409 || e["code"] != "budget_unavailable" {
		t.Fatalf("melebihi reservation: %d %s", st, raw)
	}
	if w.status(t, po3) != "draft" {
		t.Fatal("PO harus tetap draft")
	}
	if r, u, _ := w.budget(t); r != "390.00" || u != "1610.00" {
		t.Fatalf("budget tidak boleh berubah: %s %s", r, u)
	}
	// kurangi harga agar muat (6 x 60 = 360), lalu issue: nomor berikutnya berurutan tanpa celah
	w.e.Call(t, "PATCH", "/purchase-orders/"+po3, w.proc.Token, map[string]any{"items": []any{line(ids[0], 6, 60)}})
	st, m, raw = w.e.Call(t, "POST", "/purchase-orders/"+po3+"/issue", w.proc.Token, nil)
	if st != 200 || m["number"] != fmt.Sprintf("PO-%d-00003", year) {
		t.Fatalf("issue po3: %d %s", st, raw)
	}
	// seluruh kuantitas PR kini tercakup PO terbit: sisa reservation 30.00 dilepas otomatis (TBD-03)
	if r, u, a := w.budget(t); r != "0.00" || u != "1970.00" || a != "8030.00" {
		t.Fatalf("akhir: reserved=%s used=%s available=%s", r, u, a)
	}
	w.reconcile(t)

	_, _, raw = w.e.Call(t, "GET", "/budgets/"+w.budgetID+"/transactions", w.owner.Token, nil)
	if strings.Count(string(raw), `"type":"consume"`) != 3 || strings.Count(string(raw), `"type":"release"`) != 1 {
		t.Fatalf("ledger harus 3 consume dan 1 release: %s", raw)
	}
}

func TestCancelRestoresQuantityAndBudget(t *testing.T) {
	w := newWorld(t, "PO Cancel Org")
	pr, ids := w.pr(t, true)
	v := w.vendor(t, "V1")

	d := w.createPO(t, pr, v, line(ids[0], 10, 90))["id"].(string) // menahan seluruh item 1
	if st, _, _ := w.e.Call(t, "POST", "/purchase-orders/"+d+"/cancel", w.proc.Token, map[string]string{"reason": " "}); st != 422 {
		t.Fatalf("alasan wajib want 422, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+pr+"/purchase-orders", w.proc.Token, map[string]any{"vendor_id": v, "items": []any{line(ids[0], 1, 1)}}); st != 409 {
		t.Fatalf("draft menahan kuantitas want 409, got %d", st)
	}
	st, m, raw := w.e.Call(t, "POST", "/purchase-orders/"+d+"/cancel", w.proc.Token, map[string]string{"reason": "salah vendor"})
	if st != 200 || m["status"] != "cancelled" || m["cancel_reason"] != "salah vendor" || m["cancelled_at"] == nil {
		t.Fatalf("cancel draft: %d %s", st, raw)
	}
	if r, u, _ := w.budget(t); r != "2000.00" || u != "0.00" {
		t.Fatalf("cancel draft tidak boleh menyentuh budget: %s %s", r, u)
	}

	// PO issued dibatalkan: budget dan kuantitas kembali
	i := w.createPO(t, pr, v, line(ids[0], 10, 90), line(ids[1], 2, 200))["id"].(string) // 900 + 400
	w.e.Call(t, "POST", "/purchase-orders/"+i+"/issue", w.proc.Token, nil)
	if r, u, _ := w.budget(t); r != "700.00" || u != "1300.00" {
		t.Fatalf("setelah issue: %s %s", r, u)
	}
	if st, m, raw := w.e.Call(t, "POST", "/purchase-orders/"+i+"/cancel", w.proc.Token, map[string]string{"reason": "batal"}); st != 200 || m["status"] != "cancelled" {
		t.Fatalf("cancel issued: %d %s", st, raw)
	}
	if r, u, a := w.budget(t); r != "2000.00" || u != "0.00" || a != "8000.00" {
		t.Fatalf("budget harus kembali: %s %s %s", r, u, a)
	}
	w.reconcile(t)
	_, _, raw = w.e.Call(t, "GET", "/budgets/"+w.budgetID+"/transactions", w.owner.Token, nil)
	if !strings.Contains(string(raw), `"type":"restore"`) {
		t.Fatalf("ledger restore: %s", raw)
	}
	_, os, _ := w.e.Call(t, "GET", "/purchase-requests/"+pr+"/order-status", w.proc.Token, nil)
	if os["lines"].([]any)[0].(map[string]any)["remaining_quantity"] != "10.000" {
		t.Fatalf("kuantitas harus kembali: %v", os)
	}

	// final, dan PO baru dapat memakai kapasitas yang dikembalikan
	for _, c := range []struct{ method, path string }{{"POST", "/cancel"}, {"POST", "/issue"}, {"PATCH", ""}} {
		if st, _, _ := w.e.Call(t, c.method, "/purchase-orders/"+i+c.path, w.proc.Token, map[string]any{"reason": "x", "notes": "x"}); st != 409 {
			t.Fatalf("setelah cancel %s %s want 409, got %d", c.method, c.path, st)
		}
	}
	if _, err := w.e.Pool.Exec(context.Background(), `UPDATE purchase_orders SET notes='x' WHERE id=$1`, i); err == nil {
		t.Fatal("PO cancelled harus immutable di database")
	}
	n := w.createPO(t, pr, v, line(ids[0], 10, 100))["id"].(string)
	if st, _, raw := w.e.Call(t, "POST", "/purchase-orders/"+n+"/issue", w.proc.Token, nil); st != 200 {
		t.Fatalf("PO baru: %d %s", st, raw)
	}
	// nomor tidak dipakai ulang: PO sebelumnya sudah bernomor 00001
	_, m, _ = w.e.Call(t, "GET", "/purchase-orders/"+n, w.proc.Token, nil)
	if m["number"] != fmt.Sprintf("PO-%d-00002", year) {
		t.Fatalf("nomor: %v", m["number"])
	}
	w.reconcile(t)
}

func TestUpdateDraft(t *testing.T) {
	w := newWorld(t, "PO Update Org")
	pr, ids := w.pr(t, true)
	v1, v2 := w.vendor(t, "V1"), w.vendor(t, "V2")
	mkQ := func(vendor string) string {
		_, m, _ := w.e.Call(t, "POST", "/purchase-requests/"+pr+"/quotations", w.proc.Token, map[string]any{
			"vendor_id": vendor, "items": []any{map[string]any{"pr_item_id": ids[0], "unit_price": 95}}})
		return m["id"].(string)
	}
	q1, q2 := mkQ(v1), mkQ(v2)
	po := w.createPO(t, pr, v1, line(ids[0], 8, 90))["id"].(string)
	other := w.createPO(t, pr, v2, line(ids[0], 2, 90))["id"].(string)
	_ = other

	// kuantitas sendiri tidak dihitung ganda saat mengganti item; tetapi tidak boleh melebihi sisa orang lain (10 - 2 = 8)
	if st, _, raw := w.e.Call(t, "PATCH", "/purchase-orders/"+po, w.proc.Token, map[string]any{"items": []any{line(ids[0], 8, 80)}}); st != 200 {
		t.Fatalf("ganti item sama: %d %s", st, raw)
	}
	if st, _, _ := w.e.Call(t, "PATCH", "/purchase-orders/"+po, w.proc.Token, map[string]any{"items": []any{line(ids[0], 9, 80)}}); st != 409 {
		t.Fatalf("melebihi sisa want 409, got %d", st)
	}
	if _, m, _ := w.e.Call(t, "GET", "/purchase-orders/"+po, w.proc.Token, nil); m["total_amount"] != "640.00" {
		t.Fatalf("item lama harus utuh setelah gagal: %v", m["total_amount"])
	}

	st, m, raw := w.e.Call(t, "PATCH", "/purchase-orders/"+po, w.proc.Token, map[string]any{
		"quotation_id": q1, "notes": "catatan", "expected_delivery": "2027-03-01"})
	if st != 200 || m["quotation_id"] != q1 || m["notes"] != "catatan" || m["expected_delivery"] != "2027-03-01" {
		t.Fatalf("set quotation: %d %s", st, raw)
	}
	// ganti vendor sementara quotation masih milik vendor lama -> ditolak; bersama pengosongan quotation -> boleh
	if st, _, _ := w.e.Call(t, "PATCH", "/purchase-orders/"+po, w.proc.Token, map[string]any{"vendor_id": v2}); st != 422 {
		t.Fatalf("vendor tidak cocok quotation want 422, got %d", st)
	}
	st, m, raw = w.e.Call(t, "PATCH", "/purchase-orders/"+po, w.proc.Token, map[string]any{"vendor_id": v2, "quotation_id": q2, "notes": "", "expected_delivery": ""})
	if st != 200 || m["vendor_id"] != v2 || m["quotation_id"] != q2 || m["notes"] != nil || m["expected_delivery"] != nil {
		t.Fatalf("ganti vendor: %d %s", st, raw)
	}
	st, m, _ = w.e.Call(t, "PATCH", "/purchase-orders/"+po, w.proc.Token, map[string]any{"quotation_id": ""})
	if st != 200 || m["quotation_id"] != nil {
		t.Fatalf("kosongkan quotation: %d %v", st, m)
	}
	if st, _, _ := w.e.Call(t, "PATCH", "/purchase-orders/"+po, w.proc.Token, map[string]any{"items": []any{}}); st != 422 {
		t.Fatalf("items kosong want 422, got %d", st)
	}
}

func TestTenantIsolation(t *testing.T) {
	w := newWorld(t, "PO Tenant A")
	o := newWorld(t, "PO Tenant B")
	pr, ids := w.pr(t, true)
	opr, oids := o.pr(t, true)
	_ = ids
	po := w.createPO(t, pr, w.vendor(t, "V1"), line(ids[0], 1, 1))["id"].(string)
	opo := o.createPO(t, opr, o.vendor(t, "V1"), line(oids[0], 1, 1))["id"].(string)

	for _, c := range []struct{ method, path string }{
		{"GET", "/purchase-orders/" + opo}, {"PATCH", "/purchase-orders/" + opo}, {"POST", "/purchase-orders/" + opo + "/issue"},
		{"POST", "/purchase-orders/" + opo + "/cancel"}, {"GET", "/purchase-requests/" + opr + "/purchase-orders"},
		{"GET", "/purchase-requests/" + opr + "/order-status"}, {"POST", "/purchase-requests/" + opr + "/purchase-orders"}, {"GET", "/purchase-orders/x"},
	} {
		if st, _, _ := w.e.Call(t, c.method, c.path, w.proc.Token, map[string]any{"reason": "x", "vendor_id": w.vendor(t, "Z"+fmt.Sprint(len(c.path))+c.method), "items": []any{line(ids[0], 1, 1)}}); st != 404 {
			t.Fatalf("lintas organisasi %s %s want 404, got %d", c.method, c.path, st)
		}
	}
	_, _, raw := w.e.Call(t, "GET", "/purchase-orders", w.proc.Token, nil)
	if strings.Contains(string(raw), opo) || !strings.Contains(string(raw), po) {
		t.Fatalf("daftar bocor/tidak lengkap: %s", raw)
	}
	// pagar database: item PO tidak boleh merujuk item PR milik PO lain walau lewat SQL
	if _, err := w.e.Pool.Exec(context.Background(), `INSERT INTO po_items (organization_id, purchase_order_id, revision_id, pr_item_id, line_no, quantity, unit_price)
		SELECT organization_id, id, revision_id, $2::uuid, 9, 1, 1 FROM purchase_orders WHERE id=$1`, po, oids[0]); err == nil {
		t.Fatal("item PR lain harus ditolak composite FK")
	}
	// pagar database: kuantitas kumulatif
	if _, err := w.e.Pool.Exec(context.Background(), `INSERT INTO po_items (organization_id, purchase_order_id, revision_id, pr_item_id, line_no, quantity, unit_price)
		SELECT organization_id, id, revision_id, $2::uuid, 9, 99, 1 FROM purchase_orders WHERE id=$1`, po, ids[1]); err == nil ||
		!strings.Contains(err.Error(), "kumulatif") {
		t.Fatalf("trigger kuantitas kumulatif harus menolak: %v", err)
	}
}

func TestConcurrentCreateNeverExceedsPRQuantity(t *testing.T) {
	w := newWorld(t, "PO Race Qty Org")
	pr, ids := w.pr(t, true)
	vendors := make([]string, 8)
	for i := range vendors {
		vendors[i] = w.vendor(t, fmt.Sprint("R", i))
	}
	sts := make([]int, len(vendors))
	var wg sync.WaitGroup
	for i, v := range vendors {
		wg.Add(1)
		go func(i int, v string) {
			defer wg.Done()
			sts[i], _, _ = w.e.Call(t, "POST", "/purchase-requests/"+pr+"/purchase-orders", w.proc.Token,
				map[string]any{"vendor_id": v, "items": []any{line(ids[0], 3, 1)}})
		}(i, v)
	}
	wg.Wait()
	ok, over := 0, 0
	for _, st := range sts {
		switch st {
		case 201:
			ok++
		case 409:
			over++
		default:
			t.Fatalf("status tak terduga: %v", sts)
		}
	}
	if ok != 3 || over != 5 {
		t.Fatalf("ok=%d melebihi=%d want 3/5 (10 / 3): %v", ok, over, sts)
	}
	var total string
	_ = w.e.Pool.QueryRow(context.Background(), `SELECT COALESCE(SUM(x.quantity),0)::text FROM po_items x JOIN purchase_orders o ON o.id=x.purchase_order_id
		WHERE o.purchase_request_id=$1 AND o.status<>'cancelled'`, pr).Scan(&total)
	if total != "9.000" {
		t.Fatalf("total kuantitas: %s", total)
	}
}

func TestConcurrentIssueRespectsReservation(t *testing.T) {
	w := newWorld(t, "PO Race Issue Org")
	pr, ids := w.pr(t, true) // reservation 2000
	var pos []string
	for i := 0; i < 4; i++ {
		pos = append(pos, w.createPO(t, pr, w.vendor(t, fmt.Sprint("I", i)), line(ids[0], 1, 700))["id"].(string)) // 4 x 700 > 2000
	}
	sts := make([]int, len(pos))
	var wg sync.WaitGroup
	for i, id := range pos {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			sts[i], _, _ = w.e.Call(t, "POST", "/purchase-orders/"+id+"/issue", w.proc.Token, nil)
		}(i, id)
	}
	wg.Wait()
	ok, rejected := 0, 0
	for _, st := range sts {
		switch st {
		case 200:
			ok++
		case 409:
			rejected++
		default:
			t.Fatalf("status tak terduga: %v", sts)
		}
	}
	if ok != 2 || rejected != 2 {
		t.Fatalf("ok=%d ditolak=%d want 2/2: %v", ok, rejected, sts)
	}
	if r, u, _ := w.budget(t); r != "600.00" || u != "1400.00" {
		t.Fatalf("reserved=%s used=%s", r, u)
	}
	var numbers []string
	for _, id := range pos {
		_, m, _ := w.e.Call(t, "GET", "/purchase-orders/"+id, w.proc.Token, nil)
		if m["status"] == "issued" {
			numbers = append(numbers, m["number"].(string))
		}
	}
	sort.Strings(numbers)
	if strings.Join(numbers, ",") != fmt.Sprintf("PO-%d-00001,PO-%d-00002", year, year) {
		t.Fatalf("nomor harus berurutan tanpa celah: %v", numbers)
	}
	w.reconcile(t)
}

func TestListFilterAndAudit(t *testing.T) {
	w := newWorld(t, "PO List Org")
	pr, ids := w.pr(t, true)
	v1, v2 := w.vendor(t, "V1"), w.vendor(t, "V2")
	var all []string
	for i, v := range []string{v1, v2, v1} {
		all = append(all, w.createPO(t, pr, v, line(ids[0], 1, 10+i))["id"].(string))
	}
	w.e.Call(t, "POST", "/purchase-orders/"+all[0]+"/issue", w.proc.Token, nil)
	w.e.Call(t, "POST", "/purchase-orders/"+all[1]+"/cancel", w.proc.Token, map[string]string{"reason": "x"})

	count := func(q string) int {
		_, _, raw := w.e.Call(t, "GET", "/purchase-orders"+q, w.proc.Token, nil)
		var p struct{ Items []any }
		_ = json.Unmarshal(raw, &p)
		return len(p.Items)
	}
	if count("") != 3 || count("?status=draft") != 1 || count("?status=issued") != 1 || count("?status=cancelled") != 1 ||
		count("?vendor_id="+v1) != 2 || count("?purchase_request_id="+pr) != 3 || count("?q=PO-"+fmt.Sprint(year)) != 1 || count("?q=%25") != 0 {
		t.Fatal("filter tidak sesuai")
	}
	var got []string
	cursor := ""
	for i := 0; i < 5; i++ {
		path := "/purchase-orders?limit=2"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		_, _, raw := w.e.Call(t, "GET", path, w.proc.Token, nil)
		var p struct {
			Items      []struct{ ID string } `json:"items"`
			NextCursor string                `json:"next_cursor"`
		}
		_ = json.Unmarshal(raw, &p)
		for _, it := range p.Items {
			got = append(got, it.ID)
		}
		if cursor = p.NextCursor; cursor == "" {
			break
		}
	}
	if len(got) != 3 || got[0] != all[2] {
		t.Fatalf("pagination: %v", got)
	}
	for _, q := range []string{"?status=zzz", "?vendor_id=x", "?purchase_request_id=x", "?limit=0", "?cursor=%25%25"} {
		if st, _, _ := w.e.Call(t, "GET", "/purchase-orders"+q, w.proc.Token, nil); st != 422 {
			t.Fatalf("%s want 422, got %d", q, st)
		}
	}
	// audit
	for id, want := range map[string][]string{all[0]: {"po.create", "po.issue"}, all[1]: {"po.create", "po.cancel"}} {
		_, _, raw := w.e.Call(t, "GET", "/audit-logs?entity_type=purchase_order&entity_id="+id, w.owner.Token, nil)
		for _, a := range want {
			if !strings.Contains(string(raw), a) {
				t.Fatalf("audit %s tidak ada untuk %s: %s", a, id, raw)
			}
		}
	}
}
