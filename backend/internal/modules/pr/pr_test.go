package pr_test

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

type world struct {
	e     *testutil.Env
	owner testutil.Actor
	req   testutil.Actor // requester, anggota dept
	dept  string
}

func newWorld(t *testing.T, org string) *world {
	t.Helper()
	e := testutil.New(t, migrations)
	w := &world{e: e, owner: e.Register(t, org)}
	w.req = e.Invite(t, w.owner, "requester")
	w.dept = w.newDept(t, "OPS", w.req)
	// Submit membutuhkan workflow: satu stage dengan satu approver khusus (bukan peserta tes lain).
	approver := e.Invite(t, w.owner, "dept_manager")
	st, _, raw := e.Call(t, "PUT", "/workflows/default", w.owner.Token, map[string]any{"stages": []map[string]any{
		{"name": "Manajer", "approvers": []map[string]any{{"type": "membership", "membership_id": approver.Membership}}}}})
	if st != 200 {
		t.Fatalf("workflow: %d %s", st, raw)
	}
	return w
}

func (w *world) newDept(t *testing.T, code string, members ...testutil.Actor) string {
	t.Helper()
	st, m, raw := w.e.Call(t, "POST", "/departments", w.owner.Token, map[string]string{"code": code, "name": "Dept " + code})
	if st != 201 {
		t.Fatalf("dept: %d %s", st, raw)
	}
	id := m["id"].(string)
	for _, a := range members {
		if st, _, raw := w.e.Call(t, "PUT", "/departments/"+id+"/members/"+a.Membership, w.owner.Token, nil); st != 204 {
			t.Fatalf("member: %d %s", st, raw)
		}
	}
	return id
}

func items() []map[string]any {
	return []map[string]any{
		{"description": "Laptop", "quantity": 2, "unit": "unit", "unit_price": "1500000.50"},
		{"description": "Kertas A4", "quantity": "3.5", "unit": "rim", "unit_price": 100, "notes": "80 gsm"},
	}
}

func (w *world) create(t *testing.T, a testutil.Actor, body map[string]any) (int, map[string]any, []byte) {
	t.Helper()
	return w.e.Call(t, "POST", "/purchase-requests", a.Token, body)
}

func (w *world) draft(t *testing.T, a testutil.Actor, withItems bool) string {
	t.Helper()
	body := map[string]any{"department_id": w.dept, "title": "Pengadaan Q1"}
	if withItems {
		body["items"] = items()
	}
	st, m, raw := w.create(t, a, body)
	if st != 201 {
		t.Fatalf("create: %d %s", st, raw)
	}
	return m["id"].(string)
}

