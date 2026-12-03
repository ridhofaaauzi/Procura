package department_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/procura/procura/backend/internal/testutil"
)

const migrations = "../../../migrations"

func create(t *testing.T, e *testutil.Env, a testutil.Actor, code, name string) string {
	t.Helper()
	st, m, raw := e.Call(t, "POST", "/departments", a.Token, map[string]any{"code": code, "name": name})
	if st != 201 {
		t.Fatalf("create %s: %d %s", code, st, raw)
	}
	return m["id"].(string)
}

func TestPermissionEnforcement(t *testing.T) {
	e := testutil.New(t, migrations)
	owner := e.Register(t, "Dept Perm Org")
	req := e.Invite(t, owner, "requester") // department.read saja
	admin := e.Invite(t, owner, "admin")   // department.read + manage
	fin := e.Invite(t, owner, "finance")

	id := create(t, e, admin, "IT", "Information Technology")

	if st, _, _ := e.Call(t, "GET", "/departments", "", nil); st != 401 {
		t.Fatalf("tanpa token want 401, got %d", st)
	}
	if st, _, _ := e.Call(t, "GET", "/departments", req.Token, nil); st != 200 {
		t.Fatalf("requester baca want 200, got %d", st)
	}
	if st, _, _ := e.Call(t, "POST", "/departments", req.Token, map[string]string{"code": "X", "name": "X"}); st != 403 {
		t.Fatalf("requester buat want 403, got %d", st)
	}
	if st, _, _ := e.Call(t, "PATCH", "/departments/"+id, fin.Token, map[string]string{"name": "Y"}); st != 403 {
		t.Fatalf("finance ubah want 403, got %d", st)
	}
	// deny override pada department.read menutup akses baca (butuh fitur custom_rbac pada paket Growth)
	e.UpgradeToGrowth(t, owner)
	if st, _, _ := e.Call(t, "PUT", "/members/"+req.Membership+"/overrides/department.read", owner.Token, map[string]string{"effect": "deny"}); st != 204 {
		t.Fatal("deny gagal")
	}
	if st, _, _ := e.Call(t, "GET", "/departments", req.Token, nil); st != 403 {
		t.Fatalf("setelah deny want 403, got %d", st)
	}
}

func TestCreateValidationAndUniqueness(t *testing.T) {
	e := testutil.New(t, migrations)
	a := e.Register(t, "Dept Val Org")
	b := e.Register(t, "Dept Val Org B")

	create(t, e, a, "FIN", "Finance")
	// kode unik per organisasi, tidak peka huruf besar-kecil
	if st, _, _ := e.Call(t, "POST", "/departments", a.Token, map[string]string{"code": "fin", "name": "Dup"}); st != 409 {
		t.Fatalf("kode ganda want 409, got %d", st)
	}
	// organisasi lain boleh memakai kode yang sama
	create(t, e, b, "FIN", "Finance B")

	for name, body := range map[string]map[string]string{
		"kode kosong":          {"code": "  ", "name": "X"},
		"nama kosong":          {"code": "X1", "name": ""},
		"kode terlalu panjang": {"code": strings.Repeat("a", 33), "name": "X"},
		"nama terlalu panjang": {"code": "X2", "name": strings.Repeat("a", 201)},
	} {
		if st, _, _ := e.Call(t, "POST", "/departments", a.Token, body); st != 422 {
			t.Fatalf("%s want 422, got %d", name, st)
		}
	}
	if st, _, _ := e.Call(t, "POST", "/departments", a.Token, map[string]any{"code": "M1", "name": "M", "manager_membership_id": b.Membership}); st != 422 {
		t.Fatalf("manager dari organisasi lain want 422, got %d", st)
	}
}

func TestUpdateStatusManagerAndMembers(t *testing.T) {
	e := testutil.New(t, migrations)
	owner := e.Register(t, "Dept Upd Org")
	mgr := e.Invite(t, owner, "dept_manager")
	id := create(t, e, owner, "OPS", "Operations")

	st, m, raw := e.Call(t, "PATCH", "/departments/"+id, owner.Token, map[string]any{"manager_membership_id": mgr.Membership, "name": " Ops Team "})
	if st != 200 || m["manager_membership_id"] != mgr.Membership || m["name"] != "Ops Team" {
		t.Fatalf("update: %d %s", st, raw)
	}
	// field yang tidak dikirim tidak berubah; null mengosongkan manajer
	st, m, _ = e.Call(t, "PATCH", "/departments/"+id, owner.Token, map[string]any{"status": "inactive"})
	if st != 200 || m["manager_membership_id"] != mgr.Membership || m["status"] != "inactive" {
		t.Fatalf("patch status: %d %v", st, m)
	}
	st, m, _ = e.Call(t, "PATCH", "/departments/"+id, owner.Token, map[string]any{"manager_membership_id": nil})
	if st != 200 || m["manager_membership_id"] != nil {
		t.Fatalf("kosongkan manajer: %d %v", st, m)
	}
	if st, _, _ := e.Call(t, "PATCH", "/departments/"+id, owner.Token, map[string]any{"status": "deleted"}); st != 422 {
		t.Fatalf("status tidak valid want 422, got %d", st)
	}

	// anggota: idempoten, muncul di detail, bisa dikeluarkan
	for i := 0; i < 2; i++ {
		if st, _, raw := e.Call(t, "PUT", "/departments/"+id+"/members/"+mgr.Membership, owner.Token, nil); st != 204 {
			t.Fatalf("tambah anggota: %d %s", st, raw)
		}
	}
	_, _, raw = e.Call(t, "GET", "/departments/"+id, owner.Token, nil)
	var detail struct {
		Members []struct {
			MembershipID string `json:"membership_id"`
		} `json:"members"`
	}
	_ = json.Unmarshal(raw, &detail)
	if len(detail.Members) != 1 || detail.Members[0].MembershipID != mgr.Membership {
		t.Fatalf("detail anggota: %s", raw)
	}
	if st, _, _ := e.Call(t, "DELETE", "/departments/"+id+"/members/"+mgr.Membership, owner.Token, nil); st != 204 {
		t.Fatalf("keluarkan anggota want 204, got %d", st)
	}
	if st, _, _ := e.Call(t, "DELETE", "/departments/"+id+"/members/"+mgr.Membership, owner.Token, nil); st != 404 {
		t.Fatalf("keluarkan lagi want 404, got %d", st)
	}
}

