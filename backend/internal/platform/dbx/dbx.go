// Package dbx berisi helper kecil untuk akses data bersama: validasi UUID, deteksi
// pelanggaran unique, dan cursor keyset pagination.
package dbx

import (
	"encoding/base64"
	"encoding/json"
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

var ErrInvalidDecimal = errors.New("nominal desimal tidak valid")

// ParseDecimal memvalidasi angka desimal non-negatif tanpa tanda/eksponen: maksimal intDigits digit
// bulat dan scale digit pecahan. Mengembalikan string asli dan apakah nilainya nol.
func ParseDecimal(n json.Number, intDigits, scale int) (string, bool, error) {
	s := n.String()
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" || len(whole) > intDigits || len(frac) > scale || (strings.Contains(s, ".") && frac == "") {
		return "", false, ErrInvalidDecimal
	}
	for _, c := range whole + frac {
		if c < '0' || c > '9' {
			return "", false, ErrInvalidDecimal
		}
	}
	return s, strings.Trim(s, "0.") == "", nil
}
