package access_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/procura/procura/backend/internal/config"
	"github.com/procura/procura/backend/internal/modules/access"
	"github.com/procura/procura/backend/internal/modules/identity"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/database"
	"github.com/procura/procura/backend/internal/server"
	"github.com/procura/procura/backend/internal/testutil"
)

func TestEffectiveDenyWins(t *testing.T) {
	cases := []struct {
		name                 string
		role, grants, denies []string
		want                 []string
	}{
		{"hanya role", []string{"a", "b"}, nil, nil, []string{"a", "b"}},
		{"grant menambah", []string{"a"}, []string{"b"}, nil, []string{"a", "b"}},
		{"deny mengurangi role", []string{"a", "b"}, nil, []string{"b"}, []string{"a"}},
		{"deny menang atas grant", []string{"a"}, []string{"b"}, []string{"b"}, []string{"a"}},
		{"deny pada permission yang tak dimiliki", []string{"a"}, nil, []string{"z"}, []string{"a"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := []string{}
			for k := range access.Effective(c.role, c.grants, c.denies) {
				got = append(got, k)
			}
			sort.Strings(got)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v want %v", got, c.want)
			}
		})
	}
}

// ---------- integrasi HTTP (butuh TEST_DATABASE_URL) ----------

type env struct{ srv *httptest.Server }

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
	srv := httptest.NewServer(server.NewRouter(log, pool, ih.Mount, func(r chi.Router) { ah.Mount(r, ih.Authn) }))
	t.Cleanup(srv.Close)
	return &env{srv}
}

