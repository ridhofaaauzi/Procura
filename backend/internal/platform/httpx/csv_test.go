package httpx

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCSVSafe(t *testing.T) {
	for in, want := range map[string]string{
		"":                         "",
		"Laptop":                   "Laptop",
		"=HYPERLINK(\"http://x\")": "'=HYPERLINK(\"http://x\")",
		"+62812":                   "'+62812",
		"-1+1":                     "'-1+1",
		"@SUM(A1)":                 "'@SUM(A1)",
		"\tx":                      "'\tx",
		"\rx":                      "'\rx",
		"a=b":                      "a=b", // hanya karakter pertama yang berbahaya
	} {
		if got := CSVSafe(in); got != want {
			t.Errorf("CSVSafe(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWriteCSV(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteCSV(rec, "pr 2026/12 \"x\".csv", []string{"Nomor", "Judul"}, [][]string{{"PR-1", "Kursi, ergonomis"}, {"PR-2", "Kutipan \"ganda\"\nbaris baru"}})
	if ct := rec.Header().Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Fatalf("content-type: %s", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); cd != `attachment; filename="pr_2026_12__x_.csv"` {
		t.Fatalf("nama berkas harus dibersihkan: %s", cd)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("export tidak boleh di-cache")
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, "\xEF\xBB\xBF") {
		t.Fatal("harus berawalan BOM UTF-8")
	}
	if !strings.Contains(body, `"Kursi, ergonomis"`) || !strings.Contains(body, `"Kutipan ""ganda""`) {
		t.Fatalf("koma dan tanda kutip harus di-escape: %q", body)
	}
}

func TestCollectAll(t *testing.T) {
	pages := map[string][]int{"": {1, 2}, "a": {3, 4}, "b": {5}}
	next := map[string]string{"": "a", "a": "b", "b": ""}
	got, err := CollectAll(func(c string) ([]int, string, error) { return pages[c], next[c], nil })
	if err != nil || len(got) != 5 || got[4] != 5 {
		t.Fatalf("seluruh halaman harus terkumpul berurutan: %v %v", got, err)
	}

	boom := errors.New("db mati")
	if _, err := CollectAll(func(c string) ([]int, string, error) { return nil, "", boom }); !errors.Is(err, boom) {
		t.Fatalf("error harus diteruskan: %v", err)
	}

	// halaman tanpa isi tetapi bercursor tidak boleh membuat perulangan tak berujung
	calls := 0
	if _, err := CollectAll(func(c string) ([]int, string, error) { calls++; return nil, "x", nil }); err != nil || calls != 1 {
		t.Fatalf("halaman kosong menghentikan perulangan: calls=%d err=%v", calls, err)
	}

	// melewati batas baris
	_, err = CollectAll(func(c string) ([]int, string, error) { return make([]int, 5000), "lagi", nil })
	if !errors.Is(err, ErrTooManyRows) {
		t.Fatalf("melebihi batas harus ErrTooManyRows: %v", err)
	}
}
