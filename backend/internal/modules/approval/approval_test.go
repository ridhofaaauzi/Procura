package approval_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/procura/procura/backend/internal/testutil"
)

const migrations = "../../../migrations"

var year = time.Now().UTC().Year()

type world struct {
	e          *testutil.Env
	owner, req testutil.Actor
	m1, m2, m3 testutil.Actor // role dept_manager: punya pr.approve
	dept       string
}

func newWorld(t *testing.T, org string) *world {
	t.Helper()
	e := testutil.New(t, migrations)
	w := &world{e: e, owner: e.Register(t, org)}
	w.req = e.Invite(t, w.owner, "requester")
	w.m1, w.m2, w.m3 = e.Invite(t, w.owner, "dept_manager"), e.Invite(t, w.owner, "dept_manager"), e.Invite(t, w.owner, "dept_manager")
	w.dept = w.newDept(t, "OPS", w.req)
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

func stage(name string, approvers ...testutil.Actor) map[string]any {
	as := []map[string]any{}
	for _, a := range approvers {
		as = append(as, map[string]any{"type": "membership", "membership_id": a.Membership})
	}
	return map[string]any{"name": name, "approvers": as}
}

func (w *world) workflow(t *testing.T, stages ...map[string]any) map[string]any {
	t.Helper()
	st, m, raw := w.e.Call(t, "PUT", "/workflows/default", w.owner.Token, map[string]any{"stages": stages})
	if st != 200 {
		t.Fatalf("workflow: %d %s", st, raw)
	}
	return m
}

func (w *world) budget(t *testing.T, amount any) string {
	t.Helper()
	st, m, raw := w.e.Call(t, "POST", "/budgets", w.owner.Token, map[string]any{"fiscal_year": year, "department_id": w.dept, "amount": amount})
	if st != 201 {
		t.Fatalf("budget: %d %s", st, raw)
	}
	return m["id"].(string)
}

func (w *world) budgetState(t *testing.T, id string) (reserved, available string) {
	t.Helper()
	_, m, _ := w.e.Call(t, "GET", "/budgets/"+id, w.owner.Token, nil)
	return m["reserved_amount"].(string), m["available_amount"].(string)
}

// draft membuat PR total 3001.00 (2 x 1500.50) milik req.
func (w *world) draft(t *testing.T) string {
	t.Helper()
	st, m, raw := w.e.Call(t, "POST", "/purchase-requests", w.req.Token, map[string]any{
		"department_id": w.dept, "title": "Pengadaan",
		"items": []map[string]any{{"description": "Laptop", "quantity": 2, "unit": "unit", "unit_price": "1500.50"}}})
	if st != 201 {
		t.Fatalf("draft: %d %s", st, raw)
	}
	return m["id"].(string)
}

func (w *world) submitted(t *testing.T) string {
	t.Helper()
	id := w.draft(t)
	if st, _, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/submit", w.req.Token, nil); st != 200 {
		t.Fatalf("submit: %d %s", st, raw)
	}
	return id
}

func (w *world) approve(t *testing.T, a testutil.Actor, id string) (int, map[string]any) {
	t.Helper()
	st, m, _ := w.e.Call(t, "POST", "/purchase-requests/"+id+"/approve", a.Token, map[string]string{"comment": "setuju"})
	return st, m
}

func (w *world) status(t *testing.T, id string) string {
	t.Helper()
	_, m, _ := w.e.Call(t, "GET", "/purchase-requests/"+id, w.owner.Token, nil)
	return m["status"].(string)
}

func (w *world) inbox(t *testing.T, a testutil.Actor) int {
	t.Helper()
	st, m, raw := w.e.Call(t, "GET", "/approvals/inbox", a.Token, nil)
	if st != 200 {
		t.Fatalf("inbox: %d %s", st, raw)
	}
	return len(m["items"].([]any))
}

type cycleView struct {
	CycleNo    int    `json:"cycle_no"`
	RevisionNo int    `json:"revision_no"`
	Status     string `json:"status"`
	Stages     []struct {
		StageNo   int    `json:"stage_no"`
		Name      string `json:"name"`
		Status    string `json:"status"`
		Approvers []struct {
			MembershipID string  `json:"membership_id"`
			Status       string  `json:"status"`
			Comment      *string `json:"comment"`
		} `json:"approvers"`
	} `json:"stages"`
}

