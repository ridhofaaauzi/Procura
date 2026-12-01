package dashboard_test

import (
	"testing"
	"time"

	"github.com/procura/procura/backend/internal/testutil"
)

var year = time.Now().UTC().Year()

type world struct {
	t                          *testing.T
	e                          *testutil.Env
	owner, req, req2, approver testutil.Actor
	dept                       string
}

func newWorld(t *testing.T, org string) *world {
	t.Helper()
	e := testutil.New(t, "../../../migrations")
	w := &world{t: t, e: e}
	w.owner = e.Register(t, org)
	w.req, w.req2, w.approver = e.Invite(t, w.owner, "requester"), e.Invite(t, w.owner, "requester"), e.Invite(t, w.owner, "dept_manager")
	st, m, raw := e.Call(t, "POST", "/departments", w.owner.Token, map[string]string{"code": "OPS", "name": "Operasional"})
	if st != 201 {
		t.Fatalf("dept: %d %s", st, raw)
	}
	w.dept = m["id"].(string)
	for _, a := range []testutil.Actor{w.req, w.req2} {
		if st, _, raw := e.Call(t, "PUT", "/departments/"+w.dept+"/members/"+a.Membership, w.owner.Token, nil); st != 204 {
			t.Fatalf("member: %d %s", st, raw)
		}
	}
	return w
}

func (w *world) must(status int, method, path string, a testutil.Actor, body any) map[string]any {
	w.t.Helper()
	st, m, raw := w.e.Call(w.t, method, path, a.Token, body)
	if st != status {
		w.t.Fatalf("%s %s: want %d got %d %s", method, path, status, st, raw)
	}
	return m
}

func (w *world) draft(a testutil.Actor) string {
	w.t.Helper()
	m := w.must(201, "POST", "/purchase-requests", a, map[string]any{
		"department_id": w.dept, "title": "Pengadaan",
		"items": []map[string]any{{"description": "Laptop", "quantity": 2, "unit": "unit", "unit_price": "1500.50"}}})
	return m["id"].(string)
}

func (w *world) summary(a testutil.Actor, query string) map[string]any {
	return w.must(200, "GET", "/dashboard"+query, a, nil)
}

func section(t *testing.T, m map[string]any, key string) map[string]any {
	t.Helper()
	s, ok := m[key].(map[string]any)
	if !ok {
		t.Fatalf("bagian %q harus ada: %v", key, m)
	}
	return s
}

func TestSectionsFollowPermissions(t *testing.T) {
	w := newWorld(t, "Dash Perm Org")

	// requester: hanya PR (cakupan "mine"); tanpa approvals, po, budget
	r := w.summary(w.req, "")
	if _, ok := r["pr"]; !ok {
		t.Fatalf("requester harus melihat ringkasan PR: %v", r)
	}
	for _, k := range []string{"approvals", "po", "budget"} {
		if _, ok := r[k]; ok {
			t.Fatalf("requester tidak boleh menerima bagian %q: %v", k, r)
		}
	}
	if pr := section(t, r, "pr"); pr["scope"] != "mine" {
		t.Fatalf("scope requester: %v", pr["scope"])
	}

	// owner: semua bagian
	o := w.summary(w.owner, "")
	for _, k := range []string{"pr", "approvals", "po", "budget"} {
		section(t, o, k)
	}
	if section(t, o, "pr")["scope"] != "all" {
		t.Fatalf("owner harus scope all")
	}
	if int(o["fiscal_year"].(float64)) != year {
		t.Fatalf("tahun default: %v", o["fiscal_year"])
	}

	// dept_manager: pr.approve + budget.read, tanpa po.read
	d := w.summary(w.approver, "")
	section(t, d, "approvals")
	section(t, d, "budget")
	if _, ok := d["po"]; ok {
		t.Fatalf("dept_manager tidak punya po.read: %v", d)
	}
}

func TestPRCountsAndScope(t *testing.T) {
	w := newWorld(t, "Dash PR Org")
	a, b := w.draft(w.req), w.draft(w.req)
	w.draft(w.req2)
	w.must(200, "POST", "/purchase-requests/"+b+"/cancel", w.req, map[string]string{"reason": "batal"})
	_ = a

	mine := section(t, w.summary(w.req, ""), "pr")
	by := mine["by_status"].(map[string]any)
	if mine["total"].(float64) != 2 || by["draft"].(float64) != 1 || by["cancelled"].(float64) != 1 || by["approved"].(float64) != 0 {
		t.Fatalf("PR requester (hanya miliknya): %v", mine)
	}
	if got := section(t, w.summary(w.req2, ""), "pr")["total"].(float64); got != 1 {
		t.Fatalf("requester lain hanya melihat PR miliknya, got %v", got)
	}
	all := section(t, w.summary(w.owner, ""), "pr")
	if all["total"].(float64) != 3 || all["by_status"].(map[string]any)["draft"].(float64) != 2 {
		t.Fatalf("owner melihat seluruh organisasi: %v", all)
	}
}

