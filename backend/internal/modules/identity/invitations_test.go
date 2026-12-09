package identity_test

import (
	"testing"

	"github.com/procura/procura/backend/internal/testutil"
)

func TestListAndRevokePendingInvitation(t *testing.T) {
	e := testutil.New(t, "../../../migrations")
	owner := e.Register(t, "PT Revoke Invite")
	foreign := e.Register(t, "PT Asing Invite")

	email := testutil.Uniq("pending")
	st, inv, raw := e.Call(t, "POST", "/invitations", owner.Token, map[string]string{
		"email": email,
		"role":  "requester",
	})
	if st != 201 {
		t.Fatalf("create invite: %d %s", st, raw)
	}
	invID := inv["id"].(string)

	// Daftar undangan pending menampilkan undangan baru.
	st, list, _ := e.Call(t, "GET", "/invitations", owner.Token, nil)
	if st != 200 || len(list["items"].([]any)) != 1 {
		t.Fatalf("list invitations: %d %+v", st, list)
	}

	// Organisasi lain tidak bisa membatalkan undangan kita (404).
	if st, _, _ := e.Call(t, "DELETE", "/invitations/"+invID, foreign.Token, nil); st != 404 {
		t.Fatalf("expected 404 cross-tenant revoke, got %d", st)
	}

	// Owner membatalkan undangan -> 204, daftar kosong, dan token tidak bisa dipakai accept lagi.
	if st, _, raw := e.Call(t, "DELETE", "/invitations/"+invID, owner.Token, nil); st != 204 {
		t.Fatalf("revoke invitation: %d %s", st, raw)
	}
	st, list, _ = e.Call(t, "GET", "/invitations", owner.Token, nil)
	if st != 200 || len(list["items"].([]any)) != 0 {
		t.Fatalf("expected 0 pending invitations after revoke, got %d %+v", st, list)
	}
	tok := e.InvitationToken(t, email)
	if st, _, _ := e.Call(t, "POST", "/invitations/accept", "", map[string]string{
		"token": tok, "password": "PasswordKuat!2026", "full_name": "Batal",
	}); st != 401 {
		t.Fatalf("expected 401 accepting revoked invitation, got %d", st)
	}
}
