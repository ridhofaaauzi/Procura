package budget_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/procura/procura/backend/internal/modules/budget"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/testutil"
)

const migrations = "../../../migrations"

func createDept(t *testing.T, e *testutil.Env, a testutil.Actor, code string) string {
	t.Helper()
	st, m, raw := e.Call(t, "POST", "/departments", a.Token, map[string]string{"code": code, "name": "Dept " + code})
	if st != 201 {
		t.Fatalf("dept: %d %s", st, raw)
	}
	return m["id"].(string)
}

func createBudget(t *testing.T, e *testutil.Env, a testutil.Actor, year int, dept any, amount any) string {
	t.Helper()
	st, m, raw := e.Call(t, "POST", "/budgets", a.Token, map[string]any{"fiscal_year": year, "department_id": dept, "amount": amount})
	if st != 201 {
		t.Fatalf("budget: %d %s", st, raw)
	}
	return m["id"].(string)
}

func principal(a testutil.Actor) auth.Principal {
	return auth.Principal{OrgID: a.Org, MembershipID: a.Membership}
}

// run menjalankan fn dalam satu transaksi seperti yang akan dilakukan modul PR.
func run(t *testing.T, e *testutil.Env, fn func(tx pgx.Tx) error) error {
	t.Helper()
	ctx := context.Background()
	tx, err := e.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

func reserve(t *testing.T, e *testutil.Env, svc *budget.Service, a testutil.Actor, dept string, year int, amount, refType string, ref string) error {
	t.Helper()
	return run(t, e, func(tx pgx.Tx) error {
		return svc.Reserve(context.Background(), tx, budget.ReserveInput{
			Principal: principal(a), DepartmentID: dept, FiscalYear: year, Amount: json.Number(amount), RefType: refType, RefID: ref})
	})
}

func get(t *testing.T, e *testutil.Env, a testutil.Actor, id string) map[string]any {
	t.Helper()
	st, m, raw := e.Call(t, "GET", "/budgets/"+id, a.Token, nil)
	if st != 200 {
		t.Fatalf("get: %d %s", st, raw)
	}
	return m
}

func TestPermissionEnforcement(t *testing.T) {
	e := testutil.New(t, migrations)
	owner := e.Register(t, "Budget Perm Org")
	fin := e.Invite(t, owner, "finance")      // read + manage
	mgr := e.Invite(t, owner, "dept_manager") // read saja
	req := e.Invite(t, owner, "requester")    // tidak ada
	id := createBudget(t, e, fin, 2026, nil, 1000)

	if st, _, _ := e.Call(t, "GET", "/budgets", "", nil); st != 401 {
		t.Fatalf("tanpa token want 401, got %d", st)
	}
	if st, _, _ := e.Call(t, "GET", "/budgets/"+id, mgr.Token, nil); st != 200 {
		t.Fatalf("dept_manager baca want 200, got %d", st)
	}
	if st, _, _ := e.Call(t, "POST", "/budgets", mgr.Token, map[string]any{"fiscal_year": 2027, "amount": 1}); st != 403 {
		t.Fatalf("dept_manager buat want 403, got %d", st)
	}
	if st, _, _ := e.Call(t, "PATCH", "/budgets/"+id, mgr.Token, map[string]any{"amount": 5}); st != 403 {
		t.Fatalf("dept_manager ubah want 403, got %d", st)
	}
	if st, _, _ := e.Call(t, "GET", "/budgets", req.Token, nil); st != 403 {
		t.Fatalf("requester baca want 403, got %d", st)
	}
}

func TestCreateValidation(t *testing.T) {
	e := testutil.New(t, migrations)
	a := e.Register(t, "Budget Val Org")
	b := e.Register(t, "Budget Val Org B")
	dept := createDept(t, e, a, "D1")
	otherDept := createDept(t, e, b, "D1")

	// angka dan string desimal sama-sama diterima; hasil selalu string dua desimal
	st, m, raw := e.Call(t, "POST", "/budgets", a.Token, map[string]any{"fiscal_year": 2026, "department_id": dept, "amount": "1500000.5"})
	if st != 201 || m["amount"] != "1500000.50" || m["available_amount"] != "1500000.50" || m["reserved_amount"] != "0.00" || m["department_name"] != "Dept D1" {
		t.Fatalf("create: %d %s", st, raw)
	}
	createBudget(t, e, a, 2026, nil, 5000000)

	for name, body := range map[string]map[string]any{
		"departemen ganda": {"fiscal_year": 2026, "department_id": dept, "amount": 1},
		"org-wide ganda":   {"fiscal_year": 2026, "amount": 1},
	} {
		if st, _, _ := e.Call(t, "POST", "/budgets", a.Token, body); st != 409 {
			t.Fatalf("%s want 409, got %d", name, st)
		}
	}
	// tahun berbeda boleh
	createBudget(t, e, a, 2027, dept, 10)

	for name, body := range map[string]map[string]any{
		"tahun salah":           {"fiscal_year": 1999, "amount": 1},
		"nominal negatif":       {"fiscal_year": 2028, "amount": -5},
		"nominal 3 desimal":     {"fiscal_year": 2028, "amount": "1.234"},
		"nominal eksponen":      {"fiscal_year": 2028, "amount": "1e3"},
		"nominal kosong":        {"fiscal_year": 2028},
		"departemen lain org":   {"fiscal_year": 2028, "department_id": otherDept, "amount": 1},
		"departemen tak ada":    {"fiscal_year": 2028, "department_id": newUUID(), "amount": 1},
		"departemen bukan uuid": {"fiscal_year": 2028, "department_id": "x", "amount": 1},
	} {
		if st, _, raw := e.Call(t, "POST", "/budgets", a.Token, body); st != 422 {
			t.Fatalf("%s want 422, got %d %s", name, st, raw)
		}
	}
	// departemen nonaktif tidak bisa diberi budget baru
	d2 := createDept(t, e, a, "D2")
	e.Call(t, "PATCH", "/departments/"+d2, a.Token, map[string]string{"status": "inactive"})
	if st, _, _ := e.Call(t, "POST", "/budgets", a.Token, map[string]any{"fiscal_year": 2026, "department_id": d2, "amount": 1}); st != 422 {
		t.Fatalf("departemen nonaktif want 422, got %d", st)
	}
}

func TestReserveRulesAndReconciliation(t *testing.T) {
	e := testutil.New(t, migrations)
	a := e.Register(t, "Budget Reserve Org")
	svc := budget.NewService(e.Pool)
	dept := createDept(t, e, a, "R1")
	ref := func() string { return newUUID() }

	// TBD-02: tanpa budget departemen reservation ditolak, walau budget organisasi ada
	orgID := createBudget(t, e, a, 2026, nil, 1000)
	if err := reserve(t, e, svc, a, dept, 2026, "10", "pr_revision", ref()); !errors.Is(err, budget.ErrNoBudget) {
		t.Fatalf("want ErrNoBudget, got %v", err)
	}
	deptID := createBudget(t, e, a, 2026, dept, 300)

	r1 := ref()
	if err := reserve(t, e, svc, a, dept, 2026, "100.50", "pr_revision", r1); err != nil {
		t.Fatal(err)
	}
	if err := reserve(t, e, svc, a, dept, 2026, "1", "pr_revision", r1); !errors.Is(err, budget.ErrAlreadyReserved) {
		t.Fatalf("want ErrAlreadyReserved, got %v", err)
	}
	// melebihi sisa budget departemen (300 - 100.50 = 199.50)
	if err := reserve(t, e, svc, a, dept, 2026, "199.51", "pr_revision", ref()); !errors.Is(err, budget.ErrInsufficient) {
		t.Fatalf("want ErrInsufficient, got %v", err)
	}
	// kegagalan tidak meninggalkan efek parsial pada budget organisasi
	if m := get(t, e, a, orgID); m["reserved_amount"] != "100.50" {
		t.Fatalf("org reserved harus 100.50, got %v", m["reserved_amount"])
	}
	if err := reserve(t, e, svc, a, dept, 2026, "0", "pr_revision", ref()); !errors.Is(err, budget.ErrInvalidInput) {
		t.Fatalf("nominal nol want ErrInvalidInput, got %v", err)
	}
	if err := reserve(t, e, svc, a, dept, 2026, "10", "pr_revision", "bukan-uuid"); !errors.Is(err, budget.ErrInvalidInput) {
		t.Fatalf("ref salah want ErrInvalidInput, got %v", err)
	}

	// tidak boleh menurunkan nominal di bawah reserved
	if st, _, _ := e.Call(t, "PATCH", "/budgets/"+deptID, a.Token, map[string]any{"amount": 100}); st != 422 {
		t.Fatalf("turun di bawah reserved want 422, got %d", st)
	}
	if st, m, raw := e.Call(t, "PATCH", "/budgets/"+deptID, a.Token, map[string]any{"amount": "100.50"}); st != 200 || m["available_amount"] != "0.00" {
		t.Fatalf("turun tepat ke reserved: %d %s", st, raw)
	}

	// release: kembali, idempoten, referensi tak dikenal -> ErrNotFound
	rel := func(r string) error {
		return run(t, e, func(tx pgx.Tx) error {
			return svc.ReleaseAll(context.Background(), tx, principal(a), "pr_revision", r)
		})
	}
	if err := rel(r1); err != nil {
		t.Fatal(err)
	}
	if err := rel(r1); err != nil {
		t.Fatalf("release ulang harus idempoten: %v", err)
	}
	if err := rel(ref()); !errors.Is(err, budget.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	for _, id := range []string{orgID, deptID} {
		if m := get(t, e, a, id); m["reserved_amount"] != "0.00" {
			t.Fatalf("setelah release reserved harus 0: %v", m)
		}
	}

	// rekonsiliasi: saldo ter-cache == hasil ledger
	var mismatches int
	err := e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM budgets b WHERE b.organization_id=$1 AND b.reserved_amount <>
		COALESCE((SELECT SUM(CASE type WHEN 'reserve' THEN amount WHEN 'release' THEN -amount ELSE 0 END)
		FROM budget_transactions WHERE budget_id=b.id),0)`, a.Org).Scan(&mismatches)
	if err != nil || mismatches != 0 {
		t.Fatalf("rekonsiliasi gagal: mismatches=%d err=%v", mismatches, err)
	}

	// endpoint ledger: 2 budget x (reserve + release) -> departemen punya 2 baris
	st, _, raw := e.Call(t, "GET", "/budgets/"+deptID+"/transactions?limit=1", a.Token, nil)
	var p struct {
		Items []struct {
			Type, Amount string
		} `json:"items"`
		NextCursor string `json:"next_cursor"`
	}
	_ = json.Unmarshal(raw, &p)
	if st != 200 || len(p.Items) != 1 || p.Items[0].Type != "release" || p.Items[0].Amount != "100.50" || p.NextCursor == "" {
		t.Fatalf("ledger halaman 1: %d %s", st, raw)
	}
	_, _, raw = e.Call(t, "GET", "/budgets/"+deptID+"/transactions?limit=1&cursor="+p.NextCursor, a.Token, nil)
	p.Items, p.NextCursor = nil, ""
	_ = json.Unmarshal(raw, &p)
	if len(p.Items) != 1 || p.Items[0].Type != "reserve" || p.NextCursor != "" {
		t.Fatalf("ledger halaman 2: %s", raw)
	}
}

func TestOrganizationCapAndDatabaseGuards(t *testing.T) {
	e := testutil.New(t, migrations)
	a := e.Register(t, "Budget Cap Org")
	svc := budget.NewService(e.Pool)
	d1, d2 := createDept(t, e, a, "C1"), createDept(t, e, a, "C2")
	createBudget(t, e, a, 2026, nil, 150)
	createBudget(t, e, a, 2026, d1, 100)
	createBudget(t, e, a, 2026, d2, 100)

	if err := reserve(t, e, svc, a, d1, 2026, "100", "pr_revision", newUUID()); err != nil {
		t.Fatal(err)
	}
	// d2 masih punya 100, tetapi budget organisasi hanya menyisakan 50
	if err := reserve(t, e, svc, a, d2, 2026, "60", "pr_revision", newUUID()); !errors.Is(err, budget.ErrInsufficient) {
		t.Fatalf("batas organisasi harus menolak, got %v", err)
	}
	if err := reserve(t, e, svc, a, d2, 2026, "50", "pr_revision", newUUID()); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	// pagar database: UPDATE langsung yang melampaui budget ditolak
	if _, err := e.Pool.Exec(ctx, `UPDATE budgets SET used_amount=used_amount+1000 WHERE organization_id=$1`, a.Org); err == nil ||
		!strings.Contains(err.Error(), "budgets_not_overspent") {
		t.Fatalf("CHECK budgets_not_overspent harus menolak, got %v", err)
	}
	// ledger append-only
	if _, err := e.Pool.Exec(ctx, `UPDATE budget_transactions SET amount=1 WHERE organization_id=$1`, a.Org); err == nil {
		t.Fatal("UPDATE ledger harus ditolak")
	}
	if _, err := e.Pool.Exec(ctx, `DELETE FROM budget_transactions WHERE organization_id=$1`, a.Org); err == nil {
		t.Fatal("DELETE ledger harus ditolak")
	}
}

// Concurrency (NFR-04, AC-09): banyak reservation bersamaan tidak boleh melampaui budget
// departemen maupun batas organisasi, dan tidak boleh deadlock.
func TestConcurrentReservationsNeverOverspend(t *testing.T) {
	e := testutil.New(t, migrations)
	a := e.Register(t, "Budget Race Org")
	svc := budget.NewService(e.Pool)
	d1, d2 := createDept(t, e, a, "X1"), createDept(t, e, a, "X2")
	orgID := createBudget(t, e, a, 2026, nil, 150)
	b1 := createBudget(t, e, a, 2026, d1, 100)
	b2 := createBudget(t, e, a, 2026, d2, 100)

	var ok, insufficient, other atomic.Int32
	var wg sync.WaitGroup
	for _, d := range []string{d1, d2} {
		for i := 0; i < 10; i++ { // 20 x 20 = 400 diminta; dept membolehkan 5+5, organisasi hanya 7
			wg.Add(1)
			go func(dept string) {
				defer wg.Done()
				err := reserve(t, e, svc, a, dept, 2026, "20", "pr_revision", newUUID())
				switch {
				case err == nil:
					ok.Add(1)
				case errors.Is(err, budget.ErrInsufficient):
					insufficient.Add(1)
				default:
					other.Add(1)
					t.Errorf("error tak terduga: %v", err)
				}
			}(d)
		}
	}
	wg.Wait()

	if ok.Load() != 7 || insufficient.Load() != 13 || other.Load() != 0 {
		t.Fatalf("ok=%d insufficient=%d other=%d, want 7/13/0", ok.Load(), insufficient.Load(), other.Load())
	}
	if m := get(t, e, a, orgID); m["reserved_amount"] != "140.00" || m["available_amount"] != "10.00" {
		t.Fatalf("org: %v", m)
	}
	r1, r2 := get(t, e, a, b1)["reserved_amount"], get(t, e, a, b2)["reserved_amount"]
	if r1 == "0.00" && r2 == "0.00" || r1 == r2 && r1 == "100.00" {
		t.Fatalf("distribusi dept tidak masuk akal: %v %v", r1, r2)
	}
	var mismatches int
	_ = e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM budgets b WHERE b.organization_id=$1 AND b.reserved_amount <>
		COALESCE((SELECT SUM(CASE type WHEN 'reserve' THEN amount WHEN 'release' THEN -amount ELSE 0 END)
		FROM budget_transactions WHERE budget_id=b.id),0)`, a.Org).Scan(&mismatches)
	if mismatches != 0 {
		t.Fatalf("ledger tidak cocok dengan saldo: %d", mismatches)
	}
}

func TestTenantIsolationAndAudit(t *testing.T) {
	e := testutil.New(t, migrations)
	a := e.Register(t, "Budget Tenant A")
	b := e.Register(t, "Budget Tenant B")
	bID := createBudget(t, e, b, 2026, nil, 777)
	aID := createBudget(t, e, a, 2026, nil, 1)

	for _, c := range []struct{ method, path string }{
		{"GET", "/budgets/" + bID}, {"PATCH", "/budgets/" + bID}, {"GET", "/budgets/" + bID + "/transactions"}, {"GET", "/budgets/x"},
	} {
		if st, _, _ := e.Call(t, c.method, c.path, a.Token, map[string]any{"amount": 1}); st != 404 {
			t.Fatalf("%s %s want 404, got %d", c.method, c.path, st)
		}
	}
	if _, _, raw := e.Call(t, "GET", "/budgets", a.Token, nil); strings.Contains(string(raw), "777") {
		t.Fatalf("daftar bocor: %s", raw)
	}
	// reservation lintas organisasi tidak menemukan budget milik organisasi lain
	svc := budget.NewService(e.Pool)
	dept := createDept(t, e, b, "Z1")
	createBudget(t, e, b, 2026, dept, 100)
	if err := reserve(t, e, svc, a, dept, 2026, "10", "pr_revision", newUUID()); !errors.Is(err, budget.ErrNoBudget) {
		t.Fatalf("lintas organisasi want ErrNoBudget, got %v", err)
	}

	e.Call(t, "PATCH", "/budgets/"+aID, a.Token, map[string]any{"amount": 2})
	_, _, raw := e.Call(t, "GET", "/audit-logs?entity_type=budget&entity_id="+aID, a.Token, nil)
	var p struct {
		Items []struct{ Action string } `json:"items"`
	}
	_ = json.Unmarshal(raw, &p)
	got := map[string]int{}
	for _, it := range p.Items {
		got[it.Action]++
	}
	if got["budget.create"] != 1 || got["budget.update"] != 1 {
		t.Fatalf("audit: %v", got)
	}
}

func newUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
