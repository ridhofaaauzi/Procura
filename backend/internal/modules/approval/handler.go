package approval

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/procura/procura/backend/internal/modules/subscription"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/httpx"
)

type Handler struct {
	svc *Service
	log *slog.Logger
}

func NewHandler(svc *Service, log *slog.Logger) *Handler { return &Handler{svc: svc, log: log} }

// Mount: konfigurasi workflow = workflow.manage; inbox dan keputusan = pr.approve.
func (h *Handler) Mount(r chi.Router, authn func(http.Handler) http.Handler, require func(code string) func(http.Handler) http.Handler) {
	r.Group(func(g chi.Router) {
		g.Use(authn)
		manage := require("workflow.manage")
		g.With(manage).Get("/workflows", h.list)
		g.With(manage).Put("/workflows/default", h.saveDefault)
		g.With(manage).Put("/workflows/departments/{departmentID}", h.saveDepartment)
		g.With(manage).Delete("/workflows/departments/{departmentID}", h.deleteDepartment)

		approve := require("pr.approve")
		g.With(approve).Get("/approvals/inbox", h.inbox)
		g.With(approve).Get("/approvals/inbox/count", h.inboxCount)
		g.With(approve).Post("/purchase-requests/{id}/approve", h.approve)
		g.With(approve).Post("/purchase-requests/{id}/reject", h.reject)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	v, err := h.svc.List(r.Context(), p.OrgID)
	h.respond(w, r, http.StatusOK, map[string]any{"workflows": v}, err)
}

func (h *Handler) saveDefault(w http.ResponseWriter, r *http.Request) { h.save(w, r, nil) }

func (h *Handler) saveDepartment(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "departmentID")
	h.save(w, r, &id)
}

func (h *Handler) save(w http.ResponseWriter, r *http.Request, dept *string) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in SaveInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	v, err := h.svc.Save(r.Context(), p, dept, in)
	h.respond(w, r, http.StatusOK, v, err)
}

func (h *Handler) deleteDepartment(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	if err := h.svc.DeleteOverride(r.Context(), p, chi.URLParam(r, "departmentID")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) inboxCount(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	count, err := h.svc.InboxCount(r.Context(), p)
	h.respond(w, r, http.StatusOK, map[string]int{"count": count}, err)
}

func (h *Handler) inbox(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	limit, ok := httpx.ParseLimit(r.URL.Query().Get("limit"))
	if !ok {
		h.fail(w, r, ErrInvalidInput)
		return
	}
	page, err := h.svc.Inbox(r.Context(), p, limit, r.URL.Query().Get("cursor"), r.URL.Query().Get("purchase_request_id"))
	h.respond(w, r, http.StatusOK, page, err)
}

type decisionBody struct {
	Comment string `json:"comment"`
	Reason  string `json:"reason"`
}

func (h *Handler) decisionBody(w http.ResponseWriter, r *http.Request) (decisionBody, bool) {
	var in decisionBody
	if r.ContentLength != 0 && !httpx.Decode(w, r, &in) {
		return in, false
	}
	return in, true
}

func (h *Handler) approve(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	in, ok := h.decisionBody(w, r)
	if !ok {
		return
	}
	c, err := h.svc.Approve(r.Context(), p, chi.URLParam(r, "id"), in.Comment)
	h.respond(w, r, http.StatusOK, c, err)
}

func (h *Handler) reject(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	in, ok := h.decisionBody(w, r)
	if !ok {
		return
	}
	reason := in.Reason
	if reason == "" {
		reason = in.Comment
	}
	c, err := h.svc.Reject(r.Context(), p, chi.URLParam(r, "id"), reason)
	h.respond(w, r, http.StatusOK, c, err)
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, status, v)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if !MapError(w, r, err) {
		httpx.Internal(w, r, h.log, "approval_error", err)
	}
}

// MapError menulis respons untuk error domain approval; false bila bukan error approval.
// Dipakai juga oleh modul PR karena submit/cancel memanggil mesin approval.
func MapError(w http.ResponseWriter, r *http.Request, err error) bool {
	if subscription.MapError(w, r, err) {
		return true
	}
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, r, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrInvalidState):
		httpx.Error(w, r, http.StatusConflict, "invalid_state", err.Error())
	case errors.Is(err, ErrBudget):
		httpx.Error(w, r, http.StatusConflict, "budget_unavailable", err.Error())
	case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrNoWorkflow), errors.Is(err, ErrNoApprover):
		httpx.Error(w, r, http.StatusUnprocessableEntity, "invalid_input", err.Error())
	default:
		return false
	}
	return true
}