func TestCreateAndValidation(t *testing.T) {
	w := newWorld(t, "PR Create Org")

	st, m, raw := w.create(t, w.req, map[string]any{
		"department_id": w.dept, "title": " Pengadaan Q1 ", "justification": "Untuk tim baru", "needed_by": "2026-12-31", "items": items()})
	if st != 201 || m["status"] != "draft" || m["number"] != nil || m["title"] != "Pengadaan Q1" ||
		m["total_amount"] != "3000351.00" || m["current_revision_no"] != float64(1) || m["department_name"] != "Dept OPS" || m["needed_by"] != "2026-12-31" {
		t.Fatalf("create: %d %s", st, raw)
	}
	rev := m["revision"].(map[string]any)
	its := rev["items"].([]any)
	if len(its) != 2 || its[0].(map[string]any)["line_total"] != "3000001.00" || its[1].(map[string]any)["quantity"] != "3.500" ||
		its[1].(map[string]any)["line_total"] != "350.00" || its[1].(map[string]any)["notes"] != "80 gsm" {
		t.Fatalf("items: %s", raw)
	}

	// departemen: bukan anggota, tidak ada, org lain, nonaktif, bukan uuid
	notMember := w.newDept(t, "FIN") // req bukan anggota
	inactive := w.newDept(t, "OLD", w.req)
	w.e.Call(t, "PATCH", "/departments/"+inactive, w.owner.Token, map[string]string{"status": "inactive"})
	for name, dept := range map[string]string{
		"bukan anggota": notMember, "nonaktif": inactive, "tidak ada": "00000000-0000-4000-8000-000000000000", "bukan uuid": "x", "kosong": "",
	} {
		if st, _, raw := w.create(t, w.req, map[string]any{"department_id": dept, "title": "X"}); st != 422 {
			t.Fatalf("departemen %s want 422, got %d %s", name, st, raw)
		}
	}

	tooMany := make([]map[string]any, 201)
	for i := range tooMany {
		tooMany[i] = items()[0]
	}
	bad := map[string]map[string]any{
		"judul kosong":      {"title": "  "},
		"judul kepanjangan": {"title": strings.Repeat("a", 201)},
		"tanggal salah":     {"title": "X", "needed_by": "31-12-2026"},
		"item tanpa desk":   {"title": "X", "items": []map[string]any{{"description": "", "quantity": 1, "unit": "u", "unit_price": 1}}},
		"qty nol":           {"title": "X", "items": []map[string]any{{"description": "a", "quantity": 0, "unit": "u", "unit_price": 1}}},
		"qty 4 desimal":     {"title": "X", "items": []map[string]any{{"description": "a", "quantity": "1.2345", "unit": "u", "unit_price": 1}}},
		"harga negatif":     {"title": "X", "items": []map[string]any{{"description": "a", "quantity": 1, "unit": "u", "unit_price": -1}}},
		"harga hilang":      {"title": "X", "items": []map[string]any{{"description": "a", "quantity": 1, "unit": "u"}}},
		"201 item":          {"title": "X", "items": tooMany},
	}
	for name, body := range bad {
		body["department_id"] = w.dept
		if st, _, raw := w.create(t, w.req, body); st != 422 {
			t.Fatalf("%s want 422, got %d %s", name, st, raw)
		}
	}

	// permission: finance bisa membaca semua PR tetapi tidak punya pr.create
	fin := w.e.Invite(t, w.owner, "finance")
	if st, _, _ := w.create(t, fin, map[string]any{"department_id": w.dept, "title": "X"}); st != 403 {
		t.Fatalf("finance buat want 403, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "GET", "/purchase-requests", "", nil); st != 401 {
		t.Fatalf("tanpa token want 401, got %d", st)
	}
}

func TestEditDraftAndReplaceItems(t *testing.T) {
	w := newWorld(t, "PR Edit Org")
	id := w.draft(t, w.req, true)
	d2 := w.newDept(t, "LOG", w.req)
	foreign := w.newDept(t, "HR")

	st, m, raw := w.e.Call(t, "PATCH", "/purchase-requests/"+id, w.req.Token, map[string]any{
		"title": "Judul Baru", "justification": "alasan", "needed_by": "2027-01-15", "department_id": d2})
	if st != 200 || m["title"] != "Judul Baru" || m["department_id"] != d2 || m["needed_by"] != "2027-01-15" ||
		m["revision"].(map[string]any)["justification"] != "alasan" {
		t.Fatalf("patch: %d %s", st, raw)
	}
	// tidak dikirim = tidak berubah; kosong = menghapus
	st, m, _ = w.e.Call(t, "PATCH", "/purchase-requests/"+id, w.req.Token, map[string]any{"needed_by": "", "justification": ""})
	if st != 200 || m["needed_by"] != nil || m["title"] != "Judul Baru" || m["revision"].(map[string]any)["justification"] != nil {
		t.Fatalf("patch kosong: %d %v", st, m)
	}
	if st, _, _ := w.e.Call(t, "PATCH", "/purchase-requests/"+id, w.req.Token, map[string]any{"department_id": foreign}); st != 422 {
		t.Fatalf("pindah ke departemen non-anggota want 422, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "PATCH", "/purchase-requests/"+id, w.req.Token, map[string]any{"title": ""}); st != 422 {
		t.Fatalf("judul kosong want 422, got %d", st)
	}

	st, m, raw = w.e.Call(t, "PUT", "/purchase-requests/"+id+"/items", w.req.Token, map[string]any{"items": []map[string]any{
		{"description": "Monitor", "quantity": 4, "unit": "unit", "unit_price": "2000000"}}})
	its := m["revision"].(map[string]any)["items"].([]any)
	if st != 200 || len(its) != 1 || m["total_amount"] != "8000000.00" || its[0].(map[string]any)["line_no"] != float64(1) {
		t.Fatalf("replace: %d %s", st, raw)
	}
	// item yang tidak valid tidak boleh menghapus item lama (atomik)
	if st, _, _ := w.e.Call(t, "PUT", "/purchase-requests/"+id+"/items", w.req.Token, map[string]any{"items": []map[string]any{
		{"description": "ok", "quantity": 1, "unit": "u", "unit_price": 1}, {"description": "", "quantity": 1, "unit": "u", "unit_price": 1}}}); st != 422 {
		t.Fatalf("want 422, got %d", st)
	}
	if _, m, _ := w.e.Call(t, "GET", "/purchase-requests/"+id, w.req.Token, nil); m["total_amount"] != "8000000.00" {
		t.Fatalf("item lama harus utuh: %v", m["total_amount"])
	}
}

func TestSubmitFreezesRevision(t *testing.T) {
	w := newWorld(t, "PR Submit Org")
	empty := w.draft(t, w.req, false)
	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+empty+"/submit", w.req.Token, nil); st != 422 {
		t.Fatalf("submit tanpa item want 422, got %d", st)
	}

	id := w.draft(t, w.req, true)
	st, m, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/submit", w.req.Token, nil)
	wantNo := fmt.Sprintf("PR-%d-00001", time.Now().UTC().Year())
	if st != 200 || m["status"] != "in_approval" || m["number"] != wantNo || m["submitted_at"] == nil ||
		m["revision"].(map[string]any)["submitted_at"] == nil {
		t.Fatalf("submit: %d %s", st, raw)
	}
	// setelah submit: tidak bisa diubah, diganti itemnya, atau disubmit ulang
	for _, c := range []struct{ method, path string }{
		{"PATCH", "/purchase-requests/" + id}, {"PUT", "/purchase-requests/" + id + "/items"}, {"POST", "/purchase-requests/" + id + "/submit"},
	} {
		if st, _, _ := w.e.Call(t, c.method, c.path, w.req.Token, map[string]any{"title": "x", "items": items()}); st != 409 {
			t.Fatalf("%s %s want 409, got %d", c.method, c.path, st)
		}
	}
	// pagar database: revision dan item yang dibekukan tidak bisa diubah walau lewat SQL langsung
	ctx := context.Background()
	for name, q := range map[string]string{
		"update item":     `UPDATE pr_items SET quantity=99 WHERE organization_id=$1`,
		"delete item":     `DELETE FROM pr_items WHERE organization_id=$1`,
		"insert item":     `INSERT INTO pr_items (organization_id, revision_id, line_no, description, quantity, unit, unit_price) SELECT $1, id, 99, 'x', 1, 'u', 1 FROM pr_revisions WHERE organization_id=$1`,
		"update revision": `UPDATE pr_revisions SET title='hack' WHERE organization_id=$1`,
		"delete revision": `DELETE FROM pr_revisions WHERE organization_id=$1`,
	} {
		if _, err := w.e.Pool.Exec(ctx, q, w.owner.Org); err == nil || !strings.Contains(err.Error(), "immutable") {
			t.Fatalf("%s harus ditolak trigger, got %v", name, err)
		}
	}

	// revision dapat dibaca; nomor revision lain tidak ada
	st, m, raw = w.e.Call(t, "GET", "/purchase-requests/"+id+"/revisions/1", w.req.Token, nil)
	if st != 200 || len(m["items"].([]any)) != 2 || m["total_amount"] != "3000351.00" {
		t.Fatalf("revision 1: %d %s", st, raw)
	}
	for _, p := range []string{"/revisions/2", "/revisions/0", "/revisions/abc"} {
		if st, _, _ := w.e.Call(t, "GET", "/purchase-requests/"+id+p, w.req.Token, nil); st != 404 {
			t.Fatalf("%s want 404, got %d", p, st)
		}
	}

	// timeline dari audit trail
	_, _, raw = w.e.Call(t, "GET", "/purchase-requests/"+id+"/timeline", w.req.Token, nil)
	var tl struct {
		Events []struct {
			Action    string `json:"action"`
			ActorName string `json:"actor_name"`
		} `json:"events"`
	}
	_ = json.Unmarshal(raw, &tl)
	if len(tl.Events) != 3 || tl.Events[0].Action != "pr.create" || tl.Events[1].Action != "pr.submit" || tl.Events[2].Action != "pr.approval_start" || tl.Events[0].ActorName != "requester" {
		t.Fatalf("timeline: %s", raw)
	}
}

func TestNumberingConcurrentGapless(t *testing.T) {
	w := newWorld(t, "PR Number Org")
	const n = 10
	ids := make([]string, n)
	for i := range ids {
		ids[i] = w.draft(t, w.req, true)
	}
	numbers := make([]string, n)
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			st, m, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/submit", w.req.Token, nil)
			if st != 200 {
				t.Errorf("submit: %d %s", st, raw)
				return
			}
			numbers[i] = m["number"].(string)
		}(i, id)
	}
	wg.Wait()
	sort.Strings(numbers)
	year := time.Now().UTC().Year()
	for i, got := range numbers {
		if want := fmt.Sprintf("PR-%d-%05d", year, i+1); got != want {
			t.Fatalf("nomor harus berurutan tanpa celah dan unik: %v", numbers)
		}
	}
	// organisasi lain punya urutan sendiri
	w2 := newWorld(t, "PR Number Org 2")
	id := w2.draft(t, w2.req, true)
	if _, m, _ := w2.e.Call(t, "POST", "/purchase-requests/"+id+"/submit", w2.req.Token, nil); m["number"] != fmt.Sprintf("PR-%d-00001", year) {
		t.Fatalf("urutan per organisasi: %v", m["number"])
	}
	// draft yang ditinggalkan tidak memakai nomor
	w.draft(t, w.req, true)
	id = w.draft(t, w.req, true)
	if _, m, _ := w.e.Call(t, "POST", "/purchase-requests/"+id+"/submit", w.req.Token, nil); m["number"] != fmt.Sprintf("PR-%d-%05d", year, n+1) {
		t.Fatalf("draft ditinggalkan tidak boleh memakai nomor: %v", m["number"])
	}
}

