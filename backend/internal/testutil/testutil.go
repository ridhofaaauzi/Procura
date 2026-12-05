// Package testutil: server HTTP lengkap (semua modul) untuk tes integrasi. Butuh TEST_DATABASE_URL.
package testutil

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/config"
	"github.com/procura/procura/backend/internal/modules/access"
	"github.com/procura/procura/backend/internal/modules/approval"
	"github.com/procura/procura/backend/internal/modules/attachment"
	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/modules/budget"
	"github.com/procura/procura/backend/internal/modules/dashboard"
	"github.com/procura/procura/backend/internal/modules/department"
	"github.com/procura/procura/backend/internal/modules/goodsreceipt"
	"github.com/procura/procura/backend/internal/modules/identity"
	"github.com/procura/procura/backend/internal/modules/notification"
	"github.com/procura/procura/backend/internal/modules/platformadmin"
	"github.com/procura/procura/backend/internal/modules/po"
	"github.com/procura/procura/backend/internal/modules/pr"
	"github.com/procura/procura/backend/internal/modules/quotation"
	"github.com/procura/procura/backend/internal/modules/subscription"
	"github.com/procura/procura/backend/internal/modules/vendor"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/database"
	"github.com/procura/procura/backend/internal/server"
)

// Pool dibuka untuk tes yang memanggil service langsung (mis. concurrency).
type Env struct {
	srv           *httptest.Server
	Pool          *pgxpool.Pool
	Subscription  *subscription.Service
	PlatformAdmin *platformadmin.Service
}

type Actor struct{ Token, Org, Membership string }

// New menjalankan migration lalu menyalakan server uji. migrationsDir relatif terhadap paket pemanggil.
func New(t *testing.T, migrationsDir string) *Env {
	t.Helper()
	config.LoadDotEnv()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL tidak diset")
	}
	if err := database.Migrate(url, migrationsDir, "up"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := database.NewPool(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokens := auth.NewTokenIssuer("test-secret-test-secret-test-secret-1", 5*time.Minute)
	platformTokens := auth.NewPlatformTokenIssuer("test-secret-test-secret-test-secret-1", 5*time.Minute)
	subSvc := subscription.NewService(pool).WithAllowInternalPaidUpgrade(true)
	paSvc := platformadmin.NewService(pool, platformTokens).WithSubscription(subSvc)
	pah := platformadmin.NewHandler(paSvc, platformTokens, log)
	subh := subscription.NewHandler(subSvc, log)
	accessSvc := access.NewService(pool).WithSubscription(subSvc)
	ah := access.NewHandler(accessSvc, log)
	// Mode produksi: token undangan dikirim lewat outbox email dan tidak pernah ada di respons API.
	idSvc := identity.NewService(pool, tokens).WithSubscription(subSvc).WithInvitationDelivery(identity.InviteDelivery{Email: true})
	ih := identity.NewHandler(idSvc, tokens, log, ah)
	dh := department.NewHandler(department.NewService(pool), log)
	vh := vendor.NewHandler(vendor.NewService(pool), log)
	budgetSvc := budget.NewService(pool)
	bh := budget.NewHandler(budgetSvc, log)
	notificationSvc := notification.NewService(pool, true).WithSubscription(subSvc) // email aktif agar baris outbox terbentuk; worker dijalankan tes secara manual
	subSvc.WithNotifications(accessSvc, func(ctx context.Context, tx pgx.Tx, orgID string, recipients []string, typ, title, body, entityType, entityID string) error {
		return notificationSvc.Notify(ctx, tx, orgID, recipients, notification.Message{
			Type: typ, Title: title, Body: body, EntityType: entityType, EntityID: entityID,
		})
	})
	nh := notification.NewHandler(notificationSvc, log)
	approvalSvc := approval.NewService(pool, accessSvc, budgetSvc, notificationSvc).WithSubscription(subSvc)
	auph := approval.NewHandler(approvalSvc, log)
	ph := pr.NewHandler(pr.NewService(pool, accessSvc, approvalSvc), log)
	qh := quotation.NewHandler(quotation.NewService(pool), log)
	poh := po.NewHandler(po.NewService(pool, budgetSvc, notificationSvc), log)
	grnh := goodsreceipt.NewHandler(goodsreceipt.NewService(pool, notificationSvc), log)
	dbh := dashboard.NewHandler(dashboard.NewService(pool, accessSvc), log)
	auh := audit.NewHandler(audit.NewService(pool), log)
	attStore, err := attachment.NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	atth := attachment.NewHandler(attachment.NewService(pool, accessSvc, attStore), log)
	srv := httptest.NewServer(server.NewRouter(log, pool, ih.Mount,
		func(r chi.Router) { ah.Mount(r, ih.Authn) },
		func(r chi.Router) { auh.Mount(r, ih.Authn, ah.Require) },
		func(r chi.Router) { dh.Mount(r, ih.Authn, ah.Require) },
		func(r chi.Router) { vh.Mount(r, ih.Authn, ah.Require) },
		func(r chi.Router) { bh.Mount(r, ih.Authn, ah.Require) },
		func(r chi.Router) { ph.Mount(r, ih.Authn, ah.Require, ah.RequireAny) },
		func(r chi.Router) { auph.Mount(r, ih.Authn, ah.Require) },
		func(r chi.Router) { qh.Mount(r, ih.Authn, ah.Require) },
		func(r chi.Router) { poh.Mount(r, ih.Authn, ah.Require) },
		func(r chi.Router) { grnh.Mount(r, ih.Authn, ah.Require) },
		func(r chi.Router) { nh.Mount(r, ih.Authn, ah.Require) },
		func(r chi.Router) { dbh.Mount(r, ih.Authn) },
		func(r chi.Router) { atth.Mount(r, ih.Authn) },
		func(r chi.Router) { subh.Mount(r, ih.Authn, ah.Require) },
		pah.Mount))
	t.Cleanup(srv.Close)
	return &Env{srv: srv, Pool: pool, Subscription: subSvc, PlatformAdmin: paSvc}
}

// Call mengirim request ke /api/v1<path>; mengembalikan status, body JSON object (jika ada), dan body mentah.
func (e *Env) Call(t *testing.T, method, path, token string, body any) (int, map[string]any, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+"/api/v1"+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return resp.StatusCode, m, raw
}

// GetRaw mengirim GET ke /api/v1<path> dan mengembalikan status, header, dan body mentah (untuk respons non-JSON seperti CSV).
func (e *Env) GetRaw(t *testing.T, path, token string) (int, http.Header, []byte) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, e.srv.URL+"/api/v1"+path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, raw
}

