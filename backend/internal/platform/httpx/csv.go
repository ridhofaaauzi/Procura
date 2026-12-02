package httpx

import (
	"encoding/csv"
	"errors"
	"net/http"
	"strings"
)

// MaxExportRows membatasi satu export agar tidak menjadi cara menguras tabel atau menghabiskan memori server.
// Pengguna diminta mempersempit filter bila melebihinya.
const MaxExportRows = 20000

// ErrTooManyRows: hasil export melebihi MaxExportRows.
var ErrTooManyRows = errors.New("hasil melebihi batas export (20.000 baris); persempit filter lalu coba lagi")

// CollectAll mengumpulkan seluruh halaman keyset sampai habis. fetch menerima cursor ("" = halaman pertama) dan mengembalikan
// item halaman itu beserta cursor berikutnya ("" = selesai). Melewati MaxExportRows menghasilkan ErrTooManyRows.
func CollectAll[T any](fetch func(cursor string) ([]T, string, error)) ([]T, error) {
	var all []T
	cursor := ""
	for {
		items, next, err := fetch(cursor)
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		if len(all) > MaxExportRows {
			return nil, ErrTooManyRows
		}
		if next == "" || len(items) == 0 {
			return all, nil
		}
		cursor = next
	}
}

// CSVSafe menetralkan "formula injection": sel teks yang diawali = + - @ tab atau CR ditafsirkan sebagai rumus oleh Excel/Sheets
// (mis. judul PR "=HYPERLINK(...)" milik pengguna lain). Awalan apostrof membuatnya dibaca sebagai teks biasa.
// Hanya untuk kolom teks bebas; kolom angka yang dibuat server tidak boleh melewati fungsi ini.
func CSVSafe(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

// WriteCSV menulis berkas CSV sebagai unduhan: UTF-8 dengan BOM (agar Excel membaca aksara non-ASCII dengan benar),
// tanpa cache, dan dengan nama berkas yang sudah dibersihkan.
func WriteCSV(w http.ResponseWriter, filename string, header []string, rows [][]string) {
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="`+safeFilename(filename)+`"`)
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("\xEF\xBB\xBF"))
	cw := csv.NewWriter(w)
	_ = cw.Write(header)
	for _, row := range rows {
		_ = cw.Write(row)
	}
	cw.Flush()
}

// safeFilename hanya meloloskan huruf, angka, titik, minus, dan underscore (mencegah injeksi header dan path).
func safeFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "export.csv"
	}
	return b.String()
}
