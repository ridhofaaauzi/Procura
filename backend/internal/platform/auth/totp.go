package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	totpPeriodSeconds = 30
	totpDigits        = 6
	totpSkewSteps     = 1 // toleransi ±30 detik untuk perbedaan jam perangkat
)

// GenerateTOTPSecret menghasilkan secret acak 20 byte dalam format Base32 tanpa padding (RFC 6238).
func GenerateTOTPSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b), nil
}

// BuildOTPAuthURI membentuk URI otpauth:// standar yang dapat dipindai Google Authenticator / Authy / 1Password.
func BuildOTPAuthURI(issuer, account, secret string) string {
	label := url.PathEscape(issuer + ":" + account)
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	return fmt.Sprintf("otpauth://totp/%s?%s", label, q.Encode())
}

// ComputeTOTP menghitung kode 6 digit untuk secret Base32 pada waktu t.
func ComputeTOTP(secret string, t time.Time) (string, error) {
	clean := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(clean)
	if err != nil {
		return "", err
	}
	counter := uint64(t.UTC().Unix() / totpPeriodSeconds)
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)

	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	code := (int(sum[offset]&0x7f) << 24) |
		(int(sum[offset+1]) << 16) |
		(int(sum[offset+2]) << 8) |
		int(sum[offset+3])
	mod := 1
	for i := 0; i < totpDigits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%06d", code%mod), nil
}

// VerifyTOTP memverifikasi kode 6 digit dengan toleransi ±1 langkah waktu (constant-time compare).
func VerifyTOTP(secret, code string, now time.Time) bool {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != totpDigits {
		return false
	}
	for delta := -totpSkewSteps; delta <= totpSkewSteps; delta++ {
		stepTime := now.Add(time.Duration(delta*totpPeriodSeconds) * time.Second)
		want, err := ComputeTOTP(secret, stepTime)
		if err != nil {
			return false
		}
		if subtle.ConstantTimeCompare([]byte(code), []byte(want)) == 1 {
			return true
		}
	}
	return false
}

// GenerateRecoveryCodes menghasilkan n recovery code sekali pakai (format XXXX-XXXX) beserta hash SHA-256 untuk disimpan di DB.
func GenerateRecoveryCodes(n int) (plain []string, hashes []string, err error) {
	plain = make([]string, 0, n)
	hashes = make([]string, 0, n)
	for i := 0; i < n; i++ {
		var b [4]byte
		if _, err := rand.Read(b[:]); err != nil {
			return nil, nil, err
		}
		h := strings.ToUpper(hex.EncodeToString(b[:]))
		code := h[:4] + "-" + h[4:]
		plain = append(plain, code)
		hashes = append(hashes, HashRecoveryCode(code))
	}
	return plain, hashes, nil
}

// HashRecoveryCode menormalisasi dan menghitung SHA-256 recovery code.
func HashRecoveryCode(code string) string {
	norm := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(code), "-", ""), " ", ""))
	sum := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(sum[:])
}

// ConsumeRecoveryCode mencocokkan kode terhadap daftar hash secara constant-time; bila cocok mengembalikan sisa hash.
func ConsumeRecoveryCode(code string, hashes []string) (remaining []string, ok bool) {
	want := []byte(HashRecoveryCode(code))
	idx := -1
	for i, h := range hashes {
		if len(h) == len(want) && subtle.ConstantTimeCompare([]byte(h), want) == 1 {
			idx = i
		}
	}
	if idx < 0 {
		return hashes, false
	}
	out := make([]string, 0, len(hashes)-1)
	out = append(out, hashes[:idx]...)
	out = append(out, hashes[idx+1:]...)
	return out, true
}
