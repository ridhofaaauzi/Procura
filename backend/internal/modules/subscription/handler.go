package subscription

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/httpx"
)

type Handler struct {
	svc *Service
	log *slog.Logger
}

func NewHandler(svc *Service, log *slog.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

// Mount mendaftarkan endpoint billing pada router /api/v1.
// Melihat daftar paket publik cukup Bearer; melihat & mengelola langganan mensyaratkan org.manage (OQ-03).
func (h *Handler) Mount(r chi.Router, authn func(http.Handler) http.Handler, require func(code string) func(http.Handler) http.Handler) {
	r.Group(func(g chi.Router) {
		g.Use(authn)
		g.Get("/billing/plans", h.listPlans)

		manage := require("org.manage")
		g.With(manage).Get("/billing/subscription", h.getSubscription)
		g.With(manage).Post("/billing/checkout", h.checkout)
		g.With(manage).Post("/billing/cancel", h.cancel)
		g.With(manage).Get("/billing/invoices", h.listInvoices)
	})
}

func (h *Handler) listPlans(w http.ResponseWriter, r *http.Request) {
	plans, err := h.svc.ListPlans(r.Context())
	h.respond(w, r, http.StatusOK, map[string]any{"plans": plans}, err)
}

func (h *Handler) getSubscription(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	sub, err := h.svc.Get(r.Context(), p.OrgID)
	h.respond(w, r, http.StatusOK, sub, err)
}

func (h *Handler) checkout(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in struct {
		PlanCode string `json:"plan_code"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	sub, err := h.svc.ChangePlan(r.Context(), p, in.PlanCode)
	h.respond(w, r, http.StatusOK, sub, err)
}

func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	sub, err := h.svc.Cancel(r.Context(), p)
	h.respond(w, r, http.StatusOK, sub, err)
}

func (h *Handler) listInvoices(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	limit, ok := httpx.ParseLimit(r.URL.Query().Get("limit"))
	if !ok {
		h.fail(w, r, ErrInvalidInput)
		return
	}
	page, err := h.svc.ListInvoices(r.Context(), p.OrgID, limit, r.URL.Query().Get("cursor"))
	h.respond(w, r, http.StatusOK, page, err)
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
		httpx.Internal(w, r, h.log, "subscription_error", err)
	}
}

// MapError memetakan error domain subscription ke respons HTTP terstandar.
// Dipakai juga oleh modul lain (identity, access, approval) yang memanggil penegakan paket/kuota.
func MapError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case errors.Is(err, ErrFeatureUnavailable):
		httpx.Error(w, r, http.StatusForbidden, "plan_feature_unavailable", err.Error())
	case errors.Is(err, ErrMemberQuotaExceeded):
		httpx.Error(w, r, http.StatusConflict, "plan_limit_exceeded", err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, r, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrInvalidState):
		httpx.Error(w, r, http.StatusConflict, "invalid_state", err.Error())
	case errors.Is(err, ErrInvalidInput):
		httpx.Error(w, r, http.StatusUnprocessableEntity, "invalid_input", err.Error())
	default:
		return false
	}
	return true
}