func (w *world) cycles(t *testing.T, id string) []cycleView {
	t.Helper()
	st, _, raw := w.e.Call(t, "GET", "/purchase-requests/"+id+"/approvals", w.owner.Token, nil)
	if st != 200 {
		t.Fatalf("approvals: %d %s", st, raw)
	}
	var out struct {
		Cycles []cycleView `json:"cycles"`
	}
	_ = json.Unmarshal(raw, &out)
	return out.Cycles
}

func stageStatuses(c cycleView) string {
	var s []string
	for _, st := range c.Stages {
		s = append(s, st.Status)
	}
	return strings.Join(s, ",")
}

func TestWorkflowConfiguration(t *testing.T) {
	w := newWorld(t, "WF Config Org")
	other := newWorld(t, "WF Config Org B")

	// hanya pemegang workflow.manage
	for _, a := range []testutil.Actor{w.req, w.m1} {
		if st, _, _ := w.e.Call(t, "PUT", "/workflows/default", a.Token, map[string]any{"stages": []any{stage("A", w.m1)}}); st != 403 {
			t.Fatalf("tanpa workflow.manage want 403, got %d", st)
		}
	}
	if st, _, _ := w.e.Call(t, "GET", "/workflows", "", nil); st != 401 {
		t.Fatalf("tanpa token want 401, got %d", st)
	}

	bad := map[string]map[string]any{
		"tanpa stage":               {"stages": []any{}},
		"stage tanpa approver":      {"stages": []any{stage("A")}},
		"approver tanpa pr.approve": {"stages": []any{stage("A", w.req)}},
		"approver org lain":         {"stages": []any{stage("A", other.m1)}},
		"approver duplikat":         {"stages": []any{stage("A", w.m1, w.m1)}},
		"nama kosong":               {"stages": []any{stage(" ", w.m1)}},
		"tipe tidak dikenal":        {"stages": []any{map[string]any{"name": "A", "approvers": []any{map[string]any{"type": "role"}}}}},
		"manager + membership_id":   {"stages": []any{map[string]any{"name": "A", "approvers": []any{map[string]any{"type": "department_manager", "membership_id": w.m1.Membership}}}}},
		"membership bukan uuid":     {"stages": []any{map[string]any{"name": "A", "approvers": []any{map[string]any{"type": "membership", "membership_id": "x"}}}}},
	}
	many := []any{}
	for i := 0; i < 11; i++ {
		many = append(many, stage(fmt.Sprint("S", i), w.m1))
	}
	bad["11 stage"] = map[string]any{"stages": many}
	for name, body := range bad {
		if st, _, raw := w.e.Call(t, "PUT", "/workflows/default", w.owner.Token, body); st != 422 {
			t.Fatalf("%s want 422, got %d %s", name, st, raw)
		}
	}

	v1 := w.workflow(t, stage("Manajer", w.m1), stage("Direktur", w.m2, w.m3))
	if v1["version"] != float64(1) || v1["department_id"] != nil || len(v1["stages"].([]any)) != 2 {
		t.Fatalf("v1: %v", v1)
	}
	v2 := w.workflow(t, stage("Manajer", w.m1))
	if v2["version"] != float64(2) || v2["id"] != v1["id"] || len(v2["stages"].([]any)) != 1 {
		t.Fatalf("v2: %v", v2)
	}

	w.e.UpgradeToGrowth(t, w.owner)
	st, ov, raw := w.e.Call(t, "PUT", "/workflows/departments/"+w.dept, w.owner.Token, map[string]any{"stages": []any{stage("Khusus", w.m2)}})
	if st != 200 || ov["department_id"] != w.dept || ov["department_name"] != "Dept OPS" {
		t.Fatalf("override: %d %s", st, raw)
	}
	if st, _, _ := w.e.Call(t, "PUT", "/workflows/departments/"+other.dept, w.owner.Token, map[string]any{"stages": []any{stage("X", w.m2)}}); st != 404 {
		t.Fatalf("departemen org lain want 404, got %d", st)
	}
	_, list, _ := w.e.Call(t, "GET", "/workflows", w.owner.Token, nil)
	if len(list["workflows"].([]any)) != 2 {
		t.Fatalf("list: %v", list)
	}
	if st, _, _ := w.e.Call(t, "DELETE", "/workflows/departments/"+w.dept, w.owner.Token, nil); st != 204 {
		t.Fatalf("hapus override want 204, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "DELETE", "/workflows/departments/"+w.dept, w.owner.Token, nil); st != 404 {
		t.Fatalf("hapus lagi want 404, got %d", st)
	}
}

func TestSubmitRequiresWorkflowAndApprover(t *testing.T) {
	w := newWorld(t, "WF Submit Org")
	id := w.draft(t)

	// tanpa workflow: submit ditolak dan tidak mengonsumsi nomor
	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+id+"/submit", w.req.Token, nil); st != 422 {
		t.Fatalf("tanpa workflow want 422, got %d", st)
	}
	_, m, _ := w.e.Call(t, "GET", "/purchase-requests/"+id, w.req.Token, nil)
	if m["status"] != "draft" || m["number"] != nil {
		t.Fatalf("submit gagal harus tanpa efek: %v", m)
	}

	// approver 'department_manager' tetapi departemen belum punya manajer
	mgrStage := map[string]any{"name": "Manajer", "approvers": []any{map[string]any{"type": "department_manager"}}}
	w.workflow(t, mgrStage)
	if st, _, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/submit", w.req.Token, nil); st != 422 {
		t.Fatalf("tanpa manajer want 422, got %d %s", st, raw)
	}

	// manajer departemen = pemohon sendiri -> tidak ada approver lain
	w.e.Call(t, "PATCH", "/departments/"+w.dept, w.owner.Token, map[string]any{"manager_membership_id": w.req.Membership})
	if st, _, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/submit", w.req.Token, nil); st != 422 || !strings.Contains(string(raw), "approver") {
		t.Fatalf("hanya pemohon want 422, got %d %s", st, raw)
	}
	// stage milik pemohon di-skip; stage berikutnya aktif
	w.workflow(t, mgrStage, stage("Direktur", w.m1))
	if st, _, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/submit", w.req.Token, nil); st != 200 {
		t.Fatalf("submit: %d %s", st, raw)
	}
	_, m, _ = w.e.Call(t, "GET", "/purchase-requests/"+id, w.req.Token, nil)
	if m["number"] != fmt.Sprintf("PR-%d-00001", year) {
		t.Fatalf("nomor tidak boleh terpakai oleh submit yang gagal: %v", m["number"])
	}
	cs := w.cycles(t, id)
	if len(cs) != 1 || stageStatuses(cs[0]) != "skipped,active" || w.inbox(t, w.m1) != 1 {
		t.Fatalf("cycle: %+v", cs)
	}

	// override departemen menang atas default; manajer departemen diresolusi saat submit (butuh workflow_override pada Growth)
	w.e.UpgradeToGrowth(t, w.owner)
	w.e.Call(t, "PATCH", "/departments/"+w.dept, w.owner.Token, map[string]any{"manager_membership_id": w.m2.Membership})
	w.budget(t, 100000)
	w.workflow(t, stage("Default", w.m3))
	w.e.Call(t, "PUT", "/workflows/departments/"+w.dept, w.owner.Token, map[string]any{"stages": []any{mgrStage}})
	id2 := w.submitted(t)
	if w.inbox(t, w.m2) != 1 || w.inbox(t, w.m3) != 0 {
		t.Fatalf("override harus dipakai dan manajer diresolusi: m2=%d m3=%d", w.inbox(t, w.m2), w.inbox(t, w.m3))
	}
	// manajer berganti setelah submit: snapshot tetap
	w.e.Call(t, "PATCH", "/departments/"+w.dept, w.owner.Token, map[string]any{"manager_membership_id": w.m3.Membership})
	if st, _ := w.approve(t, w.m2, id2); st != 200 {
		t.Fatalf("approver snapshot harus tetap m2, got %d", st)
	}
}

