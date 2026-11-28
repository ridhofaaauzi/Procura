package identity_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/procura/procura/backend/internal/modules/access"
	"github.com/procura/procura/backend/internal/modules/identity"
	"github.com/procura/procura/backend/internal/modules/notification"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/server"
	"github.com/procura/procura/backend/internal/testutil"
)

type recSender struct {
	mu    sync.Mutex
	fail  error
	mails []struct{ to, subject, body string }
}

func (r *recSender) Send(_ context.Context, to, subject, body string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.mails = append(r.mails, struct{ to, subject, body string }{to, subject, body})
	return r.fail
}

func inviteVia(t *testing.T, e *testutil.Env, owner testutil.Actor, role string) (email string, resp map[string]any, raw []byte) {
	t.Helper()
	email = testutil.Uniq("tamu")
	st, m, raw := e.Call(t, "POST", "/invitations", owner.Token, map[string]string{"email": email, "role": role})
	if st != 201 {
		t.Fatalf("invite: %d %s", st, raw)
	}
	return email, m, raw
}

func TestInvitationTokenNeverReturnedToInviter(t *testing.T) {
	e := testutil.New(t, "../../../migrations")
	owner := e.Register(t, "Acme Undangan")
	em, resp, raw := inviteVia(t, e, owner, "requester")

	if _, has := resp["token"]; has {
		t.Fatalf("respons tidak boleh memuat token: %s", raw)
	}
	token := e.InvitationToken(t, em)
	if len(token) < 20 {
		t.Fatalf("token tidak wajar: %q", token)
	}

	var subject, body, status string
	if err := e.Pool.QueryRow(context.Background(), `SELECT subject, body, status FROM outbound_emails WHERE to_email=$1`, em).Scan(&subject, &body, &status); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || !strings.Contains(subject, "Acme Undangan") || !strings.Contains(body, "Owner") || !strings.Contains(body, "requester") ||
		!strings.Contains(body, "UTC") {
		t.Fatalf("email undangan: %q %q %s", subject, body, status)
	}

	// token tidak ada di endpoint apa pun yang dapat dibaca pembuat undangan
	for _, path := range []string{"/audit-logs?entity_type=invitation", "/notifications/outbound-emails", "/notifications/deliveries", "/members"} {
		st, _, body := e.Call(t, "GET", path, owner.Token, nil)
		if st != 200 || strings.Contains(string(body), token) {
			t.Fatalf("%s: status %d, token bocor=%v", path, st, strings.Contains(string(body), token))
		}
	}
	// pemantauan outbox: terlihat oleh audit.read, tidak oleh requester
	if st, _, raw := e.Call(t, "GET", "/notifications/outbound-emails", owner.Token, nil); st != 200 || !strings.Contains(string(raw), em) || strings.Contains(string(raw), "body") {
		t.Fatalf("outbound-emails: %d %s", st, raw)
	}

	// penerima menerima dengan token dari email; isi email dihapus; token tidak bisa dipakai ulang
	st, sess, raw := e.Call(t, "POST", "/invitations/accept", "", map[string]string{"token": token, "password": "password-panjang-1", "full_name": "Tamu"})
	if st != 200 || sess["access_token"] == nil {
		t.Fatalf("accept: %d %s", st, raw)
	}
	var after string
	_ = e.Pool.QueryRow(context.Background(), `SELECT body FROM outbound_emails WHERE to_email=$1`, em).Scan(&after)
	if strings.Contains(after, token) {
		t.Fatalf("token harus dihapus dari outbox setelah diterima: %q", after)
	}
	if st, _, _ := e.Call(t, "POST", "/invitations/accept", "", map[string]string{"token": token, "password": "password-panjang-1", "full_name": "Tamu"}); st != 401 {
		t.Fatalf("token sekali pakai want 401, got %d", st)
	}
	// pengundang yang menebak/menggunakan token acak tidak bisa mengambil alih
	if st, _, _ := e.Call(t, "POST", "/invitations/accept", "", map[string]string{"token": "tebakan-token", "password": "password-panjang-1", "full_name": "X"}); st != 401 {
		t.Fatalf("token acak want 401, got %d", st)
	}
	req := e.Invite(t, owner, "requester")
	if st, _, _ := e.Call(t, "GET", "/notifications/outbound-emails", req.Token, nil); st != 403 {
		t.Fatalf("requester tanpa audit.read want 403, got %d", st)
	}
}