func TestTenantIsolation(t *testing.T) {
	e := testutil.New(t, migrations)
	a := e.Register(t, "Dept Tenant A")
	b := e.Register(t, "Dept Tenant B")
	bDept := create(t, e, b, "SECRET", "Milik B")
	aDept := create(t, e, a, "MINE", "Milik A")

	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/departments/" + bDept, nil},
		{"PATCH", "/departments/" + bDept, map[string]string{"name": "hack"}},
		{"PUT", "/departments/" + bDept + "/members/" + a.Membership, nil},
		{"DELETE", "/departments/" + bDept + "/members/" + b.Membership, nil},
		{"GET", "/departments/bukan-uuid", nil},
	} {
		if st, _, _ := e.Call(t, c.method, c.path, a.Token, c.body); st != 404 {
			t.Fatalf("%s %s want 404, got %d", c.method, c.path, st)
		}
	}
	// membership organisasi lain tidak bisa dimasukkan ke departemen sendiri
	if st, _, _ := e.Call(t, "PUT", "/departments/"+aDept+"/members/"+b.Membership, a.Token, nil); st != 404 {
		t.Fatalf("anggota lintas organisasi want 404, got %d", st)
	}
	// daftar hanya berisi departemen sendiri
	_, _, raw := e.Call(t, "GET", "/departments", a.Token, nil)
	if strings.Contains(string(raw), "SECRET") {
		t.Fatalf("daftar bocor: %s", raw)
	}
}

func TestListFilterAndPagination(t *testing.T) {
	e := testutil.New(t, migrations)
	a := e.Register(t, "Dept List Org")
	for _, c := range []string{"A1", "B2", "C3"} {
		create(t, e, a, c, "Dept "+c)
	}
	id := create(t, e, a, "D4", "Dept D4")
	e.Call(t, "PATCH", "/departments/"+id, a.Token, map[string]string{"status": "inactive"})

	type page struct {
		Items []struct {
			Code string `json:"code"`
		} `json:"items"`
		NextCursor string `json:"next_cursor"`
	}
	var codes []string
	cursor := ""
	for i := 0; i < 5; i++ {
		path := "/departments?limit=2"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		_, _, raw := e.Call(t, "GET", path, a.Token, nil)
		var p page
		_ = json.Unmarshal(raw, &p)
		for _, it := range p.Items {
			codes = append(codes, it.Code)
		}
		if cursor = p.NextCursor; cursor == "" {
			break
		}
	}
	if strings.Join(codes, ",") != "A1,B2,C3,D4" {
		t.Fatalf("pagination: %v", codes)
	}
	_, _, raw := e.Call(t, "GET", "/departments?status=inactive", a.Token, nil)
	var p page
	_ = json.Unmarshal(raw, &p)
	if len(p.Items) != 1 || p.Items[0].Code != "D4" {
		t.Fatalf("filter status: %s", raw)
	}
	_, _, raw = e.Call(t, "GET", "/departments?q=c3", a.Token, nil)
	p = page{}
	_ = json.Unmarshal(raw, &p)
	if len(p.Items) != 1 || p.Items[0].Code != "C3" {
		t.Fatalf("filter q: %s", raw)
	}
	if st, _, _ := e.Call(t, "GET", "/departments?cursor=%25%25", a.Token, nil); st != 422 {
		t.Fatalf("cursor rusak want 422, got %d", st)
	}
	if st, _, _ := e.Call(t, "GET", "/departments?status=zzz", a.Token, nil); st != 422 {
		t.Fatalf("status filter rusak want 422, got %d", st)
	}
}

func TestAuditTrail(t *testing.T) {
	e := testutil.New(t, migrations)
	a := e.Register(t, "Dept Audit Org")
	id := create(t, e, a, "AUD", "Audit")
	e.Call(t, "PATCH", "/departments/"+id, a.Token, map[string]string{"name": "Audit 2"})
	e.Call(t, "PUT", "/departments/"+id+"/members/"+a.Membership, a.Token, nil)
	e.Call(t, "DELETE", "/departments/"+id+"/members/"+a.Membership, a.Token, nil)
	// PATCH tanpa perubahan tidak mencatat audit
	e.Call(t, "PATCH", "/departments/"+id, a.Token, map[string]string{"name": "Audit 2"})

	_, _, raw := e.Call(t, "GET", "/audit-logs?entity_type=department&entity_id="+id, a.Token, nil)
	var p struct {
		Items []struct {
			Action string `json:"action"`
		} `json:"items"`
	}
	_ = json.Unmarshal(raw, &p)
	got := map[string]int{}
	for _, it := range p.Items {
		got[it.Action]++
	}
	for _, act := range []string{"department.create", "department.update", "department.member_add", "department.member_remove"} {
		if got[act] != 1 {
			t.Fatalf("audit %s = %d, want 1 (semua: %v)", act, got[act], got)
		}
	}
}
