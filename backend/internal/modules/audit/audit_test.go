package audit_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/procura/procura/backend/internal/config"
	"github.com/procura/procura/backend/internal/modules/access"
	"github.com/procura/procura/backend/internal/modules/audit"
	"github.com/procura/procura/backend/internal/modules/identity"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/database"
	"github.com/procura/procura/backend/internal/server"
	"github.com/procura/procura/backend/internal/testutil"
)

type env struct {
	srv  *httptest.Server
	pool *pgxpool.Pool
}

func setup(t *testing.T) *env {
	t.Helper()
	config.LoadDotEnv()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL tidak diset")
	}
	if err := database.Migrate(url, "../../../migrations", "up"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := database.NewPool(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokens := auth.NewTokenIssuer("test-secret-test-secret-test-secret-1", 5*time.Minute)
	ah := access.NewHandler(access.NewService(pool), log)
	ih := identity.NewHandler(identity.NewService(pool, tokens), tokens, log, ah)
	auh := audit.NewHandler(audit.NewService(pool), log)
	srv := httptest.NewServer(server.NewRouter(log, pool, ih.Mount,
		func(r chi.Router) { ah.Mount(r, ih.Authn) },
		func(r chi.Router) { auh.Mount(r, ih.Authn, ah.Require) }))
	t.Cleanup(srv.Close)
	return &env{srv, pool}
}

func (e *env) call(t *testing.T, method, path, token string, body any) (int, []byte) {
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
	return resp.StatusCode, raw
}

func uniq(p string) string { return testutil.Uniq(p) }

type actor struct{ token, refresh, org, membership string }

func parse(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("json: %v %s", err, raw)
	}
	return m
}

func (e *env) register(t *testing.T, org string) actor {
	t.Helper()
	st, raw := e.call(t, "POST", "/auth/register", "", map[string]string{
		"email": uniq("own"), "password": "password-panjang-1", "full_name": "Owner", "organization_name": org})
	if st != 201 {
		t.Fatalf("register: %d %s", st, raw)
	}
	m := parse(t, raw)
	a := actor{token: m["access_token"].(string), refresh: m["refresh_token"].(string), org: m["organization_id"].(string)}
	_, meRaw := e.call(t, "GET", "/me", a.token, nil)
	a.membership = parse(t, meRaw)["memberships"].([]any)[0].(map[string]any)["membership_id"].(string)
	return a
}

func (e *env) invite(t *testing.T, owner actor, role string) actor {
	t.Helper()
	st, raw := e.call(t, "POST", "/invitations", owner.token, map[string]string{"email": uniq(role), "role": role})
	if st != 201 {
		t.Fatalf("invite: %d %s", st, raw)
	}
	st, raw = e.call(t, "POST", "/invitations/accept", "", map[string]string{
		"token": parse(t, raw)["token"].(string), "password": "password-panjang-1", "full_name": role})
	if st != 200 {
		t.Fatalf("accept: %d %s", st, raw)
	}
	m := parse(t, raw)
	a := actor{token: m["access_token"].(string), refresh: m["refresh_token"].(string), org: owner.org}
	_, meRaw := e.call(t, "GET", "/me", a.token, nil)
	a.membership = parse(t, meRaw)["memberships"].([]any)[0].(map[string]any)["membership_id"].(string)
	return a
}

type logEntry struct {
	ID         string         `json:"id"`
	Action     string         `json:"action"`
	EntityType string         `json:"entity_type"`
	EntityID   *string        `json:"entity_id"`
	ActorName  *string        `json:"actor_name"`
	Metadata   map[string]any `json:"metadata"`
	RequestID  *string        `json:"request_id"`
}

type logPage struct {
	Items      []logEntry `json:"items"`
	NextCursor string     `json:"next_cursor"`
}

