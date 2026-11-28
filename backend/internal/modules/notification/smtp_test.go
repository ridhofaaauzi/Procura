package notification_test

import (
	"bufio"
	"context"
	"mime"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/procura/procura/backend/internal/modules/notification"
)

// miniSMTP adalah server SMTP minimal (tanpa STARTTLS/AUTH) yang merekam satu pesan.
type miniSMTP struct {
	ln       net.Listener
	from, to string
	data     string
	reject   bool // tolak RCPT dengan 550
	done     chan struct{}
}

func startSMTP(t *testing.T, reject bool) *miniSMTP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &miniSMTP{ln: ln, reject: reject, done: make(chan struct{})}
	t.Cleanup(func() { ln.Close() })
	go func() {
		defer close(s.done)
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(10 * time.Second))
		r := bufio.NewReader(c)
		w := func(line string) { _, _ = c.Write([]byte(line + "\r\n")) }
		w("220 mini ESMTP")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			cmd := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
				w("250 mini")
			case strings.HasPrefix(cmd, "MAIL FROM:"):
				s.from = strings.Trim(strings.TrimSpace(line[len("MAIL FROM:"):]), "<>")
				w("250 ok")
			case strings.HasPrefix(cmd, "RCPT TO:"):
				if s.reject {
					w("550 no such user")
					continue
				}
				s.to = strings.Trim(strings.TrimSpace(line[len("RCPT TO:"):]), "<>")
				w("250 ok")
			case cmd == "DATA":
				w("354 go ahead")
				var b strings.Builder
				for {
					l, err := r.ReadString('\n')
					if err != nil {
						return
					}
					if l == ".\r\n" {
						break
					}
					b.WriteString(l)
				}
				s.data = b.String()
				w("250 queued")
			case cmd == "QUIT":
				w("221 bye")
				return
			default:
				w("500 unknown")
			}
		}
	}()
	return s
}

func (s *miniSMTP) hostPort() (string, string) {
	h, p, _ := net.SplitHostPort(s.ln.Addr().String())
	return h, p
}

func TestSMTPSenderSendsWellFormedMessage(t *testing.T) {
	srv := startSMTP(t, false)
	host, port := srv.hostPort()
	sender := &notification.SMTPSender{Host: host, Port: port, From: "noreply@procura.test"}

	// subjek dengan karakter non-ASCII, CR/LF yang mencoba menyuntik header, dan baris yang diawali titik
	err := sender.Send(context.Background(), "budi@example.com", "PR disetujui: PR-2026-00001 — siap\r\nBcc: x@evil.test", "Halo\n.baris titik\nSelesai")
	if err != nil {
		t.Fatal(err)
	}
	<-srv.done
	if srv.from != "noreply@procura.test" || srv.to != "budi@example.com" {
		t.Fatalf("amplop: from=%q to=%q", srv.from, srv.to)
	}
	head, body, _ := strings.Cut(srv.data, "\r\n\r\n")
	if strings.Contains(head, "\r\nBcc:") || strings.Contains(strings.ToLower(head), "\nbcc:") {
		t.Fatalf("header injection lolos:\n%s", head)
	}
	for _, want := range []string{"From: noreply@procura.test", "To: budi@example.com", "MIME-Version: 1.0", "charset=UTF-8"} {
		if !strings.Contains(head, want) {
			t.Fatalf("header %q tidak ada:\n%s", want, head)
		}
	}
	var subject string
	for _, l := range strings.Split(head, "\r\n") {
		if strings.HasPrefix(l, "Subject: ") {
			subject, _ = new(mime.WordDecoder).DecodeHeader(strings.TrimPrefix(l, "Subject: "))
		}
	}
	if !strings.Contains(subject, "PR disetujui: PR-2026-00001 — siap") || strings.ContainsAny(subject, "\r\n") {
		t.Fatalf("subjek: %q", subject)
	}
	if !strings.Contains(body, "Halo") || !strings.Contains(body, ".baris titik") || !strings.Contains(body, "Selesai") {
		t.Fatalf("isi: %q", body)
	}
}

func TestSMTPSenderReportsFailures(t *testing.T) {
	srv := startSMTP(t, true)
	host, port := srv.hostPort()
	err := (&notification.SMTPSender{Host: host, Port: port, From: "noreply@procura.test"}).Send(context.Background(), "x@example.com", "s", "b")
	if err == nil || !strings.Contains(err.Error(), "550") {
		t.Fatalf("penolakan RCPT harus menjadi error, got %v", err)
	}
	// server tidak tersedia
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	h, p, _ := net.SplitHostPort(ln.Addr().String())
	ln.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := (&notification.SMTPSender{Host: h, Port: p, From: "a@b.c"}).Send(ctx, "x@example.com", "s", "b"); err == nil {
		t.Fatal("koneksi gagal harus menjadi error")
	}
}
