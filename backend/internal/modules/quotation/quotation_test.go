package quotation_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/procura/procura/backend/internal/testutil"
)

const migrations = "../../../migrations"

type world struct {
	e               *testutil.Env
	owner, req, mgr testutil.Actor
	proc, fin       testutil.Actor
	dept            string
}

func newWorld(t *testing.T, org string) *world {
	t.Helper()
	e := testutil.New(t, migrations)
	w := &world{e: e, owner: e.Register(t, org)}
	w.req = e.Invite(t, w.owner, "requester")
	w.mgr = e.Invite(t, w.owner, "dept_manager")
	w.proc = e.Invite(t, w.owner, "procurement")
	w.fin = e.Invite(t, w.owner, "finance")
	st, m, raw := e.Call(t, "POST", "/departments", w.owner.Token, map[string]string{"code": "OPS", "name": "Ops"})
	if st != 201 {
		t.Fatalf("dept: %d %s", st, raw)
	}
	w.dept = m["id"].(string)
	e.Call(t, "PUT", "/departments/"+w.dept+"/members/"+w.req.Membership, w.owner.Token, nil)
	st, _, raw = e.Call(t, "PUT", "/workflows/default", w.owner.Token, map[string]any{"stages": []any{map[string]any{
		"name": "Manajer", "approvers": []any{map[string]any{"type": "membership", "membership_id": w.mgr.Membership}}}}})
	if st != 200 {
		t.Fatalf("workflow: %d %s", st, raw)
	}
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

// pr membuat PR dengan dua item (2 x 1500.50 dan 3.5 x 100) dan mengembalikan id PR serta id kedua itemnya.
func (w *world) pr(t *testing.T, submit bool) (string, [2]string) {
	t.Helper()
	st, m, raw := w.e.Call(t, "POST", "/purchase-requests", w.req.Token, map[string]any{
		"department_id": w.dept, "title": "Pengadaan",
		"items": []map[string]any{
			{"description": "Laptop", "quantity": 2, "unit": "unit", "unit_price": "1500.50"},
			{"description": "Kertas", "quantity": "3.5", "unit": "rim", "unit_price": 100}}})
	if st != 201 {
		t.Fatalf("pr: %d %s", st, raw)
	}
	id := m["id"].(string)
	if submit {
		if st, _, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/submit", w.req.Token, nil); st != 200 {
			t.Fatalf("submit: %d %s", st, raw)
		}
	}
	return id, w.itemIDs(t, id)
}

func (w *world) itemIDs(t *testing.T, prID string) [2]string {
	t.Helper()
	_, m, _ := w.e.Call(t, "GET", "/purchase-requests/"+prID, w.owner.Token, nil)
	its := m["revision"].(map[string]any)["items"].([]any)
	return [2]string{its[0].(map[string]any)["id"].(string), its[1].(map[string]any)["id"].(string)}
}

func items(ids [2]string, p1, p2 string) []map[string]any {
	return []map[string]any{{"pr_item_id": ids[0], "unit_price": p1}, {"pr_item_id": ids[1], "unit_price": p2}}
}

func (w *world) quote(t *testing.T, prID, vendorID string, its []map[string]any) map[string]any {
	t.Helper()
	st, m, raw := w.e.Call(t, "POST", "/purchase-requests/"+prID+"/quotations", w.proc.Token, map[string]any{"vendor_id": vendorID, "items": its})
	if st != 201 {
		t.Fatalf("quote: %d %s", st, raw)
	}
	return m
}

