// Package config memuat konfigurasi aplikasi dari environment variable.
// Secret tidak pernah disimpan di repository; gunakan .env lokal atau secret manager.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/procura/procura/backend/internal/platform/httpx"
)

type Config struct {
	Env             string // development | staging | production
	HTTPAddr        string
	DatabaseURL     string
	LogLevel        string // debug | info | warn | error
	ShutdownTimeout time.Duration
	// Dipakai modul auth pada tahap Identity (access/refresh token).
	JWTSecret string
	// Email notifikasi; aktif hanya bila SMTP_HOST dan SMTP_FROM terisi (tanpa itu hanya notifikasi in-app).
	SMTPHost, SMTPPort, SMTPUser, SMTPPassword, SMTPFrom string
	AppPublicURL                                         string // basis tautan di email (mis. https://app.procura.id); opsional
	AttachmentsDir                                       string // direktori penyimpanan lampiran dokumen (TBD-09)
	MidtransServerKey                                    string // server key Midtrans (opsional; kosong = mode billing internal)
	MidtransIsProduction                                 bool   // false = sandbox, true = production
	MetricsToken                                         string // bearer token untuk GET /metrics (kosong = nonaktif)

	// Hardening HTTP dan database.
	RequestTimeout       time.Duration // batas waktu per request (context)
	DBStatementTimeout   time.Duration // statement_timeout PostgreSQL
	DBMaxConns           int           // batas maksimal koneksi pool PostgreSQL
	CORSAllowedOrigins   []string      // kosong = CORS nonaktif
	TrustedProxies       int           // jumlah reverse proxy tepercaya (membaca X-Forwarded-For dari kanan)
	RateLimitAPIPerMin   int           // per IP untuk seluruh API; 0 = nonaktif
	RateLimitAPIBurst    int
	RateLimitAuthPerMin  int // per IP untuk endpoint publik autentikasi; 0 = nonaktif
	RateLimitAuthBurst   int
	LoginMaxFailures     int           // gagal berturut-turut sebelum akun dikunci sementara; 0 = nonaktif
	LoginLockoutDuration time.Duration // lama penguncian akun
}

// LoadDotEnv membaca file .env pertama yang ditemukan saat naik dari working
// directory (maks. 4 level). Variabel yang sudah ada di environment tidak ditimpa.
// Dipanggil juga oleh cmd/migrate.
func LoadDotEnv() {
	dir, err := os.Getwd()
	if err != nil {
		return
	}
	for i := 0; i < 5; i++ {
		if data, err := os.ReadFile(filepath.Join(dir, ".env")); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				k, v, ok := strings.Cut(line, "=")
				if !ok {
					continue
				}
				k = strings.TrimSpace(k)
				v = strings.Trim(strings.TrimSpace(v), `"'`)
				if _, exists := os.LookupEnv(k); !exists {
					_ = os.Setenv(k, v)
				}
			}
			return
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return
		}
		dir = parent
	}
}

func Load() (Config, error) {
	LoadDotEnv()
	cfg := Config{
		Env:                  getenv("APP_ENV", "development"),
		HTTPAddr:             getenv("HTTP_ADDR", ":8080"),
		DatabaseURL:          os.Getenv("DATABASE_URL"),
		LogLevel:             getenv("LOG_LEVEL", "info"),
		JWTSecret:            os.Getenv("JWT_SECRET"),
		SMTPHost:             os.Getenv("SMTP_HOST"),
		SMTPPort:             getenv("SMTP_PORT", "587"),
		SMTPUser:             os.Getenv("SMTP_USER"),
		SMTPPassword:         os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:             os.Getenv("SMTP_FROM"),
		AppPublicURL:         strings.TrimRight(os.Getenv("APP_PUBLIC_URL"), "/"),
		AttachmentsDir:       getenv("ATTACHMENTS_DIR", "./data/attachments"),
		MidtransServerKey:    os.Getenv("MIDTRANS_SERVER_KEY"),
		MidtransIsProduction: strings.EqualFold(os.Getenv("MIDTRANS_IS_PRODUCTION"), "true") || os.Getenv("MIDTRANS_IS_PRODUCTION") == "1",
		MetricsToken:         strings.TrimSpace(os.Getenv("METRICS_TOKEN")),
	}

	secs, err := strconv.Atoi(getenv("SHUTDOWN_TIMEOUT_SECONDS", "15"))
	if err != nil || secs <= 0 {
		return Config{}, fmt.Errorf("SHUTDOWN_TIMEOUT_SECONDS tidak valid")
	}
	cfg.ShutdownTimeout = time.Duration(secs) * time.Second

	if cfg.RequestTimeout, err = envSeconds("REQUEST_TIMEOUT_SECONDS", 30); err != nil {
		return Config{}, err
	}
	if cfg.DBStatementTimeout, err = envSeconds("DB_STATEMENT_TIMEOUT_SECONDS", 30); err != nil {
		return Config{}, err
	}
	if cfg.LoginLockoutDuration, err = envSeconds("LOGIN_LOCKOUT_SECONDS", 900); err != nil {
		return Config{}, err
	}
	for _, p := range []struct {
		dst      *int
		key      string
		fallback int
	}{
		{&cfg.TrustedProxies, "TRUSTED_PROXY_COUNT", 0},
		{&cfg.DBMaxConns, "DB_MAX_CONNS", 20},
		{&cfg.RateLimitAPIPerMin, "RATE_LIMIT_API_PER_MINUTE", 600},
		{&cfg.RateLimitAPIBurst, "RATE_LIMIT_API_BURST", 120},
		{&cfg.RateLimitAuthPerMin, "RATE_LIMIT_AUTH_PER_MINUTE", 20},
		{&cfg.RateLimitAuthBurst, "RATE_LIMIT_AUTH_BURST", 10},
		{&cfg.LoginMaxFailures, "LOGIN_MAX_FAILURES", 5},
	} {
		v, err := strconv.Atoi(getenv(p.key, strconv.Itoa(p.fallback)))
		if err != nil || v < 0 {
			return Config{}, fmt.Errorf("%s tidak valid", p.key)
		}
		*p.dst = v
	}
	if cfg.AppPublicURL != "" {
		if _, err := httpx.ParseOrigins(cfg.AppPublicURL); err != nil {
			return Config{}, errors.New("APP_PUBLIC_URL harus berbentuk scheme://host[:port]")
		}
	}
	if cfg.CORSAllowedOrigins, err = httpx.ParseOrigins(os.Getenv("CORS_ALLOWED_ORIGINS")); err != nil {
		return Config{}, err
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL wajib diisi")
	}
	if len(cfg.JWTSecret) < 32 {
		return Config{}, errors.New("JWT_SECRET wajib diisi minimal 32 karakter")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// SMTPEnabled: pengiriman email notifikasi aktif bila host dan alamat pengirim dikonfigurasi.
func (c Config) SMTPEnabled() bool { return c.SMTPHost != "" && c.SMTPFrom != "" }

// MidtransEnabled: integrasi payment gateway Midtrans aktif bila MIDTRANS_SERVER_KEY terisi.
func (c Config) MidtransEnabled() bool { return c.MidtransServerKey != "" }

// IsProduction: staging dan production diperlakukan sebagai lingkungan yang wajib aman (HSTS, tanpa fallback dev).
func (c Config) IsProduction() bool { return c.Env == "production" || c.Env == "staging" }

func envSeconds(key string, fallback int) (time.Duration, error) {
	n, err := strconv.Atoi(getenv(key, strconv.Itoa(fallback)))
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s tidak valid", key)
	}
	return time.Duration(n) * time.Second, nil
}
