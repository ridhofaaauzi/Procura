// Package dbx berisi helper kecil untuk akses data bersama: validasi UUID, deteksi
// pelanggaran unique, dan cursor keyset pagination.
package dbx

import (
	"encoding/base64"
	"errors"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// IsUUID memeriksa format UUID sebelum dipakai sebagai parameter query,
// supaya ID asal-asalan di URL menjadi 404/422, bukan error database.
func IsUUID(s string) bool { return uuidRe.MatchString(s) }

func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

const sep = "\x1f"

func EncodeCursor(parts ...string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strings.Join(parts, sep)))
}

// DecodeCursor mengembalikan n bagian cursor, atau ok=false jika bentuknya salah.
func DecodeCursor(c string, n int) (parts []string, ok bool) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return nil, false
	}
	parts = strings.Split(string(raw), sep)
	if len(parts) != n {
		return nil, false
	}
	return parts, true
}

// ClampLimit menerapkan default 50 dan maksimum 100.
func ClampLimit(n int) int {
	switch {
	case n <= 0:
		return 50
	case n > 100:
		return 100
	}
	return n
}