func TestPermissions(t *testing.T) {
	w := newWorld(t, "Quo Perm Org")
	id, ids := w.pr(t, true)
	v := w.vendor(t, "V1")
	q := w.quote(t, id, v, items(ids, "1400.25", "90"))["id"].(string)

	if st, _, _ := w.e.Call(t, "GET", "/quotations", "", nil); st != 401 {
		t.Fatalf("tanpa token want 401, got %d", st)
	}
	for _, a := range []testutil.Actor{w.req, w.mgr, w.fin} {
		for _, c := range []struct{ method, path string }{
			{"GET", "/quotations"}, {"GET", "/quotations/" + q}, {"GET", "/purchase-requests/" + id + "/quotations"},
			{"POST", "/purchase-requests/" + id + "/quotations"}, {"PATCH", "/quotations/" + q},
			{"POST", "/quotations/" + q + "/select"}, {"POST", "/quotations/" + q + "/withdraw"},
		} {
			if st, _, _ := w.e.Call(t, c.method, c.path, a.Token, map[string]any{}); st != 403 {
				t.Fatalf("%s %s want 403, got %d", c.method, c.path, st)
			}
		}
	}
	// read-only lewat grant override: boleh baca, tidak boleh ubah (butuh fitur custom_rbac pada paket Growth)
	w.e.UpgradeToGrowth(t, w.owner)
	w.e.Call(t, "PUT", "/members/"+w.fin.Membership+"/overrides/quotation.read", w.owner.Token, map[string]string{"effect": "grant"})
	if st, _, _ := w.e.Call(t, "GET", "/quotations/"+q, w.fin.Token, nil); st != 200 {
		t.Fatalf("grant read want 200, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "POST", "/quotations/"+q+"/withdraw", w.fin.Token, nil); st != 403 {
		t.Fatalf("grant read tidak boleh mengubah, got %d", st)
	}
}

func TestCreateRulesAndTotals(t *testing.T) {
	w := newWorld(t, "Quo Create Org")
	other := newWorld(t, "Quo Create Org B")
	draft, dIDs := w.pr(t, false)
	id, ids := w.pr(t, true)
	v1, v2 := w.vendor(t, "V1"), w.vendor(t, "V2")

	// PR draft belum menerima quotation
	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+draft+"/quotations", w.proc.Token, map[string]any{"vendor_id": v1, "items": items(dIDs, "1", "1")}); st != 409 {
		t.Fatalf("PR draft want 409, got %d", st)
	}

	q := w.quote(t, id, v1, items(ids, "1400.25", "90"))
	if q["status"] != "received" || q["total_amount"] != "3115.50" || q["item_count"] != float64(2) || q["pr_item_count"] != float64(2) ||
		q["vendor_name"] != "Vendor V1" || q["revision_no"] != float64(1) || q["pr_number"] == nil {
		t.Fatalf("quotation: %v", q)
	}
	// sebagian item, dengan metadata
	st, part, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/quotations", w.proc.Token, map[string]any{
		"vendor_id": v2, "reference_no": " Q-001 ", "valid_until": "2027-01-31", "notes": "franco",
		"items": []map[string]any{{"pr_item_id": ids[1], "unit_price": 95, "notes": "min order 1"}}})
	if st != 201 || part["total_amount"] != "332.50" || part["item_count"] != float64(1) || part["pr_item_count"] != float64(2) ||
		part["reference_no"] != "Q-001" || part["valid_until"] != "2027-01-31" {
		t.Fatalf("parsial: %d %s", st, raw)
	}
	_, d, _ := w.e.Call(t, "GET", "/quotations/"+part["id"].(string), w.proc.Token, nil)
	it := d["items"].([]any)[0].(map[string]any)
	if it["description"] != "Kertas" || it["quantity"] != "3.500" || it["estimated_unit_price"] != "100.00" || it["unit_price"] != "95.00" ||
		it["line_total"] != "332.50" || it["notes"] != "min order 1" {
		t.Fatalf("item: %v", it)
	}

	// vendor ganda aktif pada revision yang sama
	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+id+"/quotations", w.proc.Token, map[string]any{"vendor_id": v1, "items": items(ids, "1", "1")}); st != 409 {
		t.Fatalf("vendor ganda want 409, got %d", st)
	}
	// setelah withdraw, vendor boleh menawar lagi
	w.e.Call(t, "POST", "/quotations/"+q["id"].(string)+"/withdraw", w.proc.Token, nil)
	w.quote(t, id, v1, items(ids, "1300", "80"))

	// vendor tidak valid
	vi := w.vendor(t, "V3")
	w.e.Call(t, "PATCH", "/vendors/"+vi, w.proc.Token, map[string]string{"status": "blocked"})
	vo := other.vendor(t, "V1")
	for name, vendor := range map[string]string{"blocked": vi, "org lain": vo, "bukan uuid": "x", "kosong": ""} {
		if st, _, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/quotations", w.proc.Token, map[string]any{"vendor_id": vendor, "items": items(ids, "1", "1")}); st != 422 {
			t.Fatalf("vendor %s want 422, got %d %s", name, st, raw)
		}
	}
	v4 := w.vendor(t, "V4")
	_, otherIDs := w.pr(t, true) // item milik PR lain
	for name, its := range map[string][]map[string]any{
		"tanpa item":      {},
		"item PR lain":    {{"pr_item_id": otherIDs[0], "unit_price": 1}},
		"item ganda":      {{"pr_item_id": ids[0], "unit_price": 1}, {"pr_item_id": ids[0], "unit_price": 2}},
		"harga negatif":   {{"pr_item_id": ids[0], "unit_price": -1}},
		"harga 3 desimal": {{"pr_item_id": ids[0], "unit_price": "1.234"}},
		"harga hilang":    {{"pr_item_id": ids[0]}},
		"item bukan uuid": {{"pr_item_id": "x", "unit_price": 1}},
	} {
		if st, _, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/quotations", w.proc.Token, map[string]any{"vendor_id": v4, "items": its}); st != 422 {
			t.Fatalf("%s want 422, got %d %s", name, st, raw)
		}
	}
	for name, body := range map[string]map[string]any{
		"tanggal salah":  {"valid_until": "31-01-2027"},
		"referensi >100": {"reference_no": strings.Repeat("a", 101)},
	} {
		body["vendor_id"], body["items"] = v4, items(ids, "1", "1")
		if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+id+"/quotations", w.proc.Token, body); st != 422 {
			t.Fatalf("%s want 422, got %d", name, st)
		}
	}
	// PR tidak ada / bukan uuid
	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/bukan-uuid/quotations", w.proc.Token, map[string]any{}); st != 404 {
		t.Fatalf("PR bukan uuid want 404, got %d", st)
	}
}

