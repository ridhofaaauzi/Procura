package attachment

import (
	"bytes"
	"net/http"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// MaxFileSize adalah batas 10 MiB per berkas sesuai TBD-09.
	MaxFileSize = 10 << 20
	// MaxFilesPerDocument adalah batas maksimal 10 lampiran per dokumen induk sesuai TBD-09.
	MaxFilesPerDocument = 10
)

var (
	pdfMagic  = []byte("%PDF-")
	jpegMagic = []byte{0xFF, 0xD8, 0xFF}
	pngMagic  = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
)

// DetectAllowedContentType memeriksa tipe berkas dari isi biner (magic bytes), bukan ekstensi atau header klien.
// Hanya PDF, JPG, dan PNG yang diizinkan (TBD-09).
func DetectAllowedContentType(head []byte) (string, bool) {
	if len(head) == 0 {
		return "", false
	}
	switch {
	case bytes.HasPrefix(head, pdfMagic):
		return "application/pdf", true
	case bytes.HasPrefix(head, jpegMagic):
		if http.DetectContentType(head) == "image/jpeg" {
			return "image/jpeg", true
		}
	case bytes.HasPrefix(head, pngMagic):
		if http.DetectContentType(head) == "image/png" {
			return "image/png", true
		}
	}
	return "", false
}

// SanitizeFilename membersihkan nama berkas dari path, karakter kontrol, dan tanda kutip.
func SanitizeFilename(raw, contentType string) string {
	// Ganti backslash agar path Windows juga terpotong menjadi basename saja.
	s := strings.ReplaceAll(strings.TrimSpace(raw), `\`, "/")
	s = path.Base(s)
	if s == "." || s == "/" || s == ".." {
		s = ""
	}
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) || r == '"' || r == '/' || r == '\\' {
			continue
		}
		b.WriteRune(r)
	}
	clean := strings.TrimSpace(b.String())
	// Pangkas ke maksimal 255 karakter (rune) agar lolos CHECK length(file_name) <= 255.
	if utf8.RuneCountInString(clean) > 255 {
		runes := []rune(clean)
		clean = string(runes[:255])
	}
	if clean == "" {
		return "attachment" + extFor(contentType)
	}
	return clean
}

// HeaderFilename menghasilkan nama berkas aman untuk header Content-Disposition.
func HeaderFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_', r == ' ':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "attachment"
	}
	return out
}

func extFor(contentType string) string {
	switch contentType {
	case "application/pdf":
		return ".pdf"
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	default:
		return ""
	}
}
