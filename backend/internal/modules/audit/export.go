package audit

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/httpx"
)

// Export mengumpulkan seluruh audit log yang cocok dengan filter memakai List yang sama.
// Lebih dari httpx.MaxExportRows mengembalikan httpx.ErrTooManyRows.
func (s *Service) Export(ctx context.Context, orgID string, f Filter) ([]Log, error) {
	f.Limit = 100
	return httpx.CollectAll(func(cursor string) ([]Log, string, error) {
		f.Cursor = cursor
		page, err := s.List(ctx, orgID, f)
		if err != nil {
			return nil, "", err
		}
		return page.Items, page.NextCursor, nil
	})
}

func (s *Service) RecordExport(ctx context.Context, p auth.Principal, f Filter, rows int) error {
	return Record(ctx, s.db, Entry{
		OrgID:             p.OrgID,
		ActorUserID:       p.UserID,
		ActorMembershipID: p.MembershipID,
		Action:            "audit.export",
		EntityType:        "audit_log",
		Metadata: map[string]any{
			"rows":        rows,
			"action":      f.Action,
			"entity_type": f.EntityType,
			"entity_id":   f.EntityID,
		},
	})
}

func CSVHeader() []string {
	return []string{"Waktu (UTC)", "Aksi", "Entitas", "ID Entitas", "Aktor", "IP", "Request ID", "Metadata"}
}

func CSVRows(items []Log) [][]string {
	rows := make([][]string, 0, len(items))
	for _, l := range items {
		meta := ""
		if len(l.Metadata) > 0 {
			if b, err := json.Marshal(l.Metadata); err == nil {
				meta = string(b)
			}
		}
		rows = append(rows, []string{
			l.CreatedAt.UTC().Format(time.RFC3339),
			httpx.CSVSafe(l.Action),
			httpx.CSVSafe(l.EntityType),
			httpx.CSVSafe(derefStr(l.EntityID)),
			httpx.CSVSafe(derefStr(l.ActorName)),
			httpx.CSVSafe(derefStr(l.IP)),
			httpx.CSVSafe(derefStr(l.RequestID)),
			httpx.CSVSafe(meta),
		})
	}
	return rows
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	f, ok := h.parseFilter(w, r)
	if !ok {
		return
	}
	items, err := h.svc.Export(r.Context(), p.OrgID, f)
	if errors.Is(err, httpx.ErrTooManyRows) {
		httpx.Error(w, r, http.StatusUnprocessableEntity, "export_too_large", err.Error())
		return
	}
	if errors.Is(err, ErrInvalidInput) {
		httpx.Error(w, r, http.StatusUnprocessableEntity, "invalid_input", err.Error())
		return
	}
	if err != nil {
		h.log.Error("audit_export_error", "error", err, "request_id", w.Header().Get("X-Request-ID"))
		httpx.Error(w, r, http.StatusInternalServerError, "internal_error", "terjadi kesalahan pada server")
		return
	}
	if err := h.svc.RecordExport(r.Context(), p, f, len(items)); err != nil {
		h.log.Error("audit_export_record_error", "error", err, "request_id", w.Header().Get("X-Request-ID"))
		httpx.Error(w, r, http.StatusInternalServerError, "internal_error", "terjadi kesalahan pada server")
		return
	}
	httpx.WriteCSV(w, "audit-logs-"+time.Now().UTC().Format("2006-01-02")+".csv", CSVHeader(), CSVRows(items))
}
