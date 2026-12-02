package po_test

import (
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// parseCSV memeriksa BOM UTF-8 lalu mengurai CSV; baris pertama = header.
func parseCSV(t *testing.T, raw []byte) [][]string {
	t.Helper()
	s := string(raw)
	if !strings.HasPrefix(s, "\xEF\xBB\xBF") {
		t.Fatalf("CSV harus berawalan BOM UTF-8: %q", s[:min(len(s), 20)])
	}
	recs, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(s, "\xEF\xBB\xBF"))).ReadAll()
	if err != nil {
		t.Fatalf("CSV tidak valid: %v\n%s", err, s)
	}
	return recs
}

func column(t *testing.T, recs [][]string, name string) []string {
	t.Helper()
	for i, h := range recs[0] {
		if h == name {
			var out []string
			for _, r := range recs[1:] {
				out = append(out, r[i])
			}
			return out
		}
	}
	t.Fatalf("kolom %q tidak ada: %v", name, recs[0])
	return nil
}

func contains(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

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
	recs := parseCSV(t, raw)
	if len(recs) != 4 {
		t.Fatalf("header + 3 PR, got %d baris", len(recs))
	}
	titles := column(t, recs, "Judul")
	// formula injection dinetralkan; koma di-escape benar sehingga tetap satu sel
	if !contains(titles, "'"+formula) || contains(titles, formula) {
		t.Fatalf("judul berawalan = harus diberi apostrof: %v", titles)
	}
	if !contains(titles, "Kursi, ergonomis") {
		t.Fatalf("koma dalam sel harus utuh: %v", titles)
	}
	if got := column(t, recs, "Total"); !contains(got, "10.00") {
		t.Fatalf("total harus angka apa adanya dari server: %v", got)
	}

	// filter status mengikuti daftar
	_, _, raw = w.e.GetRaw(t, "/purchase-requests/export.csv?status=cancelled", w.req.Token)
	if recs := parseCSV(t, raw); len(recs) != 2 || column(t, recs, "Status")[0] != "cancelled" {
		t.Fatalf("filter status: %v", recs)
	}
	if st, _, _ := w.e.GetRaw(t, "/purchase-requests/export.csv?status=ngawur", w.req.Token); st != 422 {
		t.Fatalf("filter tidak valid harus 422, got %d", st)
	}
	if st, _, _ := w.e.GetRaw(t, "/purchase-requests/export.csv?mine=bukan", w.req.Token); st != 422 {
		t.Fatalf("mine tidak valid harus 422, got %d", st)
	}

	// cakupan mengikuti hak baca: requester lain (hanya pr.read) tidak melihat PR orang lain; owner (pr.read_all) melihat semua
	other := w.e.Invite(t, w.owner, "requester")
	if _, _, raw := w.e.GetRaw(t, "/purchase-requests/export.csv", other.Token); len(parseCSV(t, raw)) != 1 {
		t.Fatalf("requester lain tidak boleh mengekspor PR orang lain")
	}
	if _, _, raw := w.e.GetRaw(t, "/purchase-requests/export.csv", w.owner.Token); len(parseCSV(t, raw)) != 4 {
		t.Fatalf("owner harus melihat seluruh organisasi")
	}
	// tanpa hak baca PR sama sekali (admin) dan tanpa token
	admin := w.e.Invite(t, w.owner, "admin")
	if st, _, _ := w.e.GetRaw(t, "/purchase-requests/export.csv", admin.Token); st != 403 {
		t.Fatalf("admin tanpa pr.read harus 403, got %d", st)
	}
	if st, _, _ := w.e.GetRaw(t, "/purchase-requests/export.csv", ""); st != 401 {
		t.Fatalf("tanpa token harus 401, got %d", st)
	}
	// isolasi tenant: organisasi lain tidak melihat satu pun baris
	foreign := w.e.Register(t, "Export PR Foreign")
	if _, _, raw := w.e.GetRaw(t, "/purchase-requests/export.csv", foreign.Token); len(parseCSV(t, raw)) != 1 {
		t.Fatalf("organisasi lain tidak boleh melihat data")
	}
	// jalur statis tidak bentrok dengan /{id}
	if st, _, _ := w.e.GetRaw(t, "/purchase-requests/"+cancelled, w.req.Token); st != 200 {
		t.Fatalf("detail PR tetap berfungsi: %d", st)
	}

	// setiap export tercatat di audit trail beserta jumlah barisnya
	// 4 export berhasil di organisasi ini (requester, filter cancelled, requester lain, owner); yang ditolak 401/403/422 dan organisasi lain tidak tercatat
	if n := auditCount(t, w, "pr.export"); n != 4 {
		t.Fatalf("audit pr.export: %d", n)
	}
	var rows int
	if err := w.e.Pool.QueryRow(context.Background(),
		`SELECT (metadata->>'rows')::int FROM audit_logs WHERE organization_id=$1 AND action='pr.export' AND metadata->>'status'='cancelled'`, w.owner.Org).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("audit memuat jumlah baris dan filter: rows=%d err=%v", rows, err)
	}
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
	recs := parseCSV(t, raw)
	if len(recs) != 3 {
		t.Fatalf("header + 2 PO, got %d", len(recs))
	}
	if vend := column(t, recs, "Vendor"); !contains(vend, "'=cmd|' /C calc'!A0") {
		t.Fatalf("nama vendor berawalan = harus dinetralkan: %v", vend)
	}
	if !contains(column(t, recs, "Nomor"), fmt.Sprintf("PO-%d-00001", year)) || !contains(column(t, recs, "Total"), "360.00") {
		t.Fatalf("nomor dan total: %v", recs)
	}

	_, _, raw = w.e.GetRaw(t, "/purchase-orders/export.csv?status=issued", w.proc.Token)
	if recs := parseCSV(t, raw); len(recs) != 2 || column(t, recs, "Status")[0] != "issued" {
		t.Fatalf("filter status: %v", recs)
	}
	// hak: tanpa po.read (requester) ditolak; organisasi lain kosong
	if st, _, _ := w.e.GetRaw(t, "/purchase-orders/export.csv", w.req.Token); st != 403 {
		t.Fatalf("requester tanpa po.read harus 403, got %d", st)
	}
	foreign := w.e.Register(t, "Export PO Foreign")
	if _, _, raw := w.e.GetRaw(t, "/purchase-orders/export.csv", foreign.Token); len(parseCSV(t, raw)) != 1 {
		t.Fatalf("organisasi lain tidak boleh melihat PO")
	}
	if auditCount(t, w, "po.export") != 2 {
		t.Fatalf("audit po.export harus 2 (yang ditolak/403 tidak tercatat sebagai export): %d", auditCount(t, w, "po.export"))
	}
}