func TestSequentialApprovalAndBudgetReservation(t *testing.T) {
	w := newWorld(t, "WF Seq Org")
	w.workflow(t, stage("Manajer", w.m1), stage("Direktur", w.m2))
	b := w.budget(t, 10000)
	id := w.submitted(t)

	if w.inbox(t, w.m1) != 1 || w.inbox(t, w.m2) != 0 {
		t.Fatal("hanya stage 1 yang aktif")
	}
	// perubahan workflow tidak memengaruhi cycle berjalan (snapshot)
	w.workflow(t, stage("Lain", w.m3))

	if st, _ := w.approve(t, w.m2, id); st != 409 {
		t.Fatalf("stage 2 sebelum giliran want 409, got %d", st)
	}
	if st, _ := w.approve(t, w.m3, id); st != 404 {
		t.Fatalf("bukan approver want 404, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+id+"/approve", w.req.Token, nil); st != 403 {
		t.Fatalf("pemohon tanpa pr.approve want 403, got %d", st)
	}

	st, c := w.approve(t, w.m1, id)
	if st != 200 || c["status"] != "in_progress" {
		t.Fatalf("m1 approve: %d %v", st, c)
	}
	if got := w.status(t, id); got != "in_approval" {
		t.Fatalf("status setelah stage 1: %s", got)
	}
	if r, _ := w.budgetState(t, b); r != "0.00" {
		t.Fatalf("budget tidak boleh direservasi sebelum approval selesai: %s", r)
	}
	if st, _ := w.approve(t, w.m1, id); st != 409 {
		t.Fatalf("keputusan ganda want 409, got %d", st)
	}
	if w.inbox(t, w.m1) != 0 || w.inbox(t, w.m2) != 1 {
		t.Fatal("inbox harus berpindah ke stage 2")
	}

	st, c = w.approve(t, w.m2, id)
	if st != 200 || c["status"] != "approved" {
		t.Fatalf("m2 approve: %d %v", st, c)
	}
	if got := w.status(t, id); got != "approved" {
		t.Fatalf("status akhir: %s", got)
	}
	if r, a := w.budgetState(t, b); r != "3001.00" || a != "6999.00" {
		t.Fatalf("reservation: reserved=%s available=%s", r, a)
	}
	if st, _ := w.approve(t, w.m2, id); st != 409 {
		t.Fatalf("approve setelah approved want 409, got %d", st)
	}

	cs := w.cycles(t, id)
	if len(cs) != 1 || cs[0].Status != "approved" || stageStatuses(cs[0]) != "approved,approved" ||
		cs[0].Stages[0].Name != "Manajer" || cs[0].Stages[0].Approvers[0].Comment == nil || *cs[0].Stages[0].Approvers[0].Comment != "setuju" {
		t.Fatalf("riwayat: %+v", cs)
	}

	// approver dapat membaca PR yang ia setujui walau hanya punya pr.read; timeline lengkap
	if st, _, _ := w.e.Call(t, "GET", "/purchase-requests/"+id, w.m1.Token, nil); st != 200 {
		t.Fatalf("approver baca PR want 200, got %d", st)
	}
	_, _, raw := w.e.Call(t, "GET", "/purchase-requests/"+id+"/timeline", w.m2.Token, nil)
	var tl struct{ Events []struct{ Action string } }
	_ = json.Unmarshal(raw, &tl)
	var actions []string
	for _, e := range tl.Events {
		actions = append(actions, e.Action)
	}
	if got := strings.Join(actions, ","); got != "pr.create,pr.submit,pr.approval_start,pr.approve,pr.approve,pr.approved" {
		t.Fatalf("timeline: %s", got)
	}
	// ledger budget: satu reservation berasal dari revision PR
	_, _, raw = w.e.Call(t, "GET", "/budgets/"+b+"/transactions", w.owner.Token, nil)
	if !strings.Contains(string(raw), `"type":"reserve"`) || !strings.Contains(string(raw), `"reference_type":"pr_revision"`) {
		t.Fatalf("ledger: %s", raw)
	}
	// keputusan tidak dapat diubah, bahkan lewat SQL
	if _, err := w.e.Pool.Exec(context.Background(), `UPDATE approval_tasks SET comment='x' WHERE organization_id=$1 AND status='approved'`, w.owner.Org); err == nil ||
		!strings.Contains(err.Error(), "immutable") {
		t.Fatalf("keputusan harus immutable: %v", err)
	}
	if _, err := w.e.Pool.Exec(context.Background(), `DELETE FROM approval_tasks WHERE organization_id=$1`, w.owner.Org); err == nil {
		t.Fatal("task tidak boleh dihapus")
	}
}

func TestParallelStageRequiresAllApprovers(t *testing.T) {
	w := newWorld(t, "WF Par Org")
	w.workflow(t, stage("Paralel", w.m1, w.m2), stage("Akhir", w.m3))
	w.budget(t, 10000)

	for _, order := range [][2]testutil.Actor{{w.m1, w.m2}, {w.m2, w.m1}} {
		id := w.submitted(t)
		if st, _ := w.approve(t, order[0], id); st != 200 {
			t.Fatalf("approver pertama: %d", st)
		}
		if w.inbox(t, w.m3) != 0 || w.inbox(t, order[1]) != 1 || w.inbox(t, order[0]) != 0 {
			t.Fatal("stage paralel belum selesai: m3 belum boleh aktif")
		}
		cs := w.cycles(t, id)
		if stageStatuses(cs[0]) != "active,pending" {
			t.Fatalf("stage: %s", stageStatuses(cs[0]))
		}
		if st, _ := w.approve(t, order[1], id); st != 200 {
			t.Fatalf("approver kedua: %d", st)
		}
		if w.inbox(t, w.m3) != 1 {
			t.Fatal("stage akhir harus aktif setelah semua approver paralel setuju")
		}
		if st, _ := w.approve(t, w.m3, id); st != 200 || w.status(t, id) != "approved" {
			t.Fatalf("stage akhir: %d %s", st, w.status(t, id))
		}
	}
}

func TestRejectStopsCycle(t *testing.T) {
	w := newWorld(t, "WF Reject Org")
	w.workflow(t, stage("Paralel", w.m1, w.m2), stage("Akhir", w.m3))
	b := w.budget(t, 10000)
	id := w.submitted(t)

	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+id+"/reject", w.m1.Token, map[string]string{"reason": "  "}); st != 422 {
		t.Fatalf("alasan wajib want 422, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+id+"/reject", w.m1.Token, nil); st != 422 {
		t.Fatalf("tanpa body want 422, got %d", st)
	}
	st, c, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/reject", w.m1.Token, map[string]string{"reason": "kurang jelas"})
	if st != 200 || c["status"] != "rejected" {
		t.Fatalf("reject: %d %s", st, raw)
	}
	if got := w.status(t, id); got != "rejected" {
		t.Fatalf("status: %s", got)
	}
	cs := w.cycles(t, id)
	if stageStatuses(cs[0]) != "rejected,cancelled" || taskStatus(cs[0], 0, w.m1) != "rejected" || taskStatus(cs[0], 0, w.m2) != "cancelled" {
		t.Fatalf("riwayat: %+v", cs[0])
	}
	if w.inbox(t, w.m2) != 0 || w.inbox(t, w.m3) != 0 {
		t.Fatal("task lain harus ditutup")
	}
	for _, a := range []testutil.Actor{w.m2, w.m3} {
		if st, _ := w.approve(t, a, id); st != 409 {
			t.Fatalf("approve setelah reject want 409, got %d", st)
		}
	}
	if r, _ := w.budgetState(t, b); r != "0.00" {
		t.Fatalf("budget tidak boleh tersentuh: %s", r)
	}
}

func TestReviseAndResubmitKeepsHistory(t *testing.T) {
	w := newWorld(t, "WF Revise Org")
	w.workflow(t, stage("A", w.m1))
	b := w.budget(t, 10000)
	id := w.submitted(t)
	_, pr1, _ := w.e.Call(t, "GET", "/purchase-requests/"+id, w.req.Token, nil)
	number := pr1["number"]

	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+id+"/revise", w.req.Token, nil); st != 409 {
		t.Fatalf("revise saat in_approval want 409, got %d", st)
	}
	w.e.Call(t, "POST", "/purchase-requests/"+id+"/reject", w.m1.Token, map[string]string{"reason": "revisi harga"})

	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+id+"/revise", w.m1.Token, nil); st != 403 {
		t.Fatalf("revise oleh approver want 403, got %d", st)
	}
	st, d, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/revise", w.req.Token, nil)
	if st != 200 {
		t.Fatalf("revise: %d %s", st, raw)
	}
	rev := d["revision"].(map[string]any)
	if st != 200 || d["status"] != "draft" || d["current_revision_no"] != float64(2) || d["number"] != number ||
		rev["submitted_at"] != nil || len(rev["items"].([]any)) != 1 || d["total_amount"] != "3001.00" {
		t.Fatalf("revise: %d %s", st, raw)
	}
	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+id+"/revise", w.req.Token, nil); st != 409 {
		t.Fatalf("revise ganda want 409, got %d", st)
	}

	// edit revision 2, ganti workflow, lalu ajukan ulang: cycle baru dengan snapshot baru
	w.e.Call(t, "PUT", "/purchase-requests/"+id+"/items", w.req.Token, map[string]any{"items": []map[string]any{
		{"description": "Laptop", "quantity": 1, "unit": "unit", "unit_price": "5000"}}})
	w.workflow(t, stage("B", w.m2))
	if st, _, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/submit", w.req.Token, nil); st != 200 {
		t.Fatalf("resubmit: %d %s", st, raw)
	}
	_, pr2, _ := w.e.Call(t, "GET", "/purchase-requests/"+id, w.req.Token, nil)
	if pr2["status"] != "in_approval" || pr2["number"] != number || pr2["total_amount"] != "5000.00" {
		t.Fatalf("setelah resubmit: %v", pr2)
	}
	if w.inbox(t, w.m1) != 0 || w.inbox(t, w.m2) != 1 {
		t.Fatal("approver cycle baru adalah m2")
	}
	if st, _ := w.approve(t, w.m2, id); st != 200 || w.status(t, id) != "approved" {
		t.Fatalf("approve cycle 2: %d %s", st, w.status(t, id))
	}
	if r, _ := w.budgetState(t, b); r != "5000.00" {
		t.Fatalf("reservation harus memakai revision 2: %s", r)
	}

	// histori cycle 1 utuh; revision 1 tidak berubah
	cs := w.cycles(t, id)
	if len(cs) != 2 || cs[0].Status != "rejected" || cs[0].RevisionNo != 1 || cs[0].Stages[0].Name != "A" ||
		cs[1].Status != "approved" || cs[1].RevisionNo != 2 || cs[1].Stages[0].Name != "B" {
		t.Fatalf("riwayat: %+v", cs)
	}
	_, r1, _ := w.e.Call(t, "GET", "/purchase-requests/"+id+"/revisions/1", w.req.Token, nil)
	if r1["total_amount"] != "3001.00" || r1["submitted_at"] == nil {
		t.Fatalf("revision 1 harus utuh: %v", r1)
	}
}