func (e *env) call(t *testing.T, method, path, token string, body any) (int, map[string]any, []byte) {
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

func uniq(p string) string { return testutil.Uniq(p) }

type actor struct {
	token, refresh, org, membership string
}

func (e *env) register(t *testing.T, org string) actor {
	t.Helper()
	st, m, raw := e.call(t, "POST", "/auth/register", "", map[string]string{
		"email": uniq("own"), "password": "password-panjang-1", "full_name": "Owner", "organization_name": org})
	if st != 201 {
		t.Fatalf("register: %d %s", st, raw)
	}
	a := actor{token: m["access_token"].(string), refresh: m["refresh_token"].(string), org: m["organization_id"].(string)}
	_, me, _ := e.call(t, "GET", "/me", a.token, nil)
	a.membership = me["memberships"].([]any)[0].(map[string]any)["membership_id"].(string)
	return a
}

// invite membuat anggota baru dengan role tertentu lewat undangan.
func (e *env) invite(t *testing.T, owner actor, role string) actor {
	t.Helper()
	em := uniq(role)
	st, inv, raw := e.call(t, "POST", "/invitations", owner.token, map[string]string{"email": em, "role": role})
	if st != 201 {
		t.Fatalf("invite %s: %d %s", role, st, raw)
	}
	st, m, raw := e.call(t, "POST", "/invitations/accept", "", map[string]string{
		"token": inv["token"].(string), "password": "password-panjang-1", "full_name": role})
	if st != 200 {
		t.Fatalf("accept: %d %s", st, raw)
	}
	a := actor{token: m["access_token"].(string), refresh: m["refresh_token"].(string), org: owner.org}
	_, me, _ := e.call(t, "GET", "/me", a.token, nil)
	a.membership = me["memberships"].([]any)[0].(map[string]any)["membership_id"].(string)
	return a
}

func perms(t *testing.T, e *env, a actor) map[string]bool {
	t.Helper()
	_, m, _ := e.call(t, "GET", "/me/permissions", a.token, nil)
	out := map[string]bool{}
	for _, p := range m["permissions"].([]any) {
		out[p.(string)] = true
	}
	return out
}

func TestEndpointPermissionEnforcement(t *testing.T) {
	e := setup(t)
	owner := e.register(t, "Perm Org")
	req := e.invite(t, owner, "requester")

	// requester tidak punya member.invite / member.read / role.manage
	for _, c := range []struct{ method, path string }{
		{"POST", "/invitations"}, {"GET", "/members"}, {"GET", "/roles"},
	} {
		if st, _, _ := e.call(t, c.method, c.path, req.token, map[string]string{"email": "a@b.co", "role": "finance"}); st != 403 {
			t.Fatalf("%s %s: want 403, got %d", c.method, c.path, st)
		}
	}
	if st, _, _ := e.call(t, "GET", "/members", "", nil); st != 401 {
		t.Fatalf("tanpa token: want 401, got %d", st)
	}
	if st, _, _ := e.call(t, "GET", "/members", owner.token, nil); st != 200 {
		t.Fatalf("owner: want 200, got %d", st)
	}
}

func TestCustomGrantDenyOverrides(t *testing.T) {
	e := setup(t)
	owner := e.register(t, "Override Org")
	req := e.invite(t, owner, "requester")

	if perms(t, e, req)["member.read"] {
		t.Fatal("requester seharusnya belum punya member.read")
	}
	// grant: requester mendapat member.read -> /members terbuka
	if st, _, raw := e.call(t, "PUT", "/members/"+req.membership+"/overrides/member.read", owner.token, map[string]string{"effect": "grant"}); st != 204 {
		t.Fatalf("grant: %d %s", st, raw)
	}
	if st, _, _ := e.call(t, "GET", "/members", req.token, nil); st != 200 {
		t.Fatalf("setelah grant want 200, got %d", st)
	}
	// deny menang atas grant
	if st, _, _ := e.call(t, "PUT", "/members/"+req.membership+"/overrides/member.read", owner.token, map[string]string{"effect": "deny"}); st != 204 {
		t.Fatalf("deny: %d", st)
	}
	if st, _, _ := e.call(t, "GET", "/members", req.token, nil); st != 403 {
		t.Fatalf("setelah deny want 403, got %d", st)
	}
	// deny pada permission bawaan role
	if st, _, _ := e.call(t, "PUT", "/members/"+req.membership+"/overrides/pr.create", owner.token, map[string]string{"effect": "deny"}); st != 204 {
		t.Fatal("deny pr.create gagal")
	}
	if perms(t, e, req)["pr.create"] {
		t.Fatal("pr.create seharusnya dicabut oleh deny")
	}
	// hapus override -> kembali ke permission role
	e.call(t, "DELETE", "/members/"+req.membership+"/overrides/pr.create", owner.token, nil)
	if !perms(t, e, req)["pr.create"] {
		t.Fatal("pr.create seharusnya kembali setelah override dihapus")
	}
}

func TestOwnerProtectionAndEscalationGuard(t *testing.T) {
	e := setup(t)
	owner := e.register(t, "Guard Org")
	admin := e.invite(t, owner, "admin")
	proc := e.invite(t, owner, "procurement")

	// owner tidak dapat di-deny atau diubah rolenya, bahkan oleh admin
	if st, _, _ := e.call(t, "PUT", "/members/"+owner.membership+"/overrides/org.read", admin.token, map[string]string{"effect": "deny"}); st != 403 {
		t.Fatalf("deny owner: want 403, got %d", st)
	}
	if st, _, _ := e.call(t, "PUT", "/members/"+owner.membership+"/role", admin.token, map[string]string{"role": "requester"}); st != 403 {
		t.Fatalf("ubah role owner: want 403, got %d", st)
	}
	// admin tidak punya budget.manage -> tidak boleh memberikannya (anti eskalasi)
	if st, _, _ := e.call(t, "PUT", "/members/"+proc.membership+"/overrides/budget.manage", admin.token, map[string]string{"effect": "grant"}); st != 403 {
		t.Fatalf("eskalasi grant: want 403, got %d", st)
	}
	// admin tidak boleh mengangkat ke role 'procurement' yang punya permission di luar miliknya
	req := e.invite(t, owner, "requester")
	if st, _, _ := e.call(t, "PUT", "/members/"+req.membership+"/role", admin.token, map[string]string{"role": "procurement"}); st != 403 {
		t.Fatalf("eskalasi role: want 403, got %d", st)
	}
	// ... tetapi boleh ke role yang permission-nya bagian dari miliknya
	if st, _, raw := e.call(t, "PUT", "/members/"+req.membership+"/role", admin.token, map[string]string{"role": "admin"}); st != 204 {
		t.Fatalf("role admin->admin: want 204, got %d %s", st, raw)
	}
	// owner tidak dapat dijadikan target undangan
	if st, _, _ := e.call(t, "POST", "/invitations", admin.token, map[string]string{"email": uniq("o"), "role": "owner"}); st != 403 {
		t.Fatalf("undang owner: want 403, got %d", st)
	}
	// role owner tidak bisa diedit permission-nya
	_, roles, raw := e.call(t, "GET", "/roles", admin.token, nil)
	_ = roles
	var list []struct{ ID, Code string }
	_ = json.Unmarshal(raw, &list)
	for _, r := range list {
		if r.Code == "owner" {
			if st, _, _ := e.call(t, "PUT", "/roles/"+r.ID+"/permissions", admin.token, map[string]any{"permissions": []string{}}); st != 403 {
				t.Fatalf("edit role owner: want 403, got %d", st)
			}
		}
	}
}

func TestTenantIsolationOnMemberEndpoints(t *testing.T) {
	e := setup(t)
	a := e.register(t, "Tenant A")
	b := e.register(t, "Tenant B")

	// ID membership dan role milik tenant lain dimanipulasi di URL (AC-03)
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/members/" + b.membership + "/permissions", nil},
		{"PUT", "/members/" + b.membership + "/overrides/org.read", map[string]string{"effect": "deny"}},
		{"PUT", "/members/" + b.membership + "/role", map[string]string{"role": "requester"}},
		{"DELETE", "/members/" + b.membership + "/overrides/org.read", nil},
	} {
		if st, _, _ := e.call(t, c.method, c.path, a.token, c.body); st != 404 {
			t.Fatalf("%s %s: want 404, got %d", c.method, c.path, st)
		}
	}
	_, _, raw := e.call(t, "GET", "/roles", b.token, nil)
	var bRoles []struct{ ID, Code string }
	_ = json.Unmarshal(raw, &bRoles)
	if st, _, _ := e.call(t, "PUT", "/roles/"+bRoles[0].ID+"/permissions", a.token, map[string]any{"permissions": []string{}}); st != 404 {
		t.Fatalf("edit role tenant lain: want 404, got %d", st)
	}
	// daftar anggota hanya berisi anggota organisasi sendiri
	_, _, raw = e.call(t, "GET", "/members", a.token, nil)
	var members []struct {
		MembershipID string `json:"membership_id"`
	}
	_ = json.Unmarshal(raw, &members)
	if len(members) != 1 || members[0].MembershipID != a.membership {
		t.Fatalf("member list bocor: %s", raw)
	}
}

