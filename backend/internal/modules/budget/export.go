package budget

import (
	"context"
	"time"

	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/httpx"
)

// ExportTransactions mengumpulkan seluruh ledger satu budget (terbaru dulu) memakai Transactions yang sama dengan tampilan di layar.
// ErrNotFound untuk budget organisasi lain. Lebih dari httpx.MaxExportRows -> ErrTooManyRows.
func (s *Service) ExportTransactions(ctx context.Context, orgID, id string) ([]Transaction, error) {
	return httpx.CollectAll(func(cursor string) ([]Transaction, string, error) {
		page, err := s.Transactions(ctx, orgID, id, 100, cursor)
		if err != nil {
			return nil, "", err
		}
		return page.Items, page.NextCursor, nil
	})
}

// RecordExport mencatat export ledger di audit trail.
func (s *Service) RecordExport(ctx context.Context, p auth.Principal, budgetID string, rows int) error {
	return audit.Record(ctx, s.db, audit.Entry{OrgID: p.OrgID, ActorUserID: p.UserID, ActorMembershipID: p.MembershipID,
		Action: "budget.export", EntityType: "budget", EntityID: budgetID, Metadata: map[string]any{"rows": rows}})
}

func CSVHeader() []string {
	return []string{"Waktu", "Jenis", "Jumlah", "Jenis referensi", "ID referensi"}
}

// CSVRows: seluruh kolom dibuat server (enum, nominal, UUID, waktu); tidak ada teks bebas pengguna.
func CSVRows(items []Transaction) [][]string {
	rows := make([][]string, 0, len(items))
	for _, t := range items {
		rows = append(rows, []string{t.CreatedAt.UTC().Format(time.RFC3339), t.Type, t.Amount, t.ReferenceType, t.ReferenceID})
	}
	return rows
}