func TestCancel(t *testing.T) {
	w := newWorld(t, "PR Cancel Org")

	d := w.draft(t, w.req, true)
	st, m, raw := w.e.Call(t, "POST", "/purchase-requests/"+d+"/cancel", w.req.Token, map[string]string{"reason": "tidak jadi"})
	if st != 200 || m["status"] != "cancelled" || m["number"] != nil {
		t.Fatalf("cancel draft: %d %s", st, raw)
	}
	for _, c := range []struct{ method, path string }{
		{"POST", "/cancel"}, {"POST", "/submit"}, {"PATCH", ""}, {"PUT", "/items"},
	} {
		if st, _, _ := w.e.Call(t, c.method, "/purchase-requests/"+d+c.path, w.req.Token, map[string]any{"title": "x", "items": items()}); st != 409 {
			t.Fatalf("setelah cancel %s %s want 409, got %d", c.method, c.path, st)
		}
	}

	// dari in_approval, tanpa body; nomor tetap tercatat
	s := w.draft(t, w.req, true)
	w.e.Call(t, "POST", "/purchase-requests/"+s+"/submit", w.req.Token, nil)
	st, m, raw = w.e.Call(t, "POST", "/purchase-requests/"+s+"/cancel", w.req.Token, nil)
	if st != 200 || m["status"] != "cancelled" || m["number"] == nil {
		t.Fatalf("cancel in_approval: %d %s", st, raw)
	}
	_, _, raw = w.e.Call(t, "GET", "/purchase-requests/"+d+"/timeline", w.req.Token, nil)
	if !strings.Contains(string(raw), "tidak jadi") || !strings.Contains(string(raw), "pr.cancel") {
		t.Fatalf("alasan harus tercatat di audit: %s", raw)
	}

	// approved boleh dibatalkan selama belum ada PO terbit (TBD-04, 1 Des 2026); disimulasikan lewat SQL tanpa reservation
	// (pelepasan reservation dan PO diuji di paket po)
	a := w.draft(t, w.req, true)
	w.e.Call(t, "POST", "/purchase-requests/"+a+"/submit", w.req.Token, nil)
	if _, err := w.e.Pool.Exec(context.Background(), `UPDATE purchase_requests SET status='approved' WHERE id=$1`, a); err != nil {
		t.Fatal(err)
	}
	if st, m, raw := w.e.Call(t, "POST", "/purchase-requests/"+a+"/cancel", w.req.Token, nil); st != 200 || m["status"] != "cancelled" {
		t.Fatalf("cancel approved want 200 cancelled, got %d %s", st, raw)
	}
	// rejected boleh dibatalkan
	r := w.draft(t, w.req, true)
	w.e.Call(t, "POST", "/purchase-requests/"+r+"/submit", w.req.Token, nil)
	_, _ = w.e.Pool.Exec(context.Background(), `UPDATE purchase_requests SET status='rejected' WHERE id=$1`, r)
	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+r+"/cancel", w.req.Token, nil); st != 200 {
		t.Fatalf("cancel rejected want 200, got %d", st)
	}
}

