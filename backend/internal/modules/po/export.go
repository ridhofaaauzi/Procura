package po

import (
	"context"
	"strconv"
	"time"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/httpx"
)

// Export mengumpulkan seluruh PO yang cocok dengan filter memakai List yang sama dengan daftar (cakupan organisasi dan validasi
// identik). Cursor/limit dari pemanggil diabaikan. Lebih dari httpx.MaxExportRows -> ErrTooManyRows.
func (s *Service) Export(ctx context.Context, orgID string, f Filter) ([]PO, error) {
	f.Limit = 100
	return httpx.CollectAll(func(cursor string) ([]PO, string, error) {
		f.Cursor = cursor
		page, err := s.List(ctx, orgID, f)
		if err != nil {
			return nil, "", err
		}
		return page.Items, page.NextCursor, nil
	})
}

// RecordExport mencatat export di audit trail (siapa, filter apa, berapa baris).
func (s *Service) RecordExport(ctx context.Context, p auth.Principal, f Filter, rows int) error {
	return audit.Record(ctx, s.db, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "po.export", EntityType: "purchase_order",
		Metadata: map[string]any{"rows": rows, "status": f.Status, "vendor_id": f.VendorID, "purchase_request_id": f.PRID, "q": f.Q}})
}

func CSVHeader() []string {
	return []string{"Nomor", "Nomor PR", "Vendor", "Status", "Total", "Jumlah item", "Perkiraan pengiriman", "Diterbitkan", "Dibatalkan", "Alasan pembatalan", "Dibuat"}
}

func str(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func ts(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// CSVRows: kolom teks bebas (vendor, alasan) dinetralkan dari formula injection; nominal dan jumlah dibuat server.
func CSVRows(items []PO) [][]string {
	rows := make([][]string, 0, len(items))
	for _, o := range items {
		rows = append(rows, []string{
			httpx.CSVSafe(str(o.Number)), httpx.CSVSafe(str(o.PRNumber)), httpx.CSVSafe(o.VendorName), o.Status, o.TotalAmount,
			strconv.Itoa(o.ItemCount), str(o.ExpectedDelivery), ts(o.IssuedAt), ts(o.CancelledAt), httpx.CSVSafe(str(o.CancelReason)),
			o.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return rows
}