func TestLifecycleSelectionAndEditing(t *testing.T) {
	w := newWorld(t, "Quo Life Org")
	id, ids := w.pr(t, true)
	a := w.quote(t, id, w.vendor(t, "A"), items(ids, "1400", "90"))["id"].(string)
	bv := w.vendor(t, "B")
	b := w.quote(t, id, bv, items(ids, "1350", "95"))["id"].(string)
	call := func(method, path string, body any) (int, map[string]any) {
		st, m, _ := w.e.Call(t, method, path, w.proc.Token, body)
		return st, m
	}

	// edit saat received: metadata, kosongkan, ganti baris
	st, m := call("PATCH", "/quotations/"+a, map[string]any{"reference_no": "R1", "valid_until": "2027-02-01", "notes": "x",
		"items": []map[string]any{{"pr_item_id": ids[0], "unit_price": "1000"}}})
	if st != 200 || m["reference_no"] != "R1" || m["total_amount"] != "2000.00" || m["item_count"] != float64(1) {
		t.Fatalf("patch: %d %v", st, m)
	}
	st, m = call("PATCH", "/quotations/"+a, map[string]any{"reference_no": "", "valid_until": "", "notes": ""})
	if st != 200 || m["reference_no"] != nil || m["valid_until"] != nil || m["notes"] != nil || m["total_amount"] != "2000.00" {
		t.Fatalf("patch kosong: %d %v", st, m)
	}
	if st, _ := call("PATCH", "/quotations/"+a, map[string]any{"items": []any{}}); st != 422 {
		t.Fatalf("items kosong want 422, got %d", st)
	}

	// pemilihan: alasan wajib; memilih yang lain menggantikan yang sebelumnya
	if st, _ := call("POST", "/quotations/"+a+"/select", map[string]string{"reason": " "}); st != 422 {
		t.Fatalf("alasan wajib want 422, got %d", st)
	}
	if st, m = call("POST", "/quotations/"+a+"/select", map[string]string{"reason": "termurah item 1"}); st != 200 || m["status"] != "selected" ||
		m["selection_reason"] != "termurah item 1" || m["selected_at"] == nil {
		t.Fatalf("select a: %d %v", st, m)
	}
	if st, _ := call("PATCH", "/quotations/"+a, map[string]any{"notes": "x"}); st != 409 {
		t.Fatalf("edit saat selected want 409, got %d", st)
	}
	if st, _ := call("POST", "/quotations/"+a+"/withdraw", nil); st != 409 {
		t.Fatalf("withdraw saat selected want 409, got %d", st)
	}
	if st, m = call("POST", "/quotations/"+b+"/select", map[string]string{"reason": "lengkap"}); st != 200 || m["status"] != "selected" {
		t.Fatalf("select b: %d %v", st, m)
	}
	if _, m = call("GET", "/quotations/"+a, nil); m["status"] != "received" || m["selection_reason"] != nil || m["selected_at"] != nil {
		t.Fatalf("a harus kembali received: %v", m)
	}
	// unselect lalu select ulang
	if st, m = call("POST", "/quotations/"+b+"/unselect", nil); st != 200 || m["status"] != "received" {
		t.Fatalf("unselect: %d %v", st, m)
	}
	if st, _ := call("POST", "/quotations/"+b+"/unselect", nil); st != 409 {
		t.Fatalf("unselect ulang want 409, got %d", st)
	}
	// vendor yang diblokir tidak bisa dipilih
	w.e.Call(t, "PATCH", "/vendors/"+bv, w.proc.Token, map[string]string{"status": "blocked"})
	if st, _ := call("POST", "/quotations/"+b+"/select", map[string]string{"reason": "x"}); st != 422 {
		t.Fatalf("vendor blocked want 422, got %d", st)
	}
	// withdraw final
	if st, m = call("POST", "/quotations/"+b+"/withdraw", nil); st != 200 || m["status"] != "withdrawn" {
		t.Fatalf("withdraw: %d %v", st, m)
	}
	for _, c := range []struct{ method, path string }{{"PATCH", ""}, {"POST", "/select"}, {"POST", "/withdraw"}, {"POST", "/unselect"}} {
		if st, _ := call(c.method, "/quotations/"+b+c.path, map[string]any{"reason": "x", "notes": "x"}); st != 409 {
			t.Fatalf("setelah withdraw %s %s want 409, got %d", c.method, c.path, st)
		}
	}

	// audit
	_, _, raw := w.e.Call(t, "GET", "/audit-logs?entity_type=quotation&entity_id="+a, w.owner.Token, nil)
	for _, act := range []string{"quotation.create", "quotation.update", "quotation.select"} {
		if !strings.Contains(string(raw), act) {
			t.Fatalf("audit %s tidak ada: %s", act, raw)
		}
	}
}

