package notification

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/httpx"
)

type Handler struct {
	svc *Service
	log *slog.Logger
}

func NewHandler(svc *Service, log *slog.Logger) *Handler { return &Handler{svc: svc, log: log} }

// Mount: notifikasi milik sendiri hanya butuh autentikasi (cakupan = membership pemanggil pada organisasi aktif);
// pemantauan pengiriman = audit.read; coba ulang pengiriman = org.manage.
func (h *Handler) Mount(r chi.Router, authn func(http.Handler) http.Handler, require func(code string) func(http.Handler) http.Handler) {
	r.Group(func(g chi.Router) {
		g.Use(authn)
		g.Get("/notifications", h.list)
		g.Get("/notifications/unread-count", h.unreadCount)
		g.Post("/notifications/read-all", h.readAll)
		g.With(require("audit.read")).Get("/notifications/deliveries", h.deliveries)
		g.With(require("org.manage")).Post("/notifications/deliveries/{id}/retry", h.retry)
		g.With(require("audit.read")).Get("/notifications/outbound-emails", h.outbound)
		g.With(require("org.manage")).Post("/notifications/outbound-emails/{id}/retry", h.retryOutbound)
		g.Post("/notifications/{id}/read", h.read)
	})
}

func limitParam(r *http.Request) (int, error) {
	v := r.URL.Query().Get("limit")
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, ErrInvalidInput
	}
	return n, nil
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	limit, err := limitParam(r)
	unread := false
	if err == nil {
		if v := r.URL.Query().Get("unread"); v != "" {
			unread, err = strconv.ParseBool(v)
			if err != nil {
				err = ErrInvalidInput
			}
		}
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	page, err := h.svc.List(r.Context(), p, unread, limit, r.URL.Query().Get("cursor"))
	h.respond(w, r, page, err)
}

func (h *Handler) unreadCount(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	n, err := h.svc.UnreadCount(r.Context(), p)
	h.respond(w, r, map[string]int{"unread": n}, err)
}

func (h *Handler) read(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	n, err := h.svc.MarkRead(r.Context(), p, chi.URLParam(r, "id"))
	h.respond(w, r, n, err)
}

func (h *Handler) readAll(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	n, err := h.svc.MarkAllRead(r.Context(), p)
	h.respond(w, r, map[string]int64{"updated": n}, err)
}

func (h *Handler) deliveries(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	limit, err := limitParam(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	page, err := h.svc.Deliveries(r.Context(), p.OrgID, r.URL.Query().Get("status"), limit, r.URL.Query().Get("cursor"))
	h.respond(w, r, page, err)
}

func (h *Handler) retry(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	if err := h.svc.Retry(r.Context(), p, chi.URLParam(r, "id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, r, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrInvalidInput):
		httpx.Error(w, r, http.StatusUnprocessableEntity, "invalid_input", err.Error())
	case errors.Is(err, ErrInvalidState):
		httpx.Error(w, r, http.StatusConflict, "invalid_state", err.Error())
	default:
		h.log.Error("notification_error", "error", err, "request_id", w.Header().Get("X-Request-ID"))
		httpx.Error(w, r, http.StatusInternalServerError, "internal_error", "terjadi kesalahan pada server")
	}
}

func (h *Handler) outbound(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	limit, err := limitParam(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	page, err := h.svc.OutboundEmails(r.Context(), p.OrgID, r.URL.Query().Get("status"), limit, r.URL.Query().Get("cursor"))
	h.respond(w, r, page, err)
}

func (h *Handler) retryOutbound(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	if err := h.svc.RetryOutbound(r.Context(), p, chi.URLParam(r, "id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
