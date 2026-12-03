package vendor_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/procura/procura/backend/internal/testutil"
)

const migrations = "../../../migrations"

func create(t *testing.T, e *testutil.Env, a testutil.Actor, body map[string]any) string {
	t.Helper()
	st, m, raw := e.Call(t, "POST", "/vendors", a.Token, body)
	if st != 201 {
		t.Fatalf("create: %d %s", st, raw)
	}
	return m["id"].(string)
}

func TestPermissionEnforcement(t *testing.T) {
	e := testutil.New(t, migrations)
	owner := e.Register(t, "Vendor Perm Org")
	req := e.Invite(t, owner, "requester")    // vendor.read saja
	proc := e.Invite(t, owner, "procurement") // read + manage
	fin := e.Invite(t, owner, "finance")      // tanpa vendor.*

	id := create(t, e, proc, map[string]any{"code": "V1", "name": "PT Maju"})

	if st, _, _ := e.Call(t, "GET", "/vendors", "", nil); st != 401 {
		t.Fatalf("tanpa token want 401, got %d", st)
	}
	if st, _, _ := e.Call(t, "GET", "/vendors/"+id, req.Token, nil); st != 200 {
		t.Fatalf("requester baca want 200, got %d", st)
	}
	if st, _, _ := e.Call(t, "POST", "/vendors", req.Token, map[string]string{"code": "X", "name": "X"}); st != 403 {
		t.Fatalf("requester buat want 403, got %d", st)
	}
	if st, _, _ := e.Call(t, "PATCH", "/vendors/"+id, req.Token, map[string]string{"name": "Y"}); st != 403 {
		t.Fatalf("requester ubah want 403, got %d", st)
	}
	if st, _, _ := e.Call(t, "GET", "/vendors", fin.Token, nil); st != 403 {
		t.Fatalf("finance baca want 403, got %d", st)
	}
	// grant override memberi akses baca (butuh fitur custom_rbac pada paket Growth)
	e.UpgradeToGrowth(t, owner)
	if st, _, _ := e.Call(t, "PUT", "/members/"+fin.Membership+"/overrides/vendor.read", owner.Token, map[string]string{"effect": "grant"}); st != 204 {
		t.Fatal("grant gagal")
	}
	if st, _, _ := e.Call(t, "GET", "/vendors", fin.Token, nil); st != 200 {
		t.Fatalf("setelah grant want 200, got %d", st)
	}
}

func TestCreateValidationAndUniqueness(t *testing.T) {
	e := testutil.New(t, migrations)
	a := e.Register(t, "Vendor Val Org")
	b := e.Register(t, "Vendor Val Org B")

	st, m, raw := e.Call(t, "POST", "/vendors", a.Token, map[string]any{
		"code": " V1 ", "name": " PT Satu ", "tax_id": "01.234", "email": "sales@satu.co.id", "contact_name": "Budi", "notes": ""})
	if st != 201 || m["code"] != "V1" || m["name"] != "PT Satu" || m["status"] != "active" || m["notes"] != nil {
		t.Fatalf("create: %d %s", st, raw)
	}
	for name, body := range map[string]map[string]any{
		"kode ganda (beda huruf)": {"code": "v1", "name": "Lain"},
		"npwp ganda":              {"code": "V2", "name": "Lain", "tax_id": "01.234"},
	} {
		if st, _, _ := e.Call(t, "POST", "/vendors", a.Token, body); st != 409 {
			t.Fatalf("%s want 409, got %d", name, st)
		}
	}
	// npwp kosong tidak dianggap duplikat
	create(t, e, a, map[string]any{"code": "V3", "name": "Tanpa NPWP 1", "tax_id": ""})
	create(t, e, a, map[string]any{"code": "V4", "name": "Tanpa NPWP 2"})
	// organisasi lain bebas memakai kode dan NPWP yang sama
	create(t, e, b, map[string]any{"code": "V1", "name": "PT Satu B", "tax_id": "01.234"})

	for name, body := range map[string]map[string]any{
		"kode kosong":          {"code": "", "name": "X"},
		"nama kosong":          {"code": "X1", "name": " "},
		"kode kepanjangan":     {"code": strings.Repeat("a", 33), "name": "X"},
		"email salah":          {"code": "X2", "name": "X", "email": "bukan-email"},
		"email berformat nama": {"code": "X3", "name": "X", "email": "Budi <b@x.co>"},
	} {
		if st, _, _ := e.Call(t, "POST", "/vendors", a.Token, body); st != 422 {
			t.Fatalf("%s want 422, got %d", name, st)
		}
	}
}