// Upload mengirim multipart/form-data (field "file") ke /api/v1<path>.
func (e *Env) Upload(t *testing.T, path, token, filename string, data []byte) (int, map[string]any, []byte) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/v1"+path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return resp.StatusCode, m, raw
}

// ParseCSV memeriksa BOM UTF-8 lalu mengurai CSV; baris pertama = header.
func ParseCSV(t *testing.T, raw []byte) [][]string {
	t.Helper()
	s := string(raw)
	if !strings.HasPrefix(s, "\xEF\xBB\xBF") {
		t.Fatalf("CSV harus berawalan BOM UTF-8: %q", s[:min(len(s), 20)])
	}
	recs, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(s, "\xEF\xBB\xBF"))).ReadAll()
	if err != nil {
		t.Fatalf("CSV tidak valid: %v\n%s", err, s)
	}
	return recs
}

// CSVColumn mengembalikan seluruh nilai kolom bernama name (tanpa header).
func CSVColumn(t *testing.T, recs [][]string, name string) []string {
	t.Helper()
	for i, h := range recs[0] {
		if h == name {
			var out []string
			for _, r := range recs[1:] {
				out = append(out, r[i])
			}
			return out
		}
	}
	t.Fatalf("kolom %q tidak ada: %v", name, recs[0])
	return nil
}

// ContainsStr memeriksa keberadaan want di slice xs.
func ContainsStr(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

// Uniq membuat email unik lintas paket tes yang berjalan paralel: nanodetik saja bisa kembar pada jam kasar.
func Uniq(p string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s-%d-%x@example.com", p, time.Now().UnixNano(), b)
}

func (e *Env) member(t *testing.T, token, org string) Actor {
	_, me, _ := e.Call(t, "GET", "/me", token, nil)
	return Actor{Token: token, Org: org, Membership: me["memberships"].([]any)[0].(map[string]any)["membership_id"].(string)}
}

// Register membuat user + organisasi baru; aktornya adalah owner.
func (e *Env) Register(t *testing.T, org string) Actor {
	t.Helper()
	st, m, raw := e.Call(t, "POST", "/auth/register", "", map[string]string{
		"email": Uniq("own"), "password": "password-panjang-1", "full_name": "Owner", "organization_name": org})
	if st != 201 {
		t.Fatalf("register: %d %s", st, raw)
	}
	return e.member(t, m["access_token"].(string), m["organization_id"].(string))
}

// UpgradeToGrowth menaikkan paket organisasi ke Growth untuk tes yang menguji fitur lanjutan (workflow override, RBAC kustom, email).
func (e *Env) UpgradeToGrowth(t *testing.T, owner Actor) {
	t.Helper()
	st, _, raw := e.Call(t, "POST", "/billing/checkout", owner.Token, map[string]string{"plan_code": "growth"})
	if st != 200 {
		t.Fatalf("upgrade growth: %d %s", st, raw)
	}
}

// Invite menambahkan anggota baru ke organisasi owner dengan role tertentu. Alur memakai jalur produksi:
// respons undangan tidak boleh memuat token; token dibaca dari email di outbox.
func (e *Env) Invite(t *testing.T, owner Actor, role string) Actor {
	t.Helper()
	email := Uniq(role)
	st, inv, raw := e.Call(t, "POST", "/invitations", owner.Token, map[string]string{"email": email, "role": role})
	if st != 201 {
		t.Fatalf("invite %s: %d %s", role, st, raw)
	}
	if _, leaked := inv["token"]; leaked {
		t.Fatalf("token undangan bocor di respons API: %s", raw)
	}
	st, m, raw := e.Call(t, "POST", "/invitations/accept", "", map[string]string{
		"token": e.InvitationToken(t, email), "password": "password-panjang-1", "full_name": role})
	if st != 200 {
		t.Fatalf("accept: %d %s", st, raw)
	}
	return e.member(t, m["access_token"].(string), owner.Org)
}

// InvitationToken membaca token dari email undangan terakhir untuk alamat tersebut (sebelum worker menghapus isinya).
func (e *Env) InvitationToken(t *testing.T, email string) string {
	t.Helper()
	var body string
	if err := e.Pool.QueryRow(context.Background(), `SELECT body FROM outbound_emails WHERE to_email=$1 AND purpose='invitation'
		ORDER BY created_at DESC LIMIT 1`, email).Scan(&body); err != nil {
		t.Fatalf("email undangan untuk %s tidak ada di outbox: %v", email, err)
	}
	for _, line := range strings.Split(body, "\n") {
		if tok, ok := strings.CutPrefix(line, "Token undangan: "); ok {
			return strings.TrimSpace(tok)
		}
	}
	t.Fatalf("token tidak ditemukan di isi email: %q", body)
	return ""
}