func TestExportBudgetLedger(t *testing.T) {
	w := newWorld(t, "Export Ledger Org")
	pr, ids := w.pr(t, true) // reservation 2000
	v := w.vendor(t, "V1")
	po := w.createPO(t, pr, v, line(ids[0], 4, 90))["id"].(string)
	w.e.Call(t, "POST", "/purchase-orders/"+po+"/issue", w.proc.Token, nil)

	st, hdr, raw := w.e.GetRaw(t, "/budgets/"+w.budgetID+"/transactions/export.csv", w.fin.Token)
	if st != http.StatusOK || !strings.Contains(hdr.Get("Content-Disposition"), "-ledger-") {
		t.Fatalf("export ledger: %d %v", st, hdr)
	}
	recs := parseCSV(t, raw)
	types, amounts := column(t, recs, "Jenis"), column(t, recs, "Jumlah")
	if len(recs) != 3 || !contains(types, "reserve") || !contains(types, "consume") || !contains(amounts, "2000.00") || !contains(amounts, "360.00") {
		t.Fatalf("ledger: %v", recs)
	}
	// terbaru dulu: consume (PO terbit) mendahului reserve (approval)
	if types[0] != "consume" {
		t.Fatalf("urutan harus terbaru dulu: %v", types)
	}
	// requester tanpa budget.read ditolak; budget milik organisasi lain tidak ditemukan; id tidak valid
	if st, _, _ := w.e.GetRaw(t, "/budgets/"+w.budgetID+"/transactions/export.csv", w.req.Token); st != 403 {
		t.Fatalf("tanpa budget.read harus 403, got %d", st)
	}
	foreign := w.e.Register(t, "Export Ledger Foreign")
	if st, _, _ := w.e.GetRaw(t, "/budgets/"+w.budgetID+"/transactions/export.csv", foreign.Token); st != 404 {
		t.Fatalf("budget organisasi lain harus 404, got %d", st)
	}
	if st, _, _ := w.e.GetRaw(t, "/budgets/bukan-uuid/transactions/export.csv", w.fin.Token); st != 404 {
		t.Fatalf("id tidak valid harus 404, got %d", st)
	}
	if auditCount(t, w, "budget.export") != 1 {
		t.Fatalf("audit budget.export: %d", auditCount(t, w, "budget.export"))
	}
}