func TestTenantIsolation(t *testing.T) {
	w := newWorld(t, "Dash Iso A")
	w.draft(w.req)
	w.must(201, "POST", "/budgets", w.owner, map[string]any{"fiscal_year": year, "department_id": w.dept, "amount": 5000})
	other := w.e.Register(t, "Dash Iso B")
	m := w.summary(other, "")
	if section(t, m, "pr")["total"].(float64) != 0 {
		t.Fatalf("organisasi lain tidak boleh menghitung PR organisasi A: %v", m["pr"])
	}
	b := section(t, m, "budget")
	if b["amount"] != "0" || len(b["departments"].([]any)) != 0 || b["organization"] != nil {
		t.Fatalf("budget organisasi lain harus kosong: %v", b)
	}
}

func TestBudgetAndPOFlow(t *testing.T) {
	w := newWorld(t, "Dash Flow Org")
	w.must(200, "PUT", "/workflows/default", w.owner, map[string]any{"stages": []any{
		map[string]any{"name": "S1", "approvers": []any{map[string]any{"type": "membership", "membership_id": w.approver.Membership}}}}})
	w.must(201, "POST", "/budgets", w.owner, map[string]any{"fiscal_year": year, "department_id": w.dept, "amount": 100000})
	w.must(201, "POST", "/budgets", w.owner, map[string]any{"fiscal_year": year, "amount": 500000}) // batas organisasi

	pr := w.draft(w.req)
	w.must(200, "POST", "/purchase-requests/"+pr+"/submit", w.req, nil)
	if got := section(t, w.summary(w.approver, ""), "approvals")["pending"].(float64); got != 1 {
		t.Fatalf("approval tertunda harus 1, got %v", got)
	}
	w.must(200, "POST", "/purchase-requests/"+pr+"/approve", w.approver, map[string]string{"comment": "ok"})
	if got := section(t, w.summary(w.approver, ""), "approvals")["pending"].(float64); got != 0 {
		t.Fatalf("setelah diputuskan tidak ada lagi tugas, got %v", got)
	}

	b := section(t, w.summary(w.owner, ""), "budget")
	if b["amount"] != "100000.00" || b["reserved_amount"] != "3001.00" || b["used_amount"] != "0.00" || b["available_amount"] != "96999.00" {
		t.Fatalf("budget setelah reservasi: %v", b)
	}
	if org, ok := b["organization"].(map[string]any); !ok || org["amount"] != "500000.00" {
		t.Fatalf("budget organisasi dilaporkan terpisah: %v", b["organization"])
	}
	deps := b["departments"].([]any)
	if len(deps) != 1 || deps[0].(map[string]any)["department_name"] != "Operasional" {
		t.Fatalf("baris departemen: %v", deps)
	}

	// PO: terbit memindahkan nilai ke "terpakai" dan menambah nilai PO terbit
	v := w.must(201, "POST", "/vendors", w.owner, map[string]string{"code": "V1", "name": "Vendor"})["id"].(string)
	detail := w.must(200, "GET", "/purchase-requests/"+pr, w.owner, nil)
	itemID := detail["revision"].(map[string]any)["items"].([]any)[0].(map[string]any)["id"].(string)
	po := w.must(201, "POST", "/purchase-requests/"+pr+"/purchase-orders", w.owner, map[string]any{
		"vendor_id": v, "items": []map[string]any{{"pr_item_id": itemID, "quantity": 2, "unit_price": "1400"}}})["id"].(string)
	m := w.summary(w.owner, "")
	if p := section(t, m, "po"); p["by_status"].(map[string]any)["draft"].(float64) != 1 || p["issued_amount"] != "0" {
		t.Fatalf("PO draft belum dihitung sebagai terbit: %v", p)
	}
	w.must(200, "POST", "/purchase-orders/"+po+"/issue", w.owner, nil)
	m = w.summary(w.owner, "")
	p := section(t, m, "po")
	if p["total"].(float64) != 1 || p["by_status"].(map[string]any)["issued"].(float64) != 1 || p["issued_amount"] != "2800.00" {
		t.Fatalf("PO terbit: %v", p)
	}
	if b := section(t, m, "budget"); b["used_amount"] != "2800.00" {
		t.Fatalf("budget terpakai setelah PO terbit: %v", b)
	}
	// tahun lain: nilai PO terbit tahun ini tidak ikut, budget kosong
	other := w.summary(w.owner, "?fiscal_year="+itoa(year-1))
	if section(t, other, "po")["issued_amount"] != "0" || section(t, other, "budget")["amount"] != "0" {
		t.Fatalf("tahun lain harus kosong: %v", other)
	}
}

func TestValidation(t *testing.T) {
	w := newWorld(t, "Dash Val Org")
	for _, q := range []string{"?fiscal_year=abc", "?fiscal_year=1999", "?fiscal_year=2101", "?fiscal_year=-1"} {
		if st, _, _ := w.e.Call(t, "GET", "/dashboard"+q, w.owner.Token, nil); st != 422 {
			t.Fatalf("%s harus 422, got %d", q, st)
		}
	}
	if st, _, _ := w.e.Call(t, "GET", "/dashboard", "", nil); st != 401 {
		t.Fatalf("tanpa token harus 401, got %d", st)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
