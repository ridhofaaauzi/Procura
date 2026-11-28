package httpx

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

var ok200 = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })

func do(h http.Handler, method, path string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSecurityHeaders(t *testing.T) {
	rec := do(SecurityHeaders(false)(ok200), "GET", "/", nil)
	for k, v := range map[string]string{
		"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Referrer-Policy": "no-referrer", "Cache-Control": "no-store",
	} {
		if rec.Header().Get(k) != v {
			t.Fatalf("%s = %q, want %q", k, rec.Header().Get(k), v)
		}
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("CSP kosong")
	}
	if rec.Header().Get("Strict-Transport-Security") != "" {
		t.Fatal("HSTS tidak boleh aktif di development")
	}
	if do(SecurityHeaders(true)(ok200), "GET", "/", nil).Header().Get("Strict-Transport-Security") == "" {
		t.Fatal("HSTS harus aktif di produksi")
	}
}

func TestParseOrigins(t *testing.T) {
	got, err := ParseOrigins(" https://app.procura.id , http://localhost:5173 ,")
	if err != nil || len(got) != 2 || got[0] != "https://app.procura.id" || got[1] != "http://localhost:5173" {
		t.Fatalf("got %v err=%v", got, err)
	}
	if got, err := ParseOrigins(""); err != nil || len(got) != 0 {
		t.Fatalf("kosong harus valid: %v %v", got, err)
	}
	for _, bad := range []string{"*", "https://*.procura.id", "app.procura.id", "ftp://x.id", "https://x.id/path", "https://x.id?q=1", "https://u:p@x.id", "javascript:alert(1)"} {
		if _, err := ParseOrigins(bad); err == nil {
			t.Fatalf("%q harus ditolak", bad)
		}
	}
}

func TestCORS(t *testing.T) {
	h := CORS([]string{"https://app.procura.id"})(ok200)

	rec := do(h, "GET", "/", map[string]string{"Origin": "https://app.procura.id"})
	if rec.Header().Get("Access-Control-Allow-Origin") != "https://app.procura.id" || rec.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatalf("origin terdaftar: %v", rec.Header())
	}
	if rec.Header().Get("Vary") != "Origin" {
		t.Fatalf("Vary: %q", rec.Header().Get("Vary"))
	}
	for _, o := range []string{"https://evil.test", "http://app.procura.id", "https://app.procura.id.evil.test", "null"} {
		if got := do(h, "GET", "/", map[string]string{"Origin": o}).Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Fatalf("origin %q tidak boleh diizinkan, got %q", o, got)
		}
	}
	// preflight
	pre := do(h, "OPTIONS", "/api/v1/x", map[string]string{"Origin": "https://app.procura.id", "Access-Control-Request-Method": "POST"})
	if pre.Code != http.StatusNoContent || pre.Header().Get("Access-Control-Allow-Methods") == "" || pre.Header().Get("Access-Control-Allow-Headers") == "" {
		t.Fatalf("preflight: %d %v", pre.Code, pre.Header())
	}
	if bad := do(h, "OPTIONS", "/api/v1/x", map[string]string{"Origin": "https://evil.test", "Access-Control-Request-Method": "POST"}); bad.Code != http.StatusForbidden ||
		bad.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("preflight origin asing: %d %v", bad.Code, bad.Header())
	}
	// tanpa konfigurasi: CORS mati total
	off := do(CORS(nil)(ok200), "GET", "/", map[string]string{"Origin": "https://app.procura.id"})
	if off.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("CORS harus nonaktif tanpa daftar origin")
	}
}

func TestTimeoutSetsDeadline(t *testing.T) {
	var has bool
	var left time.Duration
	h := Timeout(2 * time.Second)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d, ok := r.Context().Deadline()
		has, left = ok, time.Until(d)
	}))
	do(h, "GET", "/", nil)
	if !has || left <= 0 || left > 2*time.Second {
		t.Fatalf("deadline: has=%v left=%v", has, left)
	}
	var none bool
	do(Timeout(0)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, none = r.Context().Deadline() })), "GET", "/", nil)
	if none {
		t.Fatal("tanpa timeout tidak boleh ada deadline")
	}
}