func (e *env) logs(t *testing.T, a actor, query string) logPage {
	t.Helper()
	st, raw := e.call(t, "GET", "/audit-logs"+query, a.token, nil)
	if st != 200 {
		t.Fatalf("audit-logs: %d %s", st, raw)
	}
	var p logPage
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func actions(p logPage) map[string]bool {
	m := map[string]bool{}
	for _, i := range p.Items {
		m[i.Action] = true
	}
	return m
}

func TestAuditRecordsIdentityAndAuthorizationEvents(t *testing.T) {
	e := setup(t)
	owner := e.register(t, "Audit Org")
	req := e.invite(t, owner, "requester")

	e.call(t, "PUT", "/members/"+req.membership+"/overrides/member.read", owner.token, map[string]string{"effect": "grant"})
	e.call(t, "PUT", "/members/"+req.membership+"/role", owner.token, map[string]string{"role": "finance"})
	e.call(t, "DELETE", "/members/"+req.membership+"/overrides/member.read", owner.token, nil)
	e.call(t, "DELETE", "/members/"+req.membership+"/overrides/member.read", owner.token, nil) // tidak ada lagi: tidak dicatat
	e.call(t, "POST", "/auth/logout", "", map[string]string{"refresh_token": req.refresh})

	p := e.logs(t, owner, "?limit=100")
	got := actions(p)
	for _, want := range []string{"user.register", "organization.create", "invitation.create", "invitation.accept",
		"membership.create", "permission.override_set", "membership.role_change", "permission.override_remove", "auth.logout"} {
		if !got[want] {
			t.Errorf("audit tidak mencatat %q (ada: %v)", want, got)
		}
	}
	removes := 0
	for _, i := range p.Items {
		if i.Action == "permission.override_remove" {
			removes++
		}
		if i.Action == "membership.role_change" {
			if i.Metadata["from"] != "requester" || i.Metadata["to"] != "finance" {
				t.Errorf("metadata role_change salah: %v", i.Metadata)
			}
			if i.EntityID == nil || *i.EntityID != req.membership {
				t.Errorf("entity_id salah: %v", i.EntityID)
			}
			if i.ActorName == nil || *i.ActorName != "Owner" || i.RequestID == nil || *i.RequestID == "" {
				t.Errorf("actor/request id tidak tercatat: %+v", i)
			}
		}
	}
	if removes != 1 {
		t.Errorf("override_remove tercatat %d kali, harus 1", removes)
	}

	// filter
	f := e.logs(t, owner, "?action=membership.role_change")
	if len(f.Items) != 1 {
		t.Errorf("filter action: want 1, got %d", len(f.Items))
	}
	f = e.logs(t, owner, "?entity_type=membership&entity_id="+req.membership)
	if len(f.Items) < 3 {
		t.Errorf("filter entity: want >=3, got %d", len(f.Items))
	}
}

func TestAuditPermissionAndTenantIsolation(t *testing.T) {
	e := setup(t)
	a := e.register(t, "Audit A")
	b := e.register(t, "Audit B")
	reqA := e.invite(t, a, "requester")

	if st, _ := e.call(t, "GET", "/audit-logs", reqA.token, nil); st != 403 {
		t.Fatalf("requester tanpa audit.read: want 403, got %d", st)
	}
	if st, _ := e.call(t, "GET", "/audit-logs", "", nil); st != 401 {
		t.Fatalf("tanpa token: want 401, got %d", st)
	}
	// log tenant B tidak memuat entri tenant A
	pa := e.logs(t, a, "?limit=100")
	pb := e.logs(t, b, "?limit=100")
	idsA := map[string]bool{}
	for _, i := range pa.Items {
		idsA[i.ID] = true
	}
	for _, i := range pb.Items {
		if idsA[i.ID] {
			t.Fatalf("log tenant A bocor ke tenant B: %s", i.ID)
		}
		if i.Action == "invitation.create" {
			t.Fatalf("event tenant A muncul di tenant B")
		}
	}
	// param tidak valid
	if st, _ := e.call(t, "GET", "/audit-logs?cursor=ngawur", a.token, nil); st != 422 {
		t.Fatalf("cursor salah: want 422, got %d", st)
	}
	if st, _ := e.call(t, "GET", "/audit-logs?from=kemarin", a.token, nil); st != 422 {
		t.Fatalf("from salah: want 422, got %d", st)
	}
}

func TestAuditPagination(t *testing.T) {
	e := setup(t)
	owner := e.register(t, "Audit Page")
	for i := 0; i < 3; i++ {
		e.invite(t, owner, "requester")
	}
	all := e.logs(t, owner, "?limit=100")
	seen := map[string]bool{}
	cursor := ""
	pages := 0
	for {
		q := "?limit=4"
		if cursor != "" {
			q += "&cursor=" + cursor
		}
		p := e.logs(t, owner, q)
		pages++
		for _, i := range p.Items {
			if seen[i.ID] {
				t.Fatalf("entri duplikat antar halaman: %s", i.ID)
			}
			seen[i.ID] = true
		}
		if p.NextCursor == "" {
			break
		}
		cursor = p.NextCursor
		if pages > 20 {
			t.Fatal("pagination tidak berhenti")
		}
	}
	if len(seen) != len(all.Items) || pages < 2 {
		t.Fatalf("pagination tidak lengkap: %d dari %d, %d halaman", len(seen), len(all.Items), pages)
	}
}

func TestAuditLogIsAppendOnly(t *testing.T) {
	e := setup(t)
	e.register(t, "Audit Immutable")
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE audit_logs SET action='dihapus'`); err == nil {
		t.Fatal("UPDATE audit_logs seharusnya ditolak")
	}
	if _, err := e.pool.Exec(ctx, `DELETE FROM audit_logs`); err == nil {
		t.Fatal("DELETE audit_logs seharusnya ditolak")
	}
	if _, err := e.pool.Exec(ctx, `TRUNCATE audit_logs`); err == nil {
		t.Fatal("TRUNCATE audit_logs seharusnya ditolak")
	}
}

func TestAuditFailureRollsBackChange(t *testing.T) {
	e := setup(t)
	owner := e.register(t, "Audit Atomic")
	req := e.invite(t, owner, "requester")

	// jika audit gagal ditulis, perubahan datanya ikut dibatalkan
	ctx := context.Background()
	// constraint hanya berlaku untuk organisasi milik test ini, agar paket test paralel tidak terganggu
	cname := "tmp_block_" + owner.org[:8]
	if _, err := e.pool.Exec(ctx, fmt.Sprintf(
		`ALTER TABLE audit_logs ADD CONSTRAINT %s CHECK (organization_id IS DISTINCT FROM '%s'::uuid OR action <> 'membership.role_change') NOT VALID`,
		cname, owner.org)); err != nil {
		t.Fatal(err)
	}
	defer e.pool.Exec(ctx, "ALTER TABLE audit_logs DROP CONSTRAINT "+cname) //nolint:errcheck

	st, _ := e.call(t, "PUT", "/members/"+req.membership+"/role", owner.token, map[string]string{"role": "finance"})
	if st != 500 {
		t.Fatalf("want 500 saat audit gagal, got %d", st)
	}
	var role string
	if err := e.pool.QueryRow(ctx, `SELECT r.code FROM memberships m JOIN roles r ON r.id=m.role_id WHERE m.id=$1`, req.membership).Scan(&role); err != nil {
		t.Fatal(err)
	}
	if role != "requester" {
		t.Fatalf("role berubah (%s) padahal audit gagal; seharusnya rollback", role)
	}
}