func TestRolePermissionEditTakesEffect(t *testing.T) {
	e := setup(t)
	owner := e.register(t, "Role Edit Org")
	admin := e.invite(t, owner, "admin")
	fin := e.invite(t, owner, "finance")

	_, _, raw := e.call(t, "GET", "/roles", owner.token, nil)
	var roles []struct {
		ID, Code    string
		Permissions []string
	}
	_ = json.Unmarshal(raw, &roles)
	var finID string
	for _, r := range roles {
		if r.Code == "finance" {
			finID = r.ID
		}
	}
	if perms(t, e, fin)["vendor.read"] {
		t.Fatal("finance belum boleh vendor.read")
	}
	// admin tidak boleh menambahkan permission yang tidak ia miliki
	if st, _, _ := e.call(t, "PUT", "/roles/"+finID+"/permissions", admin.token, map[string]any{"permissions": []string{"budget.read", "vendor.manage"}}); st != 403 {
		t.Fatalf("want 403, got %d", st)
	}
	// owner boleh
	if st, _, raw := e.call(t, "PUT", "/roles/"+finID+"/permissions", owner.token, map[string]any{"permissions": []string{"budget.read", "vendor.read"}}); st != 204 {
		t.Fatalf("owner edit: %d %s", st, raw)
	}
	got := perms(t, e, fin)
	if !got["vendor.read"] || got["budget.manage"] {
		t.Fatalf("permission role tidak berubah sesuai harapan: %v", got)
	}
	if st, _, _ := e.call(t, "PUT", "/roles/"+finID+"/permissions", owner.token, map[string]any{"permissions": []string{"tidak.ada"}}); st != 422 {
		t.Fatalf("permission tidak dikenal: want 422, got %d", st)
	}
}

// ID yang bukan UUID harus menjadi 404, bukan 500 (error database yang bocor sebagai kegagalan server).
func TestMalformedIDsAreNotFound(t *testing.T) {
	e := setup(t)
	owner := e.register(t, "Malformed ID Org")
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/members/x/permissions", nil},
		{"PUT", "/members/x/role", map[string]string{"role": "admin"}},
		{"PUT", "/members/x/overrides/org.read", map[string]string{"effect": "deny"}},
		{"DELETE", "/members/x/overrides/org.read", nil},
		{"PUT", "/roles/x/permissions", map[string]any{"permissions": []string{}}},
	} {
		if st, _, raw := e.call(t, c.method, c.path, owner.token, c.body); st != 404 {
			t.Fatalf("%s %s want 404, got %d %s", c.method, c.path, st, raw)
		}
	}
}
