package notification

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Sender mengirim satu email. Error berarti gagal dan akan dicoba ulang oleh worker.
type Sender interface {
	Send(ctx context.Context, to, subject, body string) error
}

type WorkerConfig struct {
	Interval    time.Duration                   // jeda antar putaran saat tidak ada pekerjaan
	Batch       int                             // jumlah pengiriman per klaim
	MaxAttempts int                             // percobaan maksimum sebelum status dead
	LockFor     time.Duration                   // masa kunci 'sending'; lewat = dianggap crash dan diklaim ulang
	SendTimeout time.Duration                   // batas waktu satu pengiriman
	Backoff     func(attempt int) time.Duration // jeda sebelum percobaan berikutnya
	OnlyOrg     string                          // bila diisi, hanya memproses satu organisasi (dipakai tes agar terisolasi)
}

func (c WorkerConfig) withDefaults() WorkerConfig {
	if c.Interval <= 0 {
		c.Interval = 5 * time.Second
	}
	if c.Batch <= 0 {
		c.Batch = 20
	}
	if c.MaxAttempts <= 0 {
		c.MaxAttempts = 5
	}
	if c.LockFor <= 0 {
		c.LockFor = 2 * time.Minute
	}
	if c.SendTimeout <= 0 {
		c.SendTimeout = 30 * time.Second
	}
	if c.Backoff == nil {
		c.Backoff = DefaultBackoff
	}
	return c
}

// DefaultBackoff: 1 menit, 2, 4, 8, ... maksimal 1 jam.
func DefaultBackoff(attempt int) time.Duration {
	d := time.Minute
	for i := 1; i < attempt && d < time.Hour; i++ {
		d *= 2
	}
	if d > time.Hour {
		d = time.Hour
	}
	return d
}

type Worker struct {
	db     *pgxpool.Pool
	sender Sender
	cfg    WorkerConfig
	log    *slog.Logger
}

func NewWorker(db *pgxpool.Pool, sender Sender, cfg WorkerConfig, log *slog.Logger) *Worker {
	return &Worker{db: db, sender: sender, cfg: cfg.withDefaults(), log: log}
}

