// Package docnum: penomoran dokumen per organisasi per tahun (TBD-08), mis. PR-2026-00001.
package docnum

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Next mengambil nomor berikutnya dalam transaksi pemanggil. Upsert mengunci baris counter
// sampai commit, sehingga nomor unik dan berurutan; jika transaksi dibatalkan, nomor tidak terpakai.
func Next(ctx context.Context, tx pgx.Tx, orgID, docType string, year int) (string, error) {
	var n int
	err := tx.QueryRow(ctx, `INSERT INTO document_counters (organization_id, doc_type, year, last_value)
		VALUES ($1,$2,$3,1)
		ON CONFLICT (organization_id, doc_type, year) DO UPDATE SET last_value = document_counters.last_value + 1
		RETURNING last_value`, orgID, docType, year).Scan(&n)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-%d-%05d", docType, year, n), nil
}