func TestInvitationEmailDeliveryScrubsBodyRetriesAndMonitors(t *testing.T) {
	e := testutil.New(t, "../../../migrations")
	owner := e.Register(t, "Kirim Org")
	other := e.Register(t, "Org Lain")
	em, _, _ := inviteVia(t, e, owner, "finance")
	token := e.InvitationToken(t, em)
	// email undangan dari pendaftaran tes lain tidak boleh ikut diproses
	snd := &recSender{fail: errors.New("smtp: 451 coba lagi")}
	wk := notification.NewWorker(e.Pool, snd, notification.WorkerConfig{MaxAttempts: 2, OnlyOrg: owner.Org, Backoff: func(int) time.Duration { return 0 }},
		slog.New(slog.NewTextHandler(io.Discard, nil)))

	// gagal dua kali -> dead; isi (dengan token) dipertahankan agar bisa dicoba ulang; jejak error tersedia
	wk.RunOnce(context.Background())
	wk.RunOnce(context.Background())
	var status, body, lastErr string
	var attempts int
	if err := e.Pool.QueryRow(context.Background(), `SELECT status, body, COALESCE(last_error,''), attempts FROM outbound_emails WHERE to_email=$1`, em).
		Scan(&status, &body, &lastErr, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "dead" || attempts != 2 || !strings.Contains(lastErr, "451") || !strings.Contains(body, token) {
		t.Fatalf("dead: %s %d %q", status, attempts, lastErr)
	}
	st, _, raw := e.Call(t, "GET", "/notifications/outbound-emails?status=dead", owner.Token, nil)
	if st != 200 || !strings.Contains(string(raw), "451") || strings.Contains(string(raw), token) {
		t.Fatalf("pemantauan dead: %d %s", st, raw)
	}
	var list struct{ Items []struct{ ID string } }
	_ = json.Unmarshal(raw, &list)
	id := list.Items[0].ID

	// hak akses retry; organisasi lain tidak dapat menyentuhnya
	req := e.Invite(t, owner, "requester")
	for _, c := range []struct {
		a    testutil.Actor
		want int
	}{{req, 403}, {other, 404}} {
		if st, _, _ := e.Call(t, "POST", "/notifications/outbound-emails/"+id+"/retry", c.a.Token, nil); st != c.want {
			t.Fatalf("retry want %d, got %d", c.want, st)
		}
	}
	if st, _, _ := e.Call(t, "POST", "/notifications/outbound-emails/bukan-uuid/retry", owner.Token, nil); st != 404 {
		t.Fatalf("bukan uuid want 404, got %d", st)
	}
	// perbaiki penyebab dan antre ulang: terkirim sekali ke alamat yang benar, lalu isi dihapus
	snd.fail = nil
	if st, _, raw := e.Call(t, "POST", "/notifications/outbound-emails/"+id+"/retry", owner.Token, nil); st != 204 {
		t.Fatalf("retry: %d %s", st, raw)
	}
	wk.RunOnce(context.Background())
	var delivered int
	for _, m := range snd.mails {
		if m.to == em && strings.Contains(m.body, token) && strings.Contains(m.subject, "Kirim Org") {
			delivered++
		}
	}
	if delivered != 3 { // 2 percobaan gagal + 1 sukses
		t.Fatalf("percobaan pengiriman = %d, want 3", delivered)
	}
	_ = e.Pool.QueryRow(context.Background(), `SELECT status, body FROM outbound_emails WHERE to_email=$1`, em).Scan(&status, &body)
	if status != "sent" || strings.Contains(body, token) {
		t.Fatalf("setelah terkirim isi harus dihapus: %s %q", status, body)
	}
	if st, _, _ := e.Call(t, "POST", "/notifications/outbound-emails/"+id+"/retry", owner.Token, nil); st != 409 {
		t.Fatalf("retry yang sudah sent want 409, got %d", st)
	}
	// token yang sudah dikirim tetap dapat dipakai penerima (isi outbox dihapus, undangan tidak)
	st, _, raw = e.Call(t, "POST", "/invitations/accept", "", map[string]string{"token": token, "password": "password-panjang-1", "full_name": "Penerima"})
	if st != 200 {
		t.Fatalf("accept setelah terkirim: %d %s", st, raw)
	}
}

// modeServer membangun API dengan konfigurasi pengiriman undangan tertentu.
func modeServer(t *testing.T, d identity.InviteDelivery) (*testutil.Env, string, func(method, path, token string, body any) (int, map[string]any)) {
	t.Helper()
	e := testutil.New(t, "../../../migrations")
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokens := auth.NewTokenIssuer("test-secret-test-secret-test-secret-1", 5*time.Minute)
	ah := access.NewHandler(access.NewService(e.Pool), log)
	ih := identity.NewHandler(identity.NewService(e.Pool, tokens).WithInvitationDelivery(d), tokens, log, ah)
	srv := httptest.NewServer(server.NewRouter(log, e.Pool, ih.Mount, func(r chi.Router) { ah.Mount(r, ih.Authn) }))
	t.Cleanup(srv.Close)
	call := func(method, path, token string, body any) (int, map[string]any) {
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, srv.URL+"/api/v1"+path, rd)
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var m map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&m)
		return resp.StatusCode, m
	}
	st, m := call("POST", "/auth/register", "", map[string]string{
		"email": testutil.Uniq("owner"), "password": "password-panjang-1", "full_name": "Owner", "organization_name": "Mode Org"})
	if st != 201 {
		t.Fatalf("register: %d %v", st, m)
	}
	return e, m["access_token"].(string), call
}