func TestQuotationFollowsPRRevisions(t *testing.T) {
	w := newWorld(t, "Quo Revision Org")
	id, ids := w.pr(t, true)
	v1, v2 := w.vendor(t, "V1"), w.vendor(t, "V2")
	old := w.quote(t, id, v1, items(ids, "1400", "90"))["id"].(string)

	// PR ditolak: tidak menerima quotation baru, quotation lama tidak bisa diubah/dipilih tetapi bisa dibaca
	w.e.Call(t, "POST", "/purchase-requests/"+id+"/reject", w.mgr.Token, map[string]string{"reason": "revisi"})
	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+id+"/quotations", w.proc.Token, map[string]any{"vendor_id": v2, "items": items(ids, "1", "1")}); st != 409 {
		t.Fatalf("PR rejected want 409, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "POST", "/quotations/"+old+"/select", w.proc.Token, map[string]string{"reason": "x"}); st != 409 {
		t.Fatalf("select saat PR rejected want 409, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "GET", "/quotations/"+old, w.proc.Token, nil); st != 200 {
		t.Fatalf("quotation lama tetap terbaca, got %d", st)
	}

	// revision 2: quotation lama tetap pada revision 1; vendor yang sama boleh menawar lagi
	w.e.Call(t, "POST", "/purchase-requests/"+id+"/revise", w.req.Token, nil)
	w.e.Call(t, "POST", "/purchase-requests/"+id+"/submit", w.req.Token, nil)
	ids2 := w.itemIDs(t, id)
	if ids2[0] == ids[0] {
		t.Fatal("item revision baru harus punya id baru")
	}
	// item revision lama tidak boleh dipakai untuk revision aktif
	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+id+"/quotations", w.proc.Token, map[string]any{"vendor_id": v1, "items": items(ids, "1", "1")}); st != 422 {
		t.Fatalf("item revision lama want 422, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "POST", "/quotations/"+old+"/select", w.proc.Token, map[string]string{"reason": "x"}); st != 409 {
		t.Fatalf("quotation revision lama tidak boleh dipilih, got %d", st)
	}
	q2 := w.quote(t, id, v1, items(ids2, "1300", "80"))
	if q2["revision_no"] != float64(2) {
		t.Fatalf("revision: %v", q2["revision_no"])
	}
	if st, _, _ := w.e.Call(t, "POST", "/quotations/"+q2["id"].(string)+"/select", w.proc.Token, map[string]string{"reason": "ok"}); st != 200 {
		t.Fatalf("select revision 2 want 200, got %d", st)
	}
	// withdraw quotation lama tetap bisa untuk merapikan
	if st, _, _ := w.e.Call(t, "POST", "/quotations/"+old+"/withdraw", w.proc.Token, nil); st != 200 {
		t.Fatalf("withdraw lama want 200, got %d", st)
	}

	count := func(q string) int {
		_, _, raw := w.e.Call(t, "GET", "/purchase-requests/"+id+"/quotations"+q, w.proc.Token, nil)
		var p struct{ Items []any }
		_ = json.Unmarshal(raw, &p)
		return len(p.Items)
	}
	if count("") != 2 || count("?revision_no=1") != 1 || count("?revision_no=2") != 1 || count("?status=selected") != 1 {
		t.Fatalf("filter: all=%d r1=%d r2=%d selected=%d", count(""), count("?revision_no=1"), count("?revision_no=2"), count("?status=selected"))
	}
	// PR dibatalkan: tidak menerima quotation baru
	w.e.Call(t, "POST", "/purchase-requests/"+id+"/cancel", w.req.Token, nil)
	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+id+"/quotations", w.proc.Token, map[string]any{"vendor_id": w.vendor(t, "V9"), "items": items(ids2, "1", "1")}); st != 409 {
		t.Fatalf("PR cancelled want 409, got %d", st)
	}
}