func TestBudgetFailureBlocksFinalApproval(t *testing.T) {
	w := newWorld(t, "WF Budget Org")
	w.workflow(t, stage("A", w.m1))
	id := w.submitted(t)

	expect409 := func(why string) {
		t.Helper()
		st, m, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/approve", w.m1.Token, nil)
		errBody, _ := m["error"].(map[string]any)
		if st != 409 || errBody["code"] != "budget_unavailable" {
			t.Fatalf("%s: want 409 budget_unavailable, got %d %s", why, st, raw)
		}
		// approval dibatalkan seluruhnya: PR tetap menunggu, task tetap pending, tidak ada jejak keputusan
		if w.status(t, id) != "in_approval" || w.inbox(t, w.m1) != 1 {
			t.Fatalf("%s: PR harus tetap menunggu", why)
		}
		if cs := w.cycles(t, id); cs[0].Status != "in_progress" || cs[0].Stages[0].Approvers[0].Status != "pending" {
			t.Fatalf("%s: %+v", why, cs[0])
		}
	}
	expect409("tanpa budget departemen")
	b := w.budget(t, 3000) // kurang 1.00 dari total 3001.00
	expect409("budget tidak cukup")
	_, _, raw := w.e.Call(t, "GET", "/purchase-requests/"+id+"/timeline", w.m1.Token, nil)
	if strings.Contains(string(raw), `"pr.approve"`) {
		t.Fatalf("approval yang dibatalkan tidak boleh tercatat: %s", raw)
	}

	w.e.Call(t, "PATCH", "/budgets/"+b, w.owner.Token, map[string]any{"amount": 5000})
	if st, _ := w.approve(t, w.m1, id); st != 200 || w.status(t, id) != "approved" {
		t.Fatalf("setelah budget cukup: %d %s", st, w.status(t, id))
	}
	if r, _ := w.budgetState(t, b); r != "3001.00" {
		t.Fatalf("reserved: %s", r)
	}
}

