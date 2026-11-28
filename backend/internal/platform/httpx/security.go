package httpx

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SecurityHeaders menambahkan header pengaman untuk API JSON. hsts=true (staging/produksi) menambah
// Strict-Transport-Security; browser mengabaikannya pada koneksi non-HTTPS.
func SecurityHeaders(hsts bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			h.Set("Cache-Control", "no-store") // respons berisi data tenant dan token
			if hsts {
				h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ParseOrigins memvalidasi daftar origin CORS: harus berbentuk scheme://host[:port] tanpa path, tanpa wildcard.
func ParseOrigins(csv string) ([]string, error) {
	var out []string
	for _, o := range strings.Split(csv, ",") {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" ||
			u.User != nil || strings.Contains(o, "*") {
			return nil, errors.New("origin CORS tidak valid (harus scheme://host[:port], tanpa wildcard): " + o)
		}
		out = append(out, strings.ToLower(o))
	}
	return out, nil
}

// CORS mengizinkan lintas origin hanya untuk origin yang terdaftar persis. Tanpa daftar (nil) CORS nonaktif
// (hanya same-origin). Autentikasi memakai header Bearer, jadi credentials/cookie tidak diizinkan.
func CORS(origins []string) func(http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, o := range origins {
		allowed[strings.ToLower(o)] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin == "" || len(allowed) == 0 {
				next.ServeHTTP(w, r)
				return
			}
			w.Header().Add("Vary", "Origin")
			if !allowed[strings.ToLower(origin)] {
				if r.Method == http.MethodOptions {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				next.ServeHTTP(w, r)
				return
			}
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Expose-Headers", "X-Request-ID, Retry-After")
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Add("Vary", "Access-Control-Request-Method")
				h.Add("Vary", "Access-Control-Request-Headers")
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID")
				h.Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Timeout memberi setiap request batas waktu lewat context, sehingga query database dan pekerjaan lain
// yang memakai r.Context() dibatalkan saat melewati batas.
func Timeout(d time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if d <= 0 {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RealIP menetapkan r.RemoteAddr dari header X-Forwarded-For hanya bila ada reverse proxy tepercaya di depan
// aplikasi (trustedProxies > 0 = jumlah proxy). Entri diambil dari kanan sebanyak jumlah proxy, karena entri
// di kiri dapat dipalsukan klien. Tanpa proxy tepercaya header diabaikan sepenuhnya.
func RealIP(trustedProxies int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if trustedProxies <= 0 {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if parts := strings.Split(r.Header.Get("X-Forwarded-For"), ","); len(parts) >= trustedProxies {
				ip := strings.TrimSpace(parts[len(parts)-trustedProxies])
				if net.ParseIP(ip) != nil {
					r.RemoteAddr = net.JoinHostPort(ip, "0")
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ClientIP mengembalikan alamat klien (tanpa port) dari r.RemoteAddr.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ---------- rate limiting ----------

// Limiter adalah token bucket per kunci (mis. IP) di memori proses. Cocok sebagai lapisan dasar per instance;
// pembatasan lintas instance untuk akun dilakukan di database (lockout login).
type Limiter struct {
	rate    float64 // token per detik
	burst   float64
	maxKeys int
	now     func() time.Time

	mu      sync.Mutex
	buckets map[string]*bucket
	swept   time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

// NewLimiter: perMinute = laju isi ulang, burst = kapasitas bucket. perMinute <= 0 menonaktifkan pembatasan.
func NewLimiter(perMinute, burst int) *Limiter {
	if perMinute <= 0 {
		return nil
	}
	if burst < 1 {
		burst = 1
	}
	return &Limiter{rate: float64(perMinute) / 60, burst: float64(burst), maxKeys: 100_000, now: time.Now, buckets: map[string]*bucket{}}
}

// Allow mengonsumsi satu token untuk key; bila habis mengembalikan false dan perkiraan waktu tunggu.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	if l == nil {
		return true, 0
	}
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep(now)
	b := l.buckets[key]
	if b == nil {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	b.tokens += now.Sub(b.last).Seconds() * l.rate
	if b.tokens > l.burst {
		b.tokens = l.burst
	}
	b.last = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	return false, time.Duration((1 - b.tokens) / l.rate * float64(time.Second))
}

// sweep membuang bucket yang sudah penuh kembali (tidak lagi relevan) agar memori tidak tumbuh tanpa batas.
func (l *Limiter) sweep(now time.Time) {
	if len(l.buckets) < l.maxKeys && now.Sub(l.swept) < time.Minute {
		return
	}
	l.swept = now
	idle := time.Duration(l.burst/l.rate*float64(time.Second)) + time.Minute
	for k, b := range l.buckets {
		if now.Sub(b.last) > idle {
			delete(l.buckets, k)
		}
	}
	if len(l.buckets) >= l.maxKeys { // serangan banyak-IP: kosongkan daripada tumbuh tanpa batas
		l.buckets = map[string]*bucket{}
	}
}

// RateLimit menolak request yang cocok dengan match bila bucket IP klien habis (429 + Retry-After).
func RateLimit(l *Limiter, match func(*http.Request) bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if l == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if match != nil && !match(r) {
				next.ServeHTTP(w, r)
				return
			}
			if ok, wait := l.Allow(ClientIP(r)); !ok {
				secs := int(wait.Seconds()) + 1
				w.Header().Set("Retry-After", strconv.Itoa(secs))
				Error(w, r, http.StatusTooManyRequests, "rate_limited", "terlalu banyak permintaan, coba lagi nanti")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