func TestTenantIsolationAndDatabaseGuards(t *testing.T) {
	w := newWorld(t, "Quo Tenant A")
	o := newWorld(t, "Quo Tenant B")
	id, ids := w.pr(t, true)
	oid, oids := o.pr(t, true)
	qa := w.quote(t, id, w.vendor(t, "V1"), items(ids, "1", "1"))["id"].(string)
	qb := o.quote(t, oid, o.vendor(t, "V1"), items(oids, "1", "1"))["id"].(string)

	vendorForBody := w.vendor(t, "ZB")
	for _, c := range []struct{ method, path string }{
		{"GET", "/quotations/" + qb}, {"PATCH", "/quotations/" + qb}, {"POST", "/quotations/" + qb + "/select"},
		{"POST", "/quotations/" + qb + "/unselect"}, {"POST", "/quotations/" + qb + "/withdraw"},
		{"GET", "/purchase-requests/" + oid + "/quotations"}, {"POST", "/purchase-requests/" + oid + "/quotations"}, {"GET", "/quotations/x"},
	} {
		if st, _, _ := w.e.Call(t, c.method, c.path, w.proc.Token, map[string]any{"reason": "x", "vendor_id": vendorForBody, "items": items(ids, "1", "1")}); st != 404 {
			t.Fatalf("lintas organisasi %s %s want 404, got %d", c.method, c.path, st)
		}
	}
	_, _, raw := w.e.Call(t, "GET", "/quotations", w.proc.Token, nil)
	if strings.Contains(string(raw), qb) || !strings.Contains(string(raw), qa) {
		t.Fatalf("daftar bocor/tidak lengkap: %s", raw)
	}

	// composite FK: baris quotation tidak boleh merujuk item revision lain, walau lewat SQL langsung
	ctx := context.Background()
	if _, err := w.e.Pool.Exec(ctx, `INSERT INTO quotation_items (organization_id, quotation_id, revision_id, pr_item_id, unit_price)
		SELECT q.organization_id, q.id, q.revision_id, $2::uuid, 1 FROM quotations q WHERE q.id=$1`, qa, oids[0]); err == nil {
		t.Fatal("item PR lain harus ditolak composite FK")
	}
	// tidak boleh dua quotation terpilih pada satu revision, walau lewat SQL langsung
	vb := w.vendor(t, "VB")
	qa2 := w.quote(t, id, vb, items(ids, "1", "1"))["id"].(string)
	if _, err := w.e.Pool.Exec(ctx, `UPDATE quotations SET status='selected', selected_at=now() WHERE id IN ($1,$2)`, qa, qa2); err == nil {
		t.Fatal("dua quotation terpilih harus ditolak unique index")
	}
}

