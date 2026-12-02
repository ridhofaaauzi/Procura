package pr_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/procura/procura/backend/internal/testutil"
)

func (w *world) customPR(t *testing.T, title string) string {
	t.Helper()
	st, m, raw := w.e.Call(t, "POST", "/purchase-requests", w.req.Token, map[string]any{
		"department_id": w.dept, "title": title,
		"items": []map[string]any{{"description": "Item", "quantity": 1, "unit": "unit", "unit_price": "10"}}})
	if st != 201 {
		t.Fatalf("pr: %d %s", st, raw)
	}
	return m["id"].(string)
}

func auditCount(t *testing.T, w *world, action string) int {
	t.Helper()
	var n int
	if err := w.e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE organization_id=$1 AND action=$2`, w.owner.Org, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestExportPurchaseRequests(t *testing.T) {
	w := newWorld(t, "Export PR Org")
	formula := `=HYPERLINK("http://evil.test","klik")`
	w.customPR(t, formula)
	w.customPR(t, "Kursi, ergonomis")
	cancelled := w.customPR(t, "Dibatalkan")
	w.e.Call(t, "POST", "/purchase-requests/"+cancelled+"/cancel", w.req.Token, nil)

	st, hdr, raw := w.e.GetRaw(t, "/purchase-requests/export.csv", w.req.Token)
	if st != http.StatusOK {
		t.Fatalf("export: %d %s", st, raw)
	}
	if ct := hdr.Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Fatalf("content-type: %s", ct)
	}
	if cd := hdr.Get("Content-Disposition"); !strings.HasPrefix(cd, `attachment; filename="purchase-requests-`) || !strings.HasSuffix(cd, `.csv"`) {
		t.Fatalf("content-disposition: %s", cd)
	}
	if hdr.Get("Cache-Control") != "no-store" {
		t.Fatal("export tidak boleh di-cache")
	}
	recs := testutil.ParseCSV(t, raw)
	if len(recs) != 4 {
		t.Fatalf("header + 3 PR, got %d baris", len(recs))
	}
	titles := testutil.CSVColumn(t, recs, "Judul")
	if !testutil.ContainsStr(titles, "'"+formula) || testutil.ContainsStr(titles, formula) {
		t.Fatalf("judul berawalan = harus diberi apostrof: %v", titles)
	}
	if !testutil.ContainsStr(titles, "Kursi, ergonomis") {
		t.Fatalf("koma dalam sel harus utuh: %v", titles)
	}
	if got := testutil.CSVColumn(t, recs, "Total"); !testutil.ContainsStr(got, "10.00") {
		t.Fatalf("total harus angka apa adanya dari server: %v", got)
	}

	// filter status mengikuti daftar
	_, _, raw = w.e.GetRaw(t, "/purchase-requests/export.csv?status=cancelled", w.req.Token)
	if recs := testutil.ParseCSV(t, raw); len(recs) != 2 || testutil.CSVColumn(t, recs, "Status")[0] != "cancelled" {
		t.Fatalf("filter status: %v", recs)
	}
	if st, _, _ := w.e.GetRaw(t, "/purchase-requests/export.csv?status=ngawur", w.req.Token); st != 422 {
		t.Fatalf("filter tidak valid harus 422, got %d", st)
	}
	if st, _, _ := w.e.GetRaw(t, "/purchase-requests/export.csv?mine=bukan", w.req.Token); st != 422 {
		t.Fatalf("mine tidak valid harus 422, got %d", st)
	}

	// cakupan mengikuti hak baca
	other := w.e.Invite(t, w.owner, "requester")
	if _, _, raw := w.e.GetRaw(t, "/purchase-requests/export.csv", other.Token); len(testutil.ParseCSV(t, raw)) != 1 {
		t.Fatalf("requester lain tidak boleh mengekspor PR orang lain")
	}
	if _, _, raw := w.e.GetRaw(t, "/purchase-requests/export.csv", w.owner.Token); len(testutil.ParseCSV(t, raw)) != 4 {
		t.Fatalf("owner harus melihat seluruh organisasi")
	}
	admin := w.e.Invite(t, w.owner, "admin")
	if st, _, _ := w.e.GetRaw(t, "/purchase-requests/export.csv", admin.Token); st != 403 {
		t.Fatalf("admin tanpa pr.read harus 403, got %d", st)
	}
	if st, _, _ := w.e.GetRaw(t, "/purchase-requests/export.csv", ""); st != 401 {
		t.Fatalf("tanpa token harus 401, got %d", st)
	}
	foreign := w.e.Register(t, "Export PR Foreign")
	if _, _, raw := w.e.GetRaw(t, "/purchase-requests/export.csv", foreign.Token); len(testutil.ParseCSV(t, raw)) != 1 {
		t.Fatalf("organisasi lain tidak boleh melihat data")
	}
	if st, _, _ := w.e.GetRaw(t, "/purchase-requests/"+cancelled, w.req.Token); st != 200 {
		t.Fatalf("detail PR tetap berfungsi: %d", st)
	}

	if n := auditCount(t, w, "pr.export"); n != 4 {
		t.Fatalf("audit pr.export: %d", n)
	}
	var rows int
	if err := w.e.Pool.QueryRow(context.Background(),
		`SELECT (metadata->>'rows')::int FROM audit_logs WHERE organization_id=$1 AND action='pr.export' AND metadata->>'status'='cancelled'`, w.owner.Org).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("audit memuat jumlah baris dan filter: rows=%d err=%v", rows, err)
	}
}