func TestRealIPOnlyTrustsConfiguredProxies(t *testing.T) {
	var seen string
	capture := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = ClientIP(r) })
	run := func(trusted int, xff string) string {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "10.0.0.1:5555"
		if xff != "" {
			req.Header.Set("X-Forwarded-For", xff)
		}
		RealIP(trusted)(capture).ServeHTTP(httptest.NewRecorder(), req)
		return seen
	}
	if got := run(0, "6.6.6.6"); got != "10.0.0.1" {
		t.Fatalf("tanpa proxy tepercaya header harus diabaikan, got %s", got)
	}
	if got := run(1, "203.0.113.7"); got != "203.0.113.7" {
		t.Fatalf("satu proxy: %s", got)
	}
	// klien memalsukan entri kiri; proxy menambahkan IP asli di kanan
	if got := run(1, "6.6.6.6, 203.0.113.7"); got != "203.0.113.7" {
		t.Fatalf("pemalsuan entri kiri harus gagal: %s", got)
	}
	if got := run(2, "6.6.6.6, 203.0.113.7, 10.9.9.9"); got != "203.0.113.7" {
		t.Fatalf("dua proxy: %s", got)
	}
	for _, xff := range []string{"", "bukan-ip", "6.6.6.6"} {
		if got := run(2, xff); got != "10.0.0.1" {
			t.Fatalf("header tidak memadai/invalid (%q) harus diabaikan, got %s", xff, got)
		}
	}
}

func TestLimiterBurstRefillAndIsolation(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	l := NewLimiter(60, 3) // 1 token/detik, burst 3
	l.now = func() time.Time { return now }

	for i := 0; i < 3; i++ {
		if ok, _ := l.Allow("a"); !ok {
			t.Fatalf("burst ke-%d harus lolos", i+1)
		}
	}
	ok, wait := l.Allow("a")
	if ok || wait <= 0 || wait > time.Second+time.Millisecond {
		t.Fatalf("setelah burst harus ditolak dengan wait<=1s: ok=%v wait=%v", ok, wait)
	}
	if ok, _ := l.Allow("b"); !ok {
		t.Fatal("kunci lain tidak boleh terpengaruh")
	}
	now = now.Add(1100 * time.Millisecond)
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("token harus terisi ulang setelah 1 detik")
	}
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("hanya satu token yang terisi")
	}
	now = now.Add(time.Hour)
	for i := 0; i < 3; i++ { // isi ulang tidak melebihi burst
		if ok, _ := l.Allow("a"); !ok {
			t.Fatal("bucket penuh harus lolos 3 kali")
		}
	}
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("kapasitas tidak boleh melebihi burst")
	}
	var nilLimiter *Limiter
	if ok, _ := nilLimiter.Allow("x"); !ok {
		t.Fatal("limiter nil = nonaktif")
	}
	if NewLimiter(0, 5) != nil {
		t.Fatal("perMinute 0 harus menonaktifkan")
	}
}

func TestLimiterMemoryIsBounded(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	l := NewLimiter(60, 1)
	l.maxKeys = 100
	l.now = func() time.Time { return now }
	for i := 0; i < 1000; i++ {
		l.Allow("ip-" + strconv.Itoa(i))
	}
	if len(l.buckets) > 100 {
		t.Fatalf("jumlah bucket harus dibatasi, got %d", len(l.buckets))
	}
}

func TestRateLimitMiddleware(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	l := NewLimiter(60, 2)
	l.now = func() time.Time { return now }
	h := RateLimit(l, func(r *http.Request) bool { return r.URL.Path == "/limited" })(ok200)

	for i := 0; i < 5; i++ { // path lain tidak dibatasi
		if rec := do(h, "GET", "/other", nil); rec.Code != 200 {
			t.Fatalf("path tak cocok tidak boleh dibatasi: %d", rec.Code)
		}
	}
	req := func(ip string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/limited", nil)
		r.RemoteAddr = ip + ":1234"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	req("1.1.1.1")
	req("1.1.1.1")
	rec := req("1.1.1.1")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("harus 429 dengan Retry-After: %d %v", rec.Code, rec.Header())
	}
	if rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("error terstandar JSON: %v", rec.Header())
	}
	if req("2.2.2.2").Code != 200 {
		t.Fatal("IP lain tidak terpengaruh")
	}
	if RateLimit(nil, nil)(ok200) == nil {
		t.Fatal("limiter nil harus meneruskan handler")
	}
}