func TestInvitationDeliveryModes(t *testing.T) {
	// pengembangan lokal tanpa SMTP: token dikembalikan agar alur dapat dicoba; tidak ada email di outbox
	e, tok, call := modeServer(t, identity.InviteDelivery{ExposeToken: true})
	em := testutil.Uniq("dev")
	st, m := call("POST", "/invitations", tok, map[string]string{"email": em, "role": "requester"})
	if st != 201 || m["token"] == nil || m["token"] == "" {
		t.Fatalf("mode dev: %d %v", st, m)
	}
	var n int
	_ = e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM outbound_emails WHERE to_email=$1`, em).Scan(&n)
	if n != 0 {
		t.Fatalf("mode dev tidak boleh menulis outbox: %d", n)
	}

	// tanpa jalur pengiriman apa pun (produksi tanpa SMTP): ditolak jelas, tanpa undangan yatim
	e2, tok2, call2 := modeServer(t, identity.InviteDelivery{})
	em2 := testutil.Uniq("none")
	st, m = call2("POST", "/invitations", tok2, map[string]string{"email": em2, "role": "requester"})
	errBody, _ := m["error"].(map[string]any)
	if st != 503 || errBody["code"] != "email_not_configured" {
		t.Fatalf("tanpa jalur pengiriman want 503 email_not_configured, got %d %v", st, m)
	}
	_ = e2.Pool.QueryRow(context.Background(), `SELECT count(*) FROM invitations WHERE email=$1`, em2).Scan(&n)
	if n != 0 {
		t.Fatalf("undangan yatim tidak boleh tersimpan: %d", n)
	}
	// validasi input tetap didahulukan atas konfigurasi
	if st, _ := call2("POST", "/invitations", tok2, map[string]string{"email": "bukan-email", "role": "requester"}); st != 422 {
		t.Fatalf("email salah want 422, got %d", st)
	}
	// tautan di email memakai fragmen (tidak dikirim ke server) bila APP_PUBLIC_URL diisi
	e3, tok3, call3 := modeServer(t, identity.InviteDelivery{Email: true, PublicURL: "https://app.procura.id/"})
	em3 := testutil.Uniq("url")
	if st, m := call3("POST", "/invitations", tok3, map[string]string{"email": em3, "role": "requester"}); st != 201 || m["token"] != nil {
		t.Fatalf("mode email: %d %v", st, m)
	}
	var mail string
	_ = e3.Pool.QueryRow(context.Background(), `SELECT body FROM outbound_emails WHERE to_email=$1`, em3).Scan(&mail)
	token := e3.InvitationToken(t, em3)
	if !strings.Contains(mail, "https://app.procura.id/accept-invitation#token="+token) || strings.Contains(mail, "?token=") {
		t.Fatalf("tautan penerimaan: %q", mail)
	}
}