func TestConcurrentSelectionKeepsSingleWinner(t *testing.T) {
	w := newWorld(t, "Quo Race Org")
	id, ids := w.pr(t, true)
	var qs []string
	for _, c := range []string{"A", "B", "C"} {
		qs = append(qs, w.quote(t, id, w.vendor(t, c), items(ids, "1", "1"))["id"].(string))
	}
	var wg sync.WaitGroup
	sts := make([]int, 12)
	for i := range sts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sts[i], _, _ = w.e.Call(t, "POST", "/quotations/"+qs[i%3]+"/select", w.proc.Token, map[string]string{"reason": "race"})
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, st := range sts {
		switch st {
		case 200:
			ok++
		case 409: // quotation yang sudah terpilih oleh request lain tidak dapat dipilih lagi
		default:
			t.Fatalf("status tak terduga: %v", sts)
		}
	}
	if ok < 1 {
		t.Fatalf("minimal satu pemilihan harus berhasil: %v", sts)
	}
	var n int
	_ = w.e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM quotations WHERE purchase_request_id=$1 AND status='selected'`, id).Scan(&n)
	if n != 1 {
		t.Fatalf("harus tepat satu terpilih, got %d", n)
	}
}

func TestListFilterAndPagination(t *testing.T) {
	w := newWorld(t, "Quo List Org")
	id, ids := w.pr(t, true)
	var vendors []string
	for _, c := range []string{"A", "B", "C"} {
		v := w.vendor(t, c)
		vendors = append(vendors, v)
		w.quote(t, id, v, items(ids, "1", "1"))
	}
	var got []string
	cursor := ""
	for i := 0; i < 5; i++ {
		path := "/quotations?limit=2"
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
	if len(got) != 3 {
		t.Fatalf("pagination: %v", got)
	}
	count := func(q string) int {
		_, _, raw := w.e.Call(t, "GET", "/quotations"+q, w.proc.Token, nil)
		var p struct{ Items []any }
		_ = json.Unmarshal(raw, &p)
		return len(p.Items)
	}
	if count("?vendor_id="+vendors[1]) != 1 || count("?purchase_request_id="+id) != 3 || count("?status=withdrawn") != 0 {
		t.Fatal("filter tidak sesuai")
	}
	for _, q := range []string{"?status=zzz", "?vendor_id=x", "?purchase_request_id=x", "?limit=0", "?revision_no=0", "?cursor=%25%25"} {
		if st, _, _ := w.e.Call(t, "GET", "/quotations"+q, w.proc.Token, nil); st != 422 {
			t.Fatalf("%s want 422, got %d", q, st)
		}
	}
}
