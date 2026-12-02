package attachment_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/procura/procura/backend/internal/modules/attachment"
	"github.com/procura/procura/backend/internal/testutil"
)

var (
	samplePDF  = []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n%%EOF\n")
	sampleJPEG = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01, 0x01, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0xFF, 0xD9}
	samplePNG  = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D, 'I', 'H', 'D', 'R', 0, 0, 0, 1, 0, 0, 0, 1, 8, 2, 0, 0, 0}
	fakePDF    = []byte("<html><script>alert(1)</script></html>")
	zipOffice  = []byte{'P', 'K', 0x03, 0x04, 0x14, 0x00, 0x00, 0x00}
)

func TestDetectAllowedContentType(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want string
		ok   bool
	}{
		{"pdf", samplePDF, "application/pdf", true},
		{"jpeg", sampleJPEG, "image/jpeg", true},
		{"png", samplePNG, "image/png", true},
		{"spoofed_html", fakePDF, "", false},
		{"office_zip", zipOffice, "", false},
		{"empty", nil, "", false},
	}
	for _, tc := range cases {
		got, ok := attachment.DetectAllowedContentType(tc.data)
		if ok != tc.ok || got != tc.want {
			t.Errorf("%s: got (%q, %v), want (%q, %v)", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSanitizeFilename(t *testing.T) {
	if got := attachment.SanitizeFilename(`../../etc/passwd.pdf`, "application/pdf"); got != "passwd.pdf" {
		t.Fatalf("path traversal: got %q", got)
	}
	if got := attachment.SanitizeFilename(`C:\Users\me\nota "1".png`, "image/png"); got != "nota 1.png" {
		t.Fatalf("windows path: got %q", got)
	}
	if got := attachment.SanitizeFilename("..", "image/jpeg"); got != "attachment.jpg" {
		t.Fatalf("fallback: got %q", got)
	}
}

type world struct {
	e                                     *testutil.Env
	owner, req, otherReq, appr, proc, fin testutil.Actor
	dept, vendorID                        string
}

func newWorld(t *testing.T, org string) *world {
	t.Helper()
	e := testutil.New(t, "../../../migrations")
	owner := e.Register(t, org)
	req := e.Invite(t, owner, "requester")
	otherReq := e.Invite(t, owner, "requester")
	appr := e.Invite(t, owner, "dept_manager")
	proc := e.Invite(t, owner, "procurement")
	fin := e.Invite(t, owner, "finance")

	st, d, raw := e.Call(t, "POST", "/departments", owner.Token, map[string]string{"code": "OPS", "name": "Operasional"})
	if st != 201 {
		t.Fatalf("dept: %d %s", st, raw)
	}
	dept := d["id"].(string)
	e.Call(t, "PUT", "/departments/"+dept+"/members/"+req.Membership, owner.Token, nil)
	e.Call(t, "PUT", "/departments/"+dept+"/members/"+otherReq.Membership, owner.Token, nil)

	year := time.Now().UTC().Year()
	st, _, raw = e.Call(t, "POST", "/budgets", fin.Token, map[string]any{"fiscal_year": year, "department_id": dept, "amount": "1000000"})
	if st != 201 {
		t.Fatalf("budget: %d %s", st, raw)
	}
	st, _, raw = e.Call(t, "PUT", "/workflows/default", owner.Token, map[string]any{
		"stages": []map[string]any{{"name": "Approval", "approvers": []map[string]any{{"type": "membership", "membership_id": appr.Membership}}}},
	})
	if st != 200 {
		t.Fatalf("workflow: %d %s", st, raw)
	}
	st, v, raw := e.Call(t, "POST", "/vendors", proc.Token, map[string]string{"code": "V-ATT", "name": "Vendor Lampiran"})
	if st != 201 {
		t.Fatalf("vendor: %d %s", st, raw)
	}
	return &world{e: e, owner: owner, req: req, otherReq: otherReq, appr: appr, proc: proc, fin: fin, dept: dept, vendorID: v["id"].(string)}
}

func (w *world) createPR(t *testing.T) (string, string) {
	t.Helper()
	st, m, raw := w.e.Call(t, "POST", "/purchase-requests", w.req.Token, map[string]any{
		"department_id": w.dept, "title": "Pengadaan Laptop",
		"items": []map[string]any{{"description": "Laptop", "quantity": 2, "unit": "unit", "unit_price": "10000"}},
	})
	if st != 201 {
		t.Fatalf("create pr: %d %s", st, raw)
	}
	prID := m["id"].(string)
	rev := m["revision"].(map[string]any)
	itemID := rev["items"].([]any)[0].(map[string]any)["id"].(string)
	return prID, itemID
}

func TestAttachmentsPRQuotationPO(t *testing.T) {
	w := newWorld(t, "Attachment Org")
	prID, prItemID := w.createPR(t)

	// 1. Upload valid PDF, JPG, PNG pada PR draft
	st, att1, raw := w.e.Upload(t, "/purchase-requests/"+prID+"/attachments", w.req.Token, "spesifikasi.pdf", samplePDF)
	if st != http.StatusCreated {
		t.Fatalf("upload pdf: %d %s", st, raw)
	}
	att1ID := att1["id"].(string)
	if att1["content_type"] != "application/pdf" {
		t.Fatalf("content_type: %v", att1["content_type"])
	}

	// Tolak berkas palsu (.pdf berisi HTML) dan berkas Office (.docx/zip)
	if st, _, _ := w.e.Upload(t, "/purchase-requests/"+prID+"/attachments", w.req.Token, "palsu.pdf", fakePDF); st != http.StatusUnprocessableEntity {
		t.Fatalf("spoofed pdf harus 422, got %d", st)
	}
	if st, _, _ := w.e.Upload(t, "/purchase-requests/"+prID+"/attachments", w.req.Token, "dok.docx", zipOffice); st != http.StatusUnprocessableEntity {
		t.Fatalf("office file harus 422, got %d", st)
	}

	// Tolak ukuran > 10 MB
	oversized := append(append([]byte{}, samplePDF...), bytes.Repeat([]byte("A"), attachment.MaxFileSize)...)
	if st, _, _ := w.e.Upload(t, "/purchase-requests/"+prID+"/attachments", w.req.Token, "besar.pdf", oversized); st != http.StatusRequestEntityTooLarge {
		t.Fatalf("file > 10 MB harus 413, got %d", st)
	}

	// Download sukses dengan header aman
	st, hdr, body := w.e.GetRaw(t, "/attachments/"+att1ID+"/download", w.req.Token)
	if st != http.StatusOK {
		t.Fatalf("download: %d", st)
	}
	if !bytes.Equal(body, samplePDF) {
		t.Fatalf("isi download tidak cocok")
	}
	if hdr.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(hdr.Get("Content-Disposition"), "attachment;") || hdr.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("header download tidak aman: %v", hdr)
	}

	// Isolasi akses: requester lain tidak bisa baca/download; tenant lain 404
	if st, _, _ := w.e.GetRaw(t, "/purchase-requests/"+prID+"/attachments", w.otherReq.Token); st != http.StatusNotFound {
		t.Fatalf("requester lain harus 404, got %d", st)
	}
	if st, _, _ := w.e.GetRaw(t, "/attachments/"+att1ID+"/download", w.otherReq.Token); st != http.StatusNotFound {
		t.Fatalf("download requester lain harus 404, got %d", st)
	}
	foreign := w.e.Register(t, "Foreign Att Org")
	if st, _, _ := w.e.GetRaw(t, "/attachments/"+att1ID+"/download", foreign.Token); st != http.StatusNotFound {
		t.Fatalf("tenant lain harus 404, got %d", st)
	}

	// Batas maksimal 10 berkas per dokumen (sudah ada 1, tambah 9 -> ke-11 ditolak 409)
	for i := 2; i <= 10; i++ {
		data := samplePNG
		name := fmt.Sprintf("foto-%d.png", i)
		if i%2 == 0 {
			data = sampleJPEG
			name = fmt.Sprintf("foto-%d.jpg", i)
		}
		if st, _, raw := w.e.Upload(t, "/purchase-requests/"+prID+"/attachments", w.req.Token, name, data); st != http.StatusCreated {
			t.Fatalf("upload #%d gagal: %d %s", i, st, raw)
		}
	}
	if st, _, _ := w.e.Upload(t, "/purchase-requests/"+prID+"/attachments", w.req.Token, "ke11.pdf", samplePDF); st != http.StatusConflict {
		t.Fatalf("berkas ke-11 harus 409, got %d", st)
	}

	// Hapus 1 berkas saat draft berhasil
	if st, _, raw := w.e.Call(t, "DELETE", "/attachments/"+att1ID, w.req.Token, nil); st != http.StatusNoContent {
		t.Fatalf("delete draft attachment: %d %s", st, raw)
	}

	// Submit PR -> tidak bisa lagi upload/hapus lampiran PR; approver yang bertugas boleh baca & download
	if st, _, raw := w.e.Call(t, "POST", "/purchase-requests/"+prID+"/submit", w.req.Token, nil); st != http.StatusOK {
		t.Fatalf("submit pr: %d %s", st, raw)
	}
	if st, _, _ := w.e.Upload(t, "/purchase-requests/"+prID+"/attachments", w.req.Token, "terlambat.pdf", samplePDF); st != http.StatusConflict {
		t.Fatalf("upload setelah submit harus 409, got %d", st)
	}
	st, listPR, raw := w.e.Call(t, "GET", "/purchase-requests/"+prID+"/attachments", w.appr.Token, nil)
	if st != http.StatusOK || len(listPR["items"].([]any)) != 9 {
		t.Fatalf("approver harus bisa membaca 9 lampiran PR: %d %s", st, raw)
	}
	firstAttID := listPR["items"].([]any)[0].(map[string]any)["id"].(string)
	if st, _, _ := w.e.GetRaw(t, "/attachments/"+firstAttID+"/download", w.appr.Token); st != http.StatusOK {
		t.Fatalf("approver harus bisa download lampiran PR, got %d", st)
	}

	// Approve PR -> buat Quotation -> upload & baca lampiran Quotation
	if st, _, raw := w.e.Call(t, "POST", "/purchase-requests/"+prID+"/approve", w.appr.Token, nil); st != http.StatusOK {
		t.Fatalf("approve pr: %d %s", st, raw)
	}
	st, q, raw := w.e.Call(t, "POST", "/purchase-requests/"+prID+"/quotations", w.proc.Token, map[string]any{
		"vendor_id": w.vendorID,
		"items":     []map[string]any{{"pr_item_id": prItemID, "unit_price": "9500"}},
	})
	if st != http.StatusCreated {
		t.Fatalf("create quotation: %d %s", st, raw)
	}
	qID := q["id"].(string)
	if st, _, raw := w.e.Upload(t, "/quotations/"+qID+"/attachments", w.proc.Token, "penawaran.pdf", samplePDF); st != http.StatusCreated {
		t.Fatalf("upload quotation attachment: %d %s", st, raw)
	}
	// Requester tanpa quotation.read ditolak 403
	if st, _, _ := w.e.GetRaw(t, "/quotations/"+qID+"/attachments", w.req.Token); st != http.StatusForbidden {
		t.Fatalf("requester tanpa quotation.read harus 403, got %d", st)
	}

	// Buat PO draft -> upload lampiran PO -> issue PO -> upload/delete ditolak 409, download tetap 200
	st, poObj, raw := w.e.Call(t, "POST", "/purchase-requests/"+prID+"/purchase-orders", w.proc.Token, map[string]any{
		"vendor_id": w.vendorID,
		"items":     []map[string]any{{"pr_item_id": prItemID, "quantity": 2, "unit_price": "9500"}},
	})
	if st != http.StatusCreated {
		t.Fatalf("create po: %d %s", st, raw)
	}
	poID := poObj["id"].(string)
	st, poAtt, raw := w.e.Upload(t, "/purchase-orders/"+poID+"/attachments", w.proc.Token, "draft-po.png", samplePNG)
	if st != http.StatusCreated {
		t.Fatalf("upload po attachment: %d %s", st, raw)
	}
	poAttID := poAtt["id"].(string)
	if st, _, raw := w.e.Call(t, "POST", "/purchase-orders/"+poID+"/issue", w.proc.Token, nil); st != http.StatusOK {
		t.Fatalf("issue po: %d %s", st, raw)
	}
	if st, _, _ := w.e.Upload(t, "/purchase-orders/"+poID+"/attachments", w.proc.Token, "susulan.pdf", samplePDF); st != http.StatusConflict {
		t.Fatalf("upload pada PO terbit harus 409, got %d", st)
	}
	if st, _, _ := w.e.Call(t, "DELETE", "/attachments/"+poAttID, w.proc.Token, nil); st != http.StatusConflict {
		t.Fatalf("hapus pada PO terbit harus 409, got %d", st)
	}
	if st, _, _ := w.e.GetRaw(t, "/attachments/"+poAttID+"/download", w.fin.Token); st != http.StatusOK {
		t.Fatalf("finance (po.read) harus bisa download lampiran PO terbit, got %d", st)
	}

	// Audit trail mencatat upload dan delete
	var uploads, deletes int
	if err := w.e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE organization_id=$1 AND action='attachment.upload'`, w.owner.Org).Scan(&uploads); err != nil {
		t.Fatal(err)
	}
	if err := w.e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE organization_id=$1 AND action='attachment.delete'`, w.owner.Org).Scan(&deletes); err != nil {
		t.Fatal(err)
	}
	if uploads != 12 || deletes != 1 {
		t.Fatalf("audit attachment: uploads=%d deletes=%d, want 12 and 1", uploads, deletes)
	}
}
