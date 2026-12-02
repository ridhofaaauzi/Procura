// Package database mengelola koneksi PostgreSQL dan migration.
package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // driver database/sql untuk goose
	"github.com/pressly/goose/v3"
)

// migrationLockID: kunci advisory tetap untuk serialisasi migration.
const migrationLockID = 727_001

// PoolOptions mengatur batas koneksi dan waktu sisi server agar satu query/transaksi tidak menahan koneksi tanpa batas.
type PoolOptions struct {
	MaxConns         int32         // batas maksimal koneksi pool (default 20)
	StatementTimeout time.Duration // statement_timeout
	LockTimeout      time.Duration // lock_timeout (menunggu row lock)
	IdleInTxTimeout  time.Duration // idle_in_transaction_session_timeout
}

func (o PoolOptions) withDefaults() PoolOptions {
	if o.MaxConns <= 0 {
		o.MaxConns = 20
	}
	if o.StatementTimeout <= 0 {
		o.StatementTimeout = 30 * time.Second
	}
	if o.LockTimeout <= 0 {
		o.LockTimeout = 15 * time.Second
	}
	if o.IdleInTxTimeout <= 0 {
		o.IdleInTxTimeout = 60 * time.Second
	}
	return o
}

func NewPool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	return NewPoolWithOptions(ctx, url, PoolOptions{})
}

func NewPoolWithOptions(ctx context.Context, url string, opts PoolOptions) (*pgxpool.Pool, error) {
	opts = opts.withDefaults()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	cfg.MaxConns = opts.MaxConns
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 30 * time.Minute
	cfg.HealthCheckPeriod = time.Minute
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = fmt.Sprint(opts.StatementTimeout.Milliseconds())
	cfg.ConnConfig.RuntimeParams["lock_timeout"] = fmt.Sprint(opts.LockTimeout.Milliseconds())
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = fmt.Sprint(opts.IdleInTxTimeout.Milliseconds())

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("buat pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// Migrate menjalankan perintah goose ("up", "down", "status") terhadap dir migrations.
func Migrate(url, dir, command string) error {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	// Advisory lock pada satu koneksi: mencegah migration berjalan bersamaan
	// (mis. beberapa instance start berbarengan, atau paket test paralel).
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", migrationLockID); err != nil {
		return err
	}
	defer conn.ExecContext(ctx, "SELECT pg_advisory_unlock($1)", migrationLockID) //nolint:errcheck
	return goose.RunContext(ctx, command, db, dir)
}
