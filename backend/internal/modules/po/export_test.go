package po_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/procura/procura/backend/internal/testutil"
)

func auditCount(t *testing.T, w *world, action string) int {
	t.Helper()
	var n int
	if err := w.e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE organization_id=$1 AND action=$2`, w.owner.Org, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestExportPurchaseOrders(t *testing.T) {
	w := newWorld(t, "Export PO Org")
	pr, ids := w.pr(t, true)
	st, m, raw := w.e.Call(t, "POST", "/vendors", w.proc.Token, map[string]string{"code": "VX", "name": "=cmd|' /C calc'!A0"})
	if st != 201 {
		t.Fatalf("vendor: %d %s", st, raw)
	}
	v := m["id"].(string)
	po1 := w.createPO(t, pr, v, line(ids[0], 4, 90))["id"].(string)
	w.createPO(t, pr, v, line(ids[1], 2, 100))
	w.e.Call(t, "POST", "/purchase-orders/"+po1+"/issue", w.proc.Token, nil)

	st, hdr, raw := w.e.GetRaw(t, "/purchase-orders/export.csv", w.proc.Token)
	if st != http.StatusOK || !strings.Contains(hdr.Get("Content-Disposition"), "purchase-orders-") {
		t.Fatalf("export PO: %d %v", st, hdr)
	}
	recs := testutil.ParseCSV(t, raw)
	if len(recs) != 3 {
		t.Fatalf("header + 2 PO, got %d", len(recs))
	}
	if vend := testutil.CSVColumn(t, recs, "Vendor"); !testutil.ContainsStr(vend, "'=cmd|' /C calc'!A0") {
		t.Fatalf("nama vendor berawalan = harus dinetralkan: %v", vend)
	}
	if !testutil.ContainsStr(testutil.CSVColumn(t, recs, "Nomor"), fmt.Sprintf("PO-%d-00001", year)) || !testutil.ContainsStr(testutil.CSVColumn(t, recs, "Total"), "360.00") {
		t.Fatalf("nomor dan total: %v", recs)
	}

	_, _, raw = w.e.GetRaw(t, "/purchase-orders/export.csv?status=issued", w.proc.Token)
	if recs := testutil.ParseCSV(t, raw); len(recs) != 2 || testutil.CSVColumn(t, recs, "Status")[0] != "issued" {
		t.Fatalf("filter status: %v", recs)
	}
	// hak: tanpa po.read (requester) ditolak; organisasi lain kosong
	if st, _, _ := w.e.GetRaw(t, "/purchase-orders/export.csv", w.req.Token); st != 403 {
		t.Fatalf("requester tanpa po.read harus 403, got %d", st)
	}
	foreign := w.e.Register(t, "Export PO Foreign")
	if _, _, raw := w.e.GetRaw(t, "/purchase-orders/export.csv", foreign.Token); len(testutil.ParseCSV(t, raw)) != 1 {
		t.Fatalf("organisasi lain tidak boleh melihat PO")
	}
	if auditCount(t, w, "po.export") != 2 {
		t.Fatalf("audit po.export harus 2 (yang ditolak/403 tidak tercatat sebagai export): %d", auditCount(t, w, "po.export"))
	}
}
