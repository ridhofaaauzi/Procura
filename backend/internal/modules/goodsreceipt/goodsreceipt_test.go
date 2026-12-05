package goodsreceipt_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/procura/procura/backend/internal/testutil"
)

func doJSON(t *testing.T, e *testutil.Env, method, path, token string, body any, dst any) int {
	t.Helper()
	st, _, raw := e.Call(t, method, path, token, body)
	if dst != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, dst); err != nil {
			t.Fatalf("unmarshal %s %s (%d): %v\n%s", method, path, st, err, string(raw))
		}
	}
	return st
}

func setupIssuedPO(t *testing.T) (*testutil.Env, testutil.Actor, testutil.Actor, string, string) {
	t.Helper()
	e := testutil.New(t, "../../../migrations")
	owner := e.Register(t, "PT GRN Test")
	proc := e.Invite(t, owner, "procurement")
	mgr := e.Invite(t, owner, "dept_manager")

	var dept struct {
		ID string `json:"id"`
	}
	st := doJSON(t, e, "POST", "/departments", owner.Token, map[string]any{"code": "OPS", "name": "Operasional"}, &dept)
	if st != 201 {
		t.Fatalf("create dept: %d", st)
	}
	st = doJSON(t, e, "PUT", "/departments/"+dept.ID+"/members/"+owner.Membership, owner.Token, nil, nil)
	if st != 204 && st != 200 {
		t.Fatalf("add member to dept: %d", st)
	}
	st = doJSON(t, e, "PUT", "/workflows/default", owner.Token, map[string]any{
		"stages": []any{
			map[string]any{
				"name":      "Approval",
				"approvers": []any{map[string]any{"type": "membership", "membership_id": mgr.Membership}},
			},
		},
	}, nil)
	if st != 200 {
		t.Fatalf("set workflow: %d", st)
	}
	st = doJSON(t, e, "POST", "/budgets", owner.Token, map[string]any{
		"department_id": dept.ID,
		"fiscal_year":   2026,
		"amount":        "50000000",
	}, nil)
	if st != 201 {
		t.Fatalf("create budget: %d", st)
	}
	var vend struct {
		ID string `json:"id"`
	}
	st = doJSON(t, e, "POST", "/vendors", proc.Token, map[string]any{"code": "V-GRN", "name": "PT Pemasok Barang"}, &vend)
	if st != 201 {
		t.Fatalf("create vendor: %d", st)
	}
	var pr struct {
		ID       string `json:"id"`
		Revision struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		} `json:"revision"`
	}
	st = doJSON(t, e, "POST", "/purchase-requests", owner.Token, map[string]any{
		"department_id": dept.ID,
		"title":         "Pengadaan Monitor",
		"items": []map[string]any{
			{"description": "Monitor 27 inch", "unit": "unit", "quantity": 10, "unit_price": "2000000"},
		},
	}, &pr)
	if st != 201 || len(pr.Revision.Items) != 1 {
		t.Fatalf("create pr: %d %+v", st, pr)
	}
	st = doJSON(t, e, "POST", "/purchase-requests/"+pr.ID+"/submit", owner.Token, nil, nil)
	if st != 200 {
		t.Fatalf("submit pr: %d", st)
	}
	st = doJSON(t, e, "POST", "/purchase-requests/"+pr.ID+"/approve", mgr.Token, map[string]any{"comment": "ok"}, nil)
	if st != 200 {
		t.Fatalf("approve pr: %d", st)
	}

	var po struct {
		ID string `json:"id"`
	}
	st = doJSON(t, e, "POST", "/purchase-requests/"+pr.ID+"/purchase-orders", proc.Token, map[string]any{
		"vendor_id": vend.ID,
		"items": []map[string]any{
			{"pr_item_id": pr.Revision.Items[0].ID, "quantity": "10", "unit_price": "1900000"},
		},
	}, &po)
	if st != 201 {
		t.Fatalf("create po: %d", st)
	}
	st = doJSON(t, e, "POST", "/purchase-orders/"+po.ID+"/issue", proc.Token, nil, nil)
	if st != 200 {
		t.Fatalf("issue po: %d", st)
	}

	// Ambil po_item_id lewat endpoint receipt-status.
	var rs struct {
		Lines []struct {
			POItemID          string `json:"po_item_id"`
			OrderedQuantity   string `json:"ordered_quantity"`
			ReceivedQuantity  string `json:"received_quantity"`
			RemainingQuantity string `json:"remaining_quantity"`
		} `json:"lines"`
		FullyReceived     bool `json:"fully_received"`
		PartiallyReceived bool `json:"partially_received"`
	}
	st = doJSON(t, e, "GET", "/purchase-orders/"+po.ID+"/receipt-status", proc.Token, nil, &rs)
	if st != 200 || len(rs.Lines) != 1 || rs.FullyReceived || rs.PartiallyReceived {
		t.Fatalf("initial receipt-status: %d %+v", st, rs)
	}
	return e, owner, proc, po.ID, rs.Lines[0].POItemID
}

