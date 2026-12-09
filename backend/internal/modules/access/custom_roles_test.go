package access_test

import (
	"testing"

	"github.com/procura/procura/backend/internal/testutil"
)

func TestCreateAndDeleteCustomRole(t *testing.T) {
	e := testutil.New(t, "../../../migrations")
	owner := e.Register(t, "PT Custom Role")

	// Starter ditolak (402/403 plan_feature_unavailable).
	if st, _, _ := e.Call(t, "POST", "/roles", owner.Token, map[string]any{
		"code":        "auditor",
		"name":        "Auditor",
		"permissions": []string{"audit.read", "po.read"},
	}); st != 403 && st != 402 {
		t.Fatalf("expected 402/403 on Starter for custom role, got %d", st)
	}

	// Upgrade ke Growth -> buat custom role berhasil.
	e.UpgradeToGrowth(t, owner)
	st, created, raw := e.Call(t, "POST", "/roles", owner.Token, map[string]any{
		"code":        "auditor",
		"name":        "Auditor Internal",
		"permissions": []string{"audit.read", "po.read"},
	})
	if st != 201 {
		t.Fatalf("create custom role: %d %s", st, raw)
	}
	roleID := created["id"].(string)

	// Duplikat kode ditolak 409.
	if st, _, _ := e.Call(t, "POST", "/roles", owner.Token, map[string]any{
		"code": "auditor", "name": "Duplikat", "permissions": []string{"audit.read"},
	}); st != 409 {
		t.Fatalf("expected 409 duplicate role code, got %d", st)
	}

	// Role yang masih dipakai undangan pending tidak boleh dihapus (409).
	st, inv, _ := e.Call(t, "POST", "/invitations", owner.Token, map[string]string{
		"email": testutil.Uniq("aud"), "role": "auditor",
	})
	if st != 201 {
		t.Fatalf("invite with custom role: %d", st)
	}
	if st, _, _ := e.Call(t, "DELETE", "/roles/"+roleID, owner.Token, nil); st != 409 {
		t.Fatalf("expected 409 deleting role in use by pending invite, got %d", st)
	}

	// Setelah undangan dibatalkan, custom role boleh dihapus (204).
	if st, _, _ := e.Call(t, "DELETE", "/invitations/"+inv["id"].(string), owner.Token, nil); st != 204 {
		t.Fatalf("revoke invite: %d", st)
	}
	if st, _, raw := e.Call(t, "DELETE", "/roles/"+roleID, owner.Token, nil); st != 204 {
		t.Fatalf("delete custom role: %d %s", st, raw)
	}
}