func TestUpdateAndStatus(t *testing.T) {
	e := testutil.New(t, migrations)
	a := e.Register(t, "Vendor Upd Org")
	id := create(t, e, a, map[string]any{"code": "U1", "name": "Awal", "phone": "0812", "tax_id": "99"})
	other := create(t, e, a, map[string]any{"code": "U2", "name": "Kedua", "tax_id": "88"})

	st, m, raw := e.Call(t, "PATCH", "/vendors/"+id, a.Token, map[string]any{"name": "Baru", "phone": "", "status": "blocked"})
	if st != 200 || m["name"] != "Baru" || m["phone"] != nil || m["status"] != "blocked" || m["tax_id"] != "99" {
		t.Fatalf("patch: %d %s", st, raw)
	}
	if st, _, _ := e.Call(t, "PATCH", "/vendors/"+id, a.Token, map[string]any{"status": "archived"}); st != 422 {
		t.Fatalf("status salah want 422, got %d", st)
	}
	if st, _, _ := e.Call(t, "PATCH", "/vendors/"+id, a.Token, map[string]any{"name": ""}); st != 422 {
		t.Fatalf("nama kosong want 422, got %d", st)
	}
	if st, _, _ := e.Call(t, "PATCH", "/vendors/"+other, a.Token, map[string]any{"tax_id": "99"}); st != 409 {
		t.Fatalf("npwp bentrok want 409, got %d", st)
	}
	// vendor blocked tetap terbaca; filter status bekerja
	_, _, raw = e.Call(t, "GET", "/vendors?status=blocked", a.Token, nil)
	var p struct {
		Items []struct{ Code string } `json:"items"`
	}
	_ = json.Unmarshal(raw, &p)
	if len(p.Items) != 1 || p.Items[0].Code != "U1" {
		t.Fatalf("filter blocked: %s", raw)
	}
}

func TestTenantIsolation(t *testing.T) {
	e := testutil.New(t, migrations)
	a := e.Register(t, "Vendor Tenant A")
	b := e.Register(t, "Vendor Tenant B")
	bID := create(t, e, b, map[string]any{"code": "SECRET", "name": "Milik B", "tax_id": "777"})
	create(t, e, a, map[string]any{"code": "MINE", "name": "Milik A"})

	for _, c := range []struct{ method, path string }{
		{"GET", "/vendors/" + bID}, {"PATCH", "/vendors/" + bID}, {"GET", "/vendors/bukan-uuid"},
	} {
		if st, _, _ := e.Call(t, c.method, c.path, a.Token, map[string]string{"name": "hack"}); st != 404 {
			t.Fatalf("%s %s want 404, got %d", c.method, c.path, st)
		}
	}
	_, _, raw := e.Call(t, "GET", "/vendors?q=777", a.Token, nil)
	if strings.Contains(string(raw), "SECRET") {
		t.Fatalf("pencarian bocor: %s", raw)
	}
	_, _, raw = e.Call(t, "GET", "/vendors", a.Token, nil)
	if strings.Contains(string(raw), "SECRET") {
		t.Fatalf("daftar bocor: %s", raw)
	}
}

func TestListPaginationAndSearch(t *testing.T) {
	e := testutil.New(t, migrations)
	a := e.Register(t, "Vendor List Org")
	for _, c := range []string{"A1", "B2", "C3"} {
		create(t, e, a, map[string]any{"code": c, "name": "Vendor " + c, "tax_id": "T-" + c})
	}
	type page struct {
		Items []struct {
			Code string `json:"code"`
		} `json:"items"`
		NextCursor string `json:"next_cursor"`
	}
	var codes []string
	cursor := ""
	for i := 0; i < 5; i++ {
		path := "/vendors?limit=2"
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
	if strings.Join(codes, ",") != "A1,B2,C3" {
		t.Fatalf("pagination: %v", codes)
	}
	for _, q := range []string{"b2", "T-C3", "vendor%20a1"} {
		_, _, raw := e.Call(t, "GET", "/vendors?q="+q, a.Token, nil)
		var p page
		_ = json.Unmarshal(raw, &p)
		if len(p.Items) != 1 {
			t.Fatalf("q=%s: %s", q, raw)
		}
	}
	// wildcard LIKE tidak boleh meluas
	_, _, raw := e.Call(t, "GET", "/vendors?q=%25", a.Token, nil)
	var p page
	_ = json.Unmarshal(raw, &p)
	if len(p.Items) != 0 {
		t.Fatalf("q=%% harus literal: %s", raw)
	}
}

func TestAuditTrail(t *testing.T) {
	e := testutil.New(t, migrations)
	a := e.Register(t, "Vendor Audit Org")
	id := create(t, e, a, map[string]any{"code": "AUD", "name": "Audit"})
	e.Call(t, "PATCH", "/vendors/"+id, a.Token, map[string]string{"status": "inactive"})
	e.Call(t, "PATCH", "/vendors/"+id, a.Token, map[string]string{"status": "inactive"}) // tanpa perubahan

	_, _, raw := e.Call(t, "GET", "/audit-logs?entity_type=vendor&entity_id="+id, a.Token, nil)
	var p struct {
		Items []struct {
			Action   string         `json:"action"`
			Metadata map[string]any `json:"metadata"`
		} `json:"items"`
	}
	_ = json.Unmarshal(raw, &p)
	got := map[string]int{}
	for _, it := range p.Items {
		got[it.Action]++
	}
	if got["vendor.create"] != 1 || got["vendor.update"] != 1 || len(p.Items) != 2 {
		t.Fatalf("audit: %v", got)
	}
}