func TestGoodsReceiptFlowAndGuards(t *testing.T) {
	e, owner, proc, poID, poItemID := setupIssuedPO(t)
	foreign := e.Register(t, "PT Asing GRN")

	// 1. Penerimaan parsial pertama (4 dari 10).
	var grn1 struct {
		ID     string `json:"id"`
		Number string `json:"number"`
		Status string `json:"status"`
		Items  []struct {
			QuantityReceived string `json:"quantity_received"`
			Condition        string `json:"condition"`
		} `json:"items"`
	}
	st := doJSON(t, e, "POST", "/purchase-orders/"+poID+"/goods-receipts", proc.Token, map[string]any{
		"received_date":        "2026-04-10",
		"delivery_note_number": "SJ-001",
		"notes":                "Kloter pertama",
		"items": []map[string]any{
			{"po_item_id": poItemID, "quantity_received": "4", "condition": "good"},
		},
	}, &grn1)
	if st != 201 || !strings.HasPrefix(grn1.Number, "GRN-") || grn1.Status != "recorded" {
		t.Fatalf("create grn1: %d %+v", st, grn1)
	}

	// 2. Cek receipt-status -> partially_received = true, remaining = 6.
	var rs struct {
		Lines []struct {
			RemainingQuantity string `json:"remaining_quantity"`
			ReceivedQuantity  string `json:"received_quantity"`
		} `json:"lines"`
		FullyReceived     bool `json:"fully_received"`
		PartiallyReceived bool `json:"partially_received"`
	}
	st = doJSON(t, e, "GET", "/purchase-orders/"+poID+"/receipt-status", proc.Token, nil, &rs)
	if st != 200 || rs.FullyReceived || !rs.PartiallyReceived || rs.Lines[0].RemainingQuantity != "6.000" {
		t.Fatalf("partial receipt-status: %d %+v", st, rs)
	}

	// 3. Over-receive (7 > sisa 6) harus ditolak 409.
	st = doJSON(t, e, "POST", "/purchase-orders/"+poID+"/goods-receipts", proc.Token, map[string]any{
		"received_date": "2026-04-11",
		"items": []map[string]any{
			{"po_item_id": poItemID, "quantity_received": "7", "condition": "good"},
		},
	}, nil)
	if st != 409 {
		t.Fatalf("expected 409 over-receive, got %d", st)
	}

	// 4. PO yang sudah punya GRN aktif tidak boleh dibatalkan (409).
	st = doJSON(t, e, "POST", "/purchase-orders/"+poID+"/cancel", proc.Token, map[string]any{"reason": "coba batal"}, nil)
	if st != 409 {
		t.Fatalf("expected 409 cancel PO with active GRN, got %d", st)
	}

	// 5. Penerimaan kedua (sisa 6) -> fully_received = true.
	var grn2 struct {
		ID     string `json:"id"`
		Number string `json:"number"`
	}
	st = doJSON(t, e, "POST", "/purchase-orders/"+poID+"/goods-receipts", proc.Token, map[string]any{
		"received_date":        "2026-04-12",
		"delivery_note_number": "SJ-002",
		"items": []map[string]any{
			{"po_item_id": poItemID, "quantity_received": "6", "condition": "good"},
		},
	}, &grn2)
	if st != 201 {
		t.Fatalf("create grn2: %d", st)
	}
	st = doJSON(t, e, "GET", "/purchase-orders/"+poID+"/receipt-status", proc.Token, nil, &rs)
	if st != 200 || !rs.FullyReceived || rs.PartiallyReceived {
		t.Fatalf("full receipt-status: %d %+v", st, rs)
	}

	// 6. Export CSV + isolasi tenant.
	st, hdr, raw := e.GetRaw(t, "/goods-receipts/export.csv", owner.Token)
	if st != 200 || !strings.Contains(hdr.Get("Content-Type"), "text/csv") {
		t.Fatalf("export csv: %d %s", st, hdr.Get("Content-Type"))
	}
	rows := testutil.ParseCSV(t, raw)
	if len(rows) != 3 { // header + 2 GRN
		t.Fatalf("expected 3 csv rows, got %d", len(rows))
	}
	if _, _, fRaw := e.GetRaw(t, "/goods-receipts/export.csv", foreign.Token); len(testutil.ParseCSV(t, fRaw)) != 1 {
		t.Fatalf("tenant isolation violated on grn export")
	}
	if st := doJSON(t, e, "GET", "/goods-receipts/"+grn1.ID, foreign.Token, nil, nil); st != 404 {
		t.Fatalf("expected 404 cross-tenant grn get, got %d", st)
	}

	// 7. Void GRN kedua & pertama -> sisa kembali 10, PO bisa dibatalkan lagi.
	st = doJSON(t, e, "POST", "/goods-receipts/"+grn2.ID+"/void", proc.Token, map[string]any{"reason": "Salah input jumlah"}, nil)
	if st != 200 {
		t.Fatalf("void grn2: %d", st)
	}
	st = doJSON(t, e, "POST", "/goods-receipts/"+grn1.ID+"/void", proc.Token, map[string]any{"reason": "Retur seluruh barang"}, nil)
	if st != 200 {
		t.Fatalf("void grn1: %d", st)
	}
	// Void ulang harus ditolak 409.
	st = doJSON(t, e, "POST", "/goods-receipts/"+grn1.ID+"/void", proc.Token, map[string]any{"reason": "duplikat"}, nil)
	if st != 409 {
		t.Fatalf("expected 409 double void, got %d", st)
	}
	// Setelah semua GRN di-void, PO boleh dibatalkan.
	st = doJSON(t, e, "POST", "/purchase-orders/"+poID+"/cancel", proc.Token, map[string]any{"reason": "Vendor batal kirim"}, nil)
	if st != 200 {
		t.Fatalf("expected 200 cancel PO after voiding all GRNs, got %d", st)
	}
}
