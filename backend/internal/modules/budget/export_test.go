package budget_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/procura/procura/backend/internal/testutil"
)

func TestExportBudgetLedger(t *testing.T) {
	e := testutil.New(t, migrations)
	owner := e.Register(t, "Export Ledger Org")
	req := e.Invite(t, owner, "requester")
	mgr := e.Invite(t, owner, "dept_manager")
	proc := e.Invite(t, owner, "procurement")
	fin := e.Invite(t, owner, "finance")

	dept := createDept(t, e, owner, "OPS")
	e.Call(t, "PUT", "/departments/"+dept+"/members/"+req.Membership, owner.Token, nil)
	e.Call(t, "PUT", "/workflows/default", owner.Token, map[string]any{"stages": []any{map[string]any{
		"name": "Manajer", "approvers": []any{map[string]any{"type": "membership", "membership_id": mgr.Membership}}}}})
	budgetID := createBudget(t, e, owner, time.Now().UTC().Year(), dept, 10000)

	// Buat PR -> submit -> approve (reserve 2000) -> PO -> issue (consume 360)
	st, prObj, raw := e.Call(t, "POST", "/purchase-requests", req.Token, map[string]any{
		"department_id": dept, "title": "Kebutuhan",
		"items": []map[string]any{{"description": "A", "quantity": 10, "unit": "pcs", "unit_price": "200"}}})
	if st != 201 {
		t.Fatalf("pr: %d %s", st, raw)
	}
	prID := prObj["id"].(string)
	itemID := prObj["revision"].(map[string]any)["items"].([]any)[0].(map[string]any)["id"].(string)
	e.Call(t, "POST", "/purchase-requests/"+prID+"/submit", req.Token, nil)
	e.Call(t, "POST", "/purchase-requests/"+prID+"/approve", mgr.Token, nil)

	st, vObj, raw := e.Call(t, "POST", "/vendors", proc.Token, map[string]string{"code": "V1", "name": "Vendor 1"})
	if st != 201 {
		t.Fatalf("vendor: %d %s", st, raw)
	}
	st, poObj, raw := e.Call(t, "POST", "/purchase-requests/"+prID+"/purchase-orders", proc.Token, map[string]any{
		"vendor_id": vObj["id"].(string),
		"items":     []map[string]any{{"pr_item_id": itemID, "quantity": 4, "unit_price": "90"}}})
	if st != 201 {
		t.Fatalf("po: %d %s", st, raw)
	}
	e.Call(t, "POST", "/purchase-orders/"+poObj["id"].(string)+"/issue", proc.Token, nil)

	st, hdr, raw := e.GetRaw(t, "/budgets/"+budgetID+"/transactions/export.csv", fin.Token)
	if st != http.StatusOK || !strings.Contains(hdr.Get("Content-Disposition"), "-ledger-") {
		t.Fatalf("export ledger: %d %v", st, hdr)
	}
	recs := testutil.ParseCSV(t, raw)
	types, amounts := testutil.CSVColumn(t, recs, "Jenis"), testutil.CSVColumn(t, recs, "Jumlah")
	if len(recs) != 3 || !testutil.ContainsStr(types, "reserve") || !testutil.ContainsStr(types, "consume") || !testutil.ContainsStr(amounts, "2000.00") || !testutil.ContainsStr(amounts, "360.00") {
		t.Fatalf("ledger: %v", recs)
	}
	if types[0] != "consume" {
		t.Fatalf("urutan harus terbaru dulu: %v", types)
	}
	if st, _, _ := e.GetRaw(t, "/budgets/"+budgetID+"/transactions/export.csv", req.Token); st != 403 {
		t.Fatalf("tanpa budget.read harus 403, got %d", st)
	}
	foreign := e.Register(t, "Export Ledger Foreign")
	if st, _, _ := e.GetRaw(t, "/budgets/"+budgetID+"/transactions/export.csv", foreign.Token); st != 404 {
		t.Fatalf("budget organisasi lain harus 404, got %d", st)
	}
	if st, _, _ := e.GetRaw(t, "/budgets/bukan-uuid/transactions/export.csv", fin.Token); st != 404 {
		t.Fatalf("id tidak valid harus 404, got %d", st)
	}
	var n int
	if err := e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE organization_id=$1 AND action='budget.export'`, owner.Org).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit budget.export: %d err=%v", n, err)
	}
}
