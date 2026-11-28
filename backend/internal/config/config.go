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
		Env:          getenv("APP_ENV", "development"),
		HTTPAddr:     getenv("HTTP_ADDR", ":8080"),
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		LogLevel:     getenv("LOG_LEVEL", "info"),
		JWTSecret:    os.Getenv("JWT_SECRET"),
		SMTPHost:     os.Getenv("SMTP_HOST"),
		SMTPPort:     getenv("SMTP_PORT", "587"),
		SMTPUser:     os.Getenv("SMTP_USER"),
		SMTPPassword: os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:     os.Getenv("SMTP_FROM"),
	}

	secs, err := strconv.Atoi(getenv("SHUTDOWN_TIMEOUT_SECONDS", "15"))
	if err != nil || secs <= 0 {
		return Config{}, fmt.Errorf("SHUTDOWN_TIMEOUT_SECONDS tidak valid")
	}
	cfg.ShutdownTimeout = time.Duration(secs) * time.Second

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