func TestConcurrentDecisions(t *testing.T) {
	w := newWorld(t, "WF Race Org")
	w.workflow(t, stage("Paralel", w.m1, w.m2, w.m3))
	b := w.budget(t, 10000)
	id := w.submitted(t)

	// semua approver menyetujui bersamaan; m1 mengklik dua kali
	type call struct {
		who testutil.Actor
		st  int
	}
	calls := []*call{{who: w.m1}, {who: w.m1}, {who: w.m2}, {who: w.m3}}
	var wg sync.WaitGroup
	for _, c := range calls {
		wg.Add(1)
		go func(c *call) {
			defer wg.Done()
			c.st, _ = w.approve(t, c.who, id)
		}(c)
	}
	wg.Wait()
	ok, conflict := 0, 0
	for _, c := range calls {
		switch c.st {
		case 200:
			ok++
		case 409:
			conflict++
		default:
			t.Fatalf("status tak terduga %d", c.st)
		}
	}
	if ok != 3 || conflict != 1 {
		t.Fatalf("ok=%d conflict=%d, want 3/1", ok, conflict)
	}
	if w.status(t, id) != "approved" {
		t.Fatalf("status: %s", w.status(t, id))
	}
	if r, _ := w.budgetState(t, b); r != "3001.00" {
		t.Fatalf("reservation harus tepat sekali: %s", r)
	}
	var n int
	_ = w.e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM budget_transactions WHERE budget_id=$1 AND type='reserve'`, b).Scan(&n)
	if n != 1 {
		t.Fatalf("ledger reserve = %d, want 1", n)
	}
}

func TestConcurrentFinalApprovalsRespectBudget(t *testing.T) {
	w := newWorld(t, "WF Race Budget Org")
	w.workflow(t, stage("A", w.m1))
	b := w.budget(t, 4000) // cukup untuk satu PR (3001.00), tidak untuk dua
	ids := []string{w.submitted(t), w.submitted(t)}

	sts := make([]int, 2)
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			sts[i], _ = w.approve(t, w.m1, id)
		}(i, id)
	}
	wg.Wait()
	if !((sts[0] == 200 && sts[1] == 409) || (sts[0] == 409 && sts[1] == 200)) {
		t.Fatalf("tepat satu PR boleh lolos: %v", sts)
	}
	if r, a := w.budgetState(t, b); r != "3001.00" || a != "999.00" {
		t.Fatalf("reserved=%s available=%s", r, a)
	}
	approved := 0
	for _, id := range ids {
		if w.status(t, id) == "approved" {
			approved++
		} else if w.status(t, id) != "in_approval" {
			t.Fatalf("PR yang gagal harus tetap in_approval: %s", w.status(t, id))
		}
	}
	if approved != 1 {
		t.Fatalf("approved = %d", approved)
	}
}

func TestCancelClosesCycle(t *testing.T) {
	w := newWorld(t, "WF Cancel Org")
	w.workflow(t, stage("A", w.m1), stage("B", w.m2))
	id := w.submitted(t)

	// m3 tidak terlibat: tidak melihat PR; m1 sebagai approver boleh membaca
	if st, _, _ := w.e.Call(t, "GET", "/purchase-requests/"+id, w.m3.Token, nil); st != 404 {
		t.Fatalf("non-approver want 404, got %d", st)
	}
	for _, p := range []string{"", "/timeline", "/approvals", "/revisions/1"} {
		if st, _, _ := w.e.Call(t, "GET", "/purchase-requests/"+id+p, w.m1.Token, nil); st != 200 {
			t.Fatalf("approver baca %q want 200, got %d", p, st)
		}
	}
	// approver tidak boleh mengubah PR
	if st, _, _ := w.e.Call(t, "POST", "/purchase-requests/"+id+"/cancel", w.m1.Token, nil); st != 403 && st != 404 {
		t.Fatalf("approver cancel want 403/404, got %d", st)
	}

	if st, _, raw := w.e.Call(t, "POST", "/purchase-requests/"+id+"/cancel", w.req.Token, map[string]string{"reason": "batal"}); st != 200 {
		t.Fatalf("cancel: %d %s", st, raw)
	}
	cs := w.cycles(t, id)
	if cs[0].Status != "cancelled" || stageStatuses(cs[0]) != "cancelled,cancelled" || cs[0].Stages[0].Approvers[0].Status != "cancelled" {
		t.Fatalf("cycle harus ditutup: %+v", cs[0])
	}
	if w.inbox(t, w.m1) != 0 {
		t.Fatal("inbox harus kosong setelah cancel")
	}
	if st, _ := w.approve(t, w.m1, id); st != 409 {
		t.Fatalf("approve setelah cancel want 409, got %d", st)
	}
}

// taskStatus mencari status task berdasarkan membership; urutan approver dalam stage tidak dijamin.
func taskStatus(c cycleView, stageIdx int, a testutil.Actor) string {
	for _, t := range c.Stages[stageIdx].Approvers {
		if t.MembershipID == a.Membership {
			return t.Status
		}
	}
	return "(tidak ada)"
}

// Filter inbox per PR: tombol approve di UI bergantung pada ada-tidaknya tugas untuk PR tertentu,
// sehingga tidak boleh bergantung pada halaman pertama inbox.
func TestInboxFilterByPurchaseRequest(t *testing.T) {
	w := newWorld(t, "Inbox Filter Org")
	w.workflow(t, stage("S1", w.m1))
	w.budget(t, 100000)
	a, b := w.submitted(t), w.submitted(t)

	ids := func(path string, tok string) (int, []string) {
		st, m, raw := w.e.Call(t, "GET", path, tok, nil)
		if st != 200 {
			return st, nil
		}
		var out []string
		for _, it := range m["items"].([]any) {
			out = append(out, it.(map[string]any)["purchase_request_id"].(string))
		}
		_ = raw
		return st, out
	}
	if _, all := ids("/approvals/inbox", w.m1.Token); len(all) != 2 {
		t.Fatalf("tanpa filter harus 2 tugas, got %v", all)
	}
	if st, only := ids("/approvals/inbox?purchase_request_id="+a, w.m1.Token); st != 200 || len(only) != 1 || only[0] != a {
		t.Fatalf("filter A: %d %v", st, only)
	}
	// PR yang tugasnya bukan milik pemanggil: kosong (bukan 404, tidak membocorkan keberadaan)
	if st, none := ids("/approvals/inbox?purchase_request_id="+b, w.m2.Token); st != 200 || len(none) != 0 {
		t.Fatalf("approver lain harus melihat kosong: %d %v", st, none)
	}
	// filter dipadukan dengan paginasi (cursor memakai placeholder berikutnya)
	st, m, _ := w.e.Call(t, "GET", "/approvals/inbox?limit=1", w.m1.Token, nil)
	cur, _ := m["next_cursor"].(string)
	if st != 200 || cur == "" {
		t.Fatalf("limit=1 harus menghasilkan cursor: %d %v", st, m)
	}
	if st, rest := ids("/approvals/inbox?limit=1&cursor="+cur+"&purchase_request_id="+a, w.m1.Token); st != 200 || len(rest) > 1 {
		t.Fatalf("filter+cursor: %d %v", st, rest)
	}
	if st, _, _ := w.e.Call(t, "GET", "/approvals/inbox?purchase_request_id=bukan-uuid", w.m1.Token, nil); st != 422 {
		t.Fatalf("id tidak valid harus 422, got %d", st)
	}
}
