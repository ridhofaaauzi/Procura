package pr

import (
	"context"
	"time"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/httpx"
)

// Export mengumpulkan seluruh PR yang cocok dengan filter, memakai List yang sama dengan daftar di layar sehingga cakupan hak baca
// (pr.read vs pr.read_all) dan validasi filter identik. Cursor/limit dari pemanggil diabaikan. Lebih dari httpx.MaxExportRows -> ErrTooManyRows.
func (s *Service) Export(ctx context.Context, p auth.Principal, f Filter) ([]PR, error) {
	f.Limit = 100
	return httpx.CollectAll(func(cursor string) ([]PR, string, error) {
		f.Cursor = cursor
		page, err := s.List(ctx, p, f)
		if err != nil {
			return nil, "", err
		}
		return page.Items, page.NextCursor, nil
	})
}

// RecordExport mencatat export di audit trail (siapa, filter apa, berapa baris): data keluar dari sistem harus dapat ditelusuri.
func (s *Service) RecordExport(ctx context.Context, p auth.Principal, f Filter, rows int) error {
	return audit.Record(ctx, s.db, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "pr.export", EntityType: "purchase_request",
		Metadata: map[string]any{"rows": rows, "status": f.Status, "department_id": f.DepartmentID, "q": f.Q, "mine": f.Mine}})
}

var csvHeader = []string{"Nomor", "Judul", "Departemen", "Pemohon", "Status", "Total", "Dibutuhkan", "Diajukan", "Dibuat"}

func ts(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// CSVRows: kolom teks bebas (judul, nama) dinetralkan dari formula injection; Total adalah angka dari server.
func CSVRows(items []PR) [][]string {
	rows := make([][]string, 0, len(items))
	for _, it := range items {
		number := ""
		if it.Number != nil {
			number = *it.Number
		}
		rows = append(rows, []string{
			httpx.CSVSafe(number), httpx.CSVSafe(it.Title), httpx.CSVSafe(it.DepartmentName), httpx.CSVSafe(it.RequesterName),
			it.Status, it.TotalAmount, deref(it.NeededBy), ts(it.SubmittedAt), it.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return rows
}

func CSVHeader() []string { return csvHeader }