func TestVisibilityOwnershipAndTenantIsolation(t *testing.T) {
	w := newWorld(t, "PR Vis Org")
	req2 := w.e.Invite(t, w.owner, "requester")
	fin := w.e.Invite(t, w.owner, "finance")      // pr.read + pr.read_all, tanpa pr.create
	mgr := w.e.Invite(t, w.owner, "dept_manager") // pr.read saja
	id := w.draft(t, w.req, true)

	// sesama requester tidak melihat PR orang lain: 404 untuk baca maupun ubah
	for _, c := range []struct{ method, path string }{
		{"GET", ""}, {"GET", "/timeline"}, {"GET", "/revisions/1"}, {"PATCH", ""}, {"PUT", "/items"}, {"POST", "/submit"}, {"POST", "/cancel"},
	} {
		if st, _, _ := w.e.Call(t, c.method, "/purchase-requests/"+id+c.path, req2.Token, map[string]any{"title": "x", "items": items()}); st != 404 {
			t.Fatalf("requester lain %s %s want 404, got %d", c.method, c.path, st)
		}
	}
	// pr.read_all boleh melihat tetapi tidak mengubah (403); dept_manager tanpa read_all tidak melihat (404)
	if st, _, _ := w.e.Call(t, "GET", "/purchase-requests/"+id, fin.Token, nil); st != 200 {
		t.Fatalf("finance baca want 200, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "GET", "/purchase-requests/"+id, mgr.Token, nil); st != 404 {
		t.Fatalf("dept_manager baca want 404, got %d", st)
	}
	// owner punya pr.create dan pr.read_all, tetapi bukan pemohon: tidak boleh mengubah
	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+id+"/cancel", w.owner.Token, nil); st != 403 {
		t.Fatalf("owner bukan pemohon want 403, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "GET", "/purchase-requests/"+id, w.owner.Token, nil); st != 200 {
		t.Fatalf("owner baca want 200, got %d", st)
	}

	list := func(a testutil.Actor, q string) []string {
		_, _, raw := w.e.Call(t, "GET", "/purchase-requests"+q, a.Token, nil)
		var p struct {
			Items []struct{ ID string } `json:"items"`
		}
		_ = json.Unmarshal(raw, &p)
		ids := []string{}
		for _, it := range p.Items {
			ids = append(ids, it.ID)
		}
		return ids
	}
	if got := list(req2, ""); len(got) != 0 {
		t.Fatalf("requester lain tidak boleh melihat apa pun: %v", got)
	}
	if got := list(w.req, ""); len(got) != 1 || got[0] != id {
		t.Fatalf("pemohon melihat miliknya: %v", got)
	}
	if got := list(fin, ""); len(got) != 1 {
		t.Fatalf("finance melihat semua: %v", got)
	}
	if got := list(fin, "?mine=true"); len(got) != 0 {
		t.Fatalf("mine=true mempersempit: %v", got)
	}
	if got := list(mgr, ""); len(got) != 0 {
		t.Fatalf("dept_manager hanya miliknya: %v", got)
	}

	// organisasi lain
	other := newWorld(t, "PR Vis Org B")
	for _, c := range []struct{ method, path string }{{"GET", ""}, {"PATCH", ""}, {"POST", "/submit"}, {"GET", "/timeline"}} {
		if st, _, _ := w.e.Call(t, c.method, "/purchase-requests/"+id+c.path, other.req.Token, map[string]any{"title": "x"}); st != 404 {
			t.Fatalf("lintas organisasi %s %s want 404, got %d", c.method, c.path, st)
		}
	}
	if st, _, _ := w.e.Call(t, "GET", "/purchase-requests/bukan-uuid", w.req.Token, nil); st != 404 {
		t.Fatalf("bukan uuid want 404, got %d", st)
	}
	// departemen organisasi lain tidak bisa dipakai
	if st, _, _ := w.create(t, w.req, map[string]any{"department_id": other.dept, "title": "X"}); st != 422 {
		t.Fatalf("departemen lintas organisasi want 422, got %d", st)
	}
	// deny pr.read menutup akses baca walau pr.create masih ada (RequireAny; butuh custom_rbac pada paket Growth)
	w.e.UpgradeToGrowth(t, w.owner)
	w.e.Call(t, "PUT", "/members/"+w.req.Membership+"/overrides/pr.read", w.owner.Token, map[string]string{"effect": "deny"})
	if st, _, _ := w.e.Call(t, "GET", "/purchase-requests", w.req.Token, nil); st != 403 {
		t.Fatalf("setelah deny pr.read want 403, got %d", st)
	}
}

func TestListFilterAndPagination(t *testing.T) {
	w := newWorld(t, "PR List Org")
	var created []string
	for i := 0; i < 5; i++ {
		_, m, _ := w.create(t, w.req, map[string]any{"department_id": w.dept, "title": fmt.Sprintf("Paket %d", i), "items": items()})
		created = append(created, m["id"].(string))
	}
	w.e.Call(t, "POST", "/purchase-requests/"+created[0]+"/submit", w.req.Token, nil)

	var got []string
	cursor := ""
	for i := 0; i < 6; i++ {
		path := "/purchase-requests?limit=2"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		_, _, raw := w.e.Call(t, "GET", path, w.req.Token, nil)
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
	if len(got) != 5 {
		t.Fatalf("pagination: %v", got)
	}
	for i := range got { // terbaru dulu
		if got[i] != created[4-i] {
			t.Fatalf("urutan salah: %v vs %v", got, created)
		}
	}
	count := func(q string) int {
		_, _, raw := w.e.Call(t, "GET", "/purchase-requests"+q, w.req.Token, nil)
		var p struct{ Items []any }
		_ = json.Unmarshal(raw, &p)
		return len(p.Items)
	}
	if n := count("?status=in_approval"); n != 1 {
		t.Fatalf("filter status: %d", n)
	}
	if n := count("?status=draft"); n != 4 {
		t.Fatalf("filter draft: %d", n)
	}
	if n := count("?q=paket%203"); n != 1 {
		t.Fatalf("filter q judul: %d", n)
	}
	if n := count("?q=PR-" + fmt.Sprint(time.Now().UTC().Year())); n != 1 {
		t.Fatalf("filter q nomor: %d", n)
	}
	if n := count("?q=%25"); n != 0 {
		t.Fatalf("wildcard harus literal: %d", n)
	}
	if n := count("?department_id=" + w.dept); n != 5 {
		t.Fatalf("filter departemen: %d", n)
	}
	for _, q := range []string{"?status=zzz", "?department_id=x", "?mine=maybe", "?limit=0", "?cursor=%25%25"} {
		if st, _, _ := w.e.Call(t, "GET", "/purchase-requests"+q, w.req.Token, nil); st != 422 {
			t.Fatalf("%s want 422, got %d", q, st)
		}
	}
}
