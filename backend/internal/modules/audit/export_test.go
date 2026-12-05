package audit_test

import (
	"strings"
	"testing"

	"github.com/procura/procura/backend/internal/testutil"
)

func TestExportAuditLogs(t *testing.T) {
	e := testutil.New(t, "../../../migrations")
	owner := e.Register(t, "PT Audit Export")
	req := e.Invite(t, owner, "requester")
	foreign := e.Register(t, "PT Asing Audit")

	// Owner membuat departemen agar ada baris audit log.
	st, _, raw := e.Call(t, "POST", "/departments", owner.Token, map[string]string{"code": "AUD", "name": "Audit Dept"})
	if st != 201 {
		t.Fatalf("create dept: %d %s", st, raw)
	}

	// Owner (punya audit.read) dapat mengekspor CSV.
	st, hdr, csvBytes := e.GetRaw(t, "/audit-logs/export.csv?entity_type=department", owner.Token)
	if st != 200 || !strings.Contains(hdr.Get("Content-Type"), "text/csv") {
		t.Fatalf("export audit csv: %d %s", st, hdr.Get("Content-Type"))
	}
	rows := testutil.ParseCSV(t, csvBytes)
	if len(rows) < 2 {
		t.Fatalf("expected at least header + 1 row, got %d", len(rows))
	}

	// Requester (tanpa audit.read) ditolak 403.
	if st, _, _ := e.GetRaw(t, "/audit-logs/export.csv", req.Token); st != 403 {
		t.Fatalf("expected 403 for requester, got %d", st)
	}

	// Isolasi tenant: organisasi lain tidak melihat log departemen milik PT Audit Export.
	_, _, fBytes := e.GetRaw(t, "/audit-logs/export.csv?entity_type=department", foreign.Token)
	if len(testutil.ParseCSV(t, fBytes)) != 1 {
		t.Fatalf("tenant isolation violated on audit export")
	}
}