// Run memproses outbox sampai ctx dibatalkan. Aman dijalankan pada beberapa instance (FOR UPDATE SKIP LOCKED).
func (w *Worker) Run(ctx context.Context) {
	t := time.NewTicker(w.cfg.Interval)
	defer t.Stop()
	for {
		for {
			n, err := w.RunOnce(ctx)
			if err != nil {
				if ctx.Err() == nil {
					w.log.Error("notification_worker_error", "error", err)
				}
				break
			}
			if n < w.cfg.Batch {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Outbox yang diproses worker. Nama tabel hanya berasal dari konstanta ini (bukan input pengguna).
type outbox struct {
	table   string
	refCol  string // kolom rujukan yang dimuat bersama klaim
	orgCol  string
	onSent  string // klausa SET tambahan saat sukses (mis. menghapus isi sensitif)
	loadSQL string // memuat to, subject, body untuk satu baris (parameter $1 = ref)
}

var outboxes = []outbox{
	{table: "notification_deliveries", refCol: "notification_id", orgCol: "organization_id",
		loadSQL: `SELECT u.email::text, n.title, n.body
			FROM notifications n JOIN memberships m ON m.organization_id=n.organization_id AND m.id=n.recipient_membership_id
			JOIN users u ON u.id=m.user_id WHERE n.id=$1`},
	// Email umum (mis. undangan): isi memuat rahasia, jadi dihapus begitu terkirim.
	{table: "outbound_emails", refCol: "id", orgCol: "organization_id",
		onSent:  ", body='[isi dihapus setelah terkirim]'",
		loadSQL: `SELECT to_email::text, subject, body FROM outbound_emails WHERE id=$1`},
}

type claimed struct {
	box      outbox
	id, ref  string
	attempts int
}

// RunOnce mengklaim satu batch pengiriman yang jatuh tempo dari setiap outbox dan memprosesnya; mengembalikan
// jumlah yang diklaim.
func (w *Worker) RunOnce(ctx context.Context) (int, error) {
	total := 0
	for _, box := range outboxes {
		batch, err := w.claim(ctx, box)
		if err != nil {
			return total, err
		}
		for _, c := range batch {
			if err := w.process(ctx, c); err != nil {
				w.log.Error("notification_delivery_update_error", "table", box.table, "delivery_id", c.id, "error", err)
			}
		}
		total += len(batch)
	}
	return total, nil
}

func (w *Worker) claim(ctx context.Context, box outbox) ([]claimed, error) {
	rows, err := w.db.Query(ctx, `UPDATE `+box.table+` SET status='sending', attempts=attempts+1,
			locked_until=now()+($1 * interval '1 second'), updated_at=now()
		WHERE id IN (
			SELECT id FROM `+box.table+`
			WHERE ($3='' OR `+box.orgCol+`::text=$3) AND ((status IN ('pending','failed') AND next_attempt_at <= now()) OR (status='sending' AND locked_until < now()))
			ORDER BY next_attempt_at LIMIT $2 FOR UPDATE SKIP LOCKED)
		RETURNING id, `+box.refCol+`, attempts`, w.cfg.LockFor.Seconds(), w.cfg.Batch, w.cfg.OnlyOrg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var batch []claimed
	for rows.Next() {
		c := claimed{box: box}
		if err := rows.Scan(&c.id, &c.ref, &c.attempts); err != nil {
			return nil, err
		}
		batch = append(batch, c)
	}
	return batch, rows.Err()
}

func (w *Worker) process(ctx context.Context, c claimed) error {
	var to, subject, body string
	err := w.db.QueryRow(ctx, c.box.loadSQL, c.ref).Scan(&to, &subject, &body)
	if errors.Is(err, pgx.ErrNoRows) {
		return w.finish(ctx, c, true, errors.New("penerima tidak ditemukan"))
	}
	if err != nil {
		return w.finish(ctx, c, false, fmt.Errorf("memuat pesan: %w", err))
	}
	return w.finish(ctx, c, false, w.send(ctx, to, subject, body))
}

// send menjalankan pengiriman dengan batas waktu dan mengubah panic menjadi error.
func (w *Worker) send(ctx context.Context, to, subject, body string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic saat mengirim: %v", r)
		}
	}()
	sctx, cancel := context.WithTimeout(ctx, w.cfg.SendTimeout)
	defer cancel()
	return w.sender.Send(sctx, to, subject, body)
}

// finish mencatat hasil: sukses = sent; gagal = failed (dengan backoff) atau dead bila jatah habis / fatal.
func (w *Worker) finish(ctx context.Context, c claimed, fatal bool, sendErr error) error {
	// Penyimpanan hasil tidak boleh ikut batal saat proses dimatikan, agar status tidak menggantung di 'sending'.
	ctx = context.WithoutCancel(ctx)
	t := c.box.table
	if sendErr == nil {
		_, err := w.db.Exec(ctx, `UPDATE `+t+` SET status='sent', sent_at=now(), last_error=NULL, locked_until=NULL, updated_at=now()`+c.box.onSent+`
			WHERE id=$1 AND status='sending'`, c.id)
		return err
	}
	msg := truncate(sendErr.Error(), 500)
	if fatal || c.attempts >= w.cfg.MaxAttempts {
		_, err := w.db.Exec(ctx, `UPDATE `+t+` SET status='dead', last_error=$2, locked_until=NULL, updated_at=now()
			WHERE id=$1 AND status='sending'`, c.id, msg)
		w.log.Warn("notification_delivery_dead", "table", t, "delivery_id", c.id, "attempts", c.attempts, "error", msg)
		return err
	}
	delay := w.cfg.Backoff(c.attempts)
	_, err := w.db.Exec(ctx, `UPDATE `+t+` SET status='failed', last_error=$2,
			next_attempt_at=now()+($3 * interval '1 second'), locked_until=NULL, updated_at=now()
		WHERE id=$1 AND status='sending'`, c.id, msg, delay.Seconds())
	w.log.Warn("notification_delivery_failed", "table", t, "delivery_id", c.id, "attempts", c.attempts, "retry_in", delay.String(), "error", msg)
	return err
}

// ---------- SMTP ----------

// SMTPSender mengirim lewat SMTP (STARTTLS bila server menawarkan). TLS implisit (port 465) tidak didukung.
type SMTPSender struct {
	Host, Port, User, Password, From string
}

func clean(s string) string { return strings.NewReplacer("\r", " ", "\n", " ").Replace(s) }

func (s *SMTPSender) Send(ctx context.Context, to, subject, body string) error {
	to, from := clean(to), clean(s.From)
	addr := net.JoinHostPort(s.Host, s.Port)
	d := net.Dialer{Timeout: 10 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return err
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if s.User != "" {
		if err := c.Auth(smtp.PlainAuth("", s.User, s.Password, s.Host)); err != nil {
			return err
		}
	}
	if err := c.Mail(from); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	wc, err := c.Data()
	if err != nil {
		return err
	}
	msg := "From: " + from + "\r\nTo: " + to + "\r\nSubject: " + mime.BEncoding.Encode("UTF-8", clean(subject)) +
		"\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" +
		strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n") + "\r\n"
	if _, err := wc.Write([]byte(msg)); err != nil {
		return err
	}
	if err := wc.Close(); err != nil {
		return err
	}
	return c.Quit()
}
