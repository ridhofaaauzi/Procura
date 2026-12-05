package subscription

import (
	"errors"
	"io"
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
	// Webhook payment gateway: publik (tanpa Bearer), wajib verifikasi signature HMAC/SHA-512.
	r.Post("/webhooks/billing/{provider}", h.webhook)

	r.Group(func(g chi.Router) {
		g.Use(authn)
		g.Get("/billing/plans", h.listPlans)
		g.Get("/billing/entitlements", h.getEntitlements)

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

func (h *Handler) getEntitlements(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	ent, err := h.svc.GetEntitlements(r.Context(), p.OrgID)
	h.respond(w, r, http.StatusOK, ent, err)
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
	res, err := h.svc.Checkout(r.Context(), p, in.PlanCode)
	h.respond(w, r, http.StatusOK, res, err)
}

func (h *Handler) webhook(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "body webhook tidak dapat dibaca")
		return
	}
	res, err := h.svc.HandleWebhook(r.Context(), provider, raw)
	if err != nil && (errors.Is(err, ErrInvalidSignature) || errors.Is(err, ErrAmountMismatch) || errors.Is(err, ErrCurrencyMismatch) || errors.Is(err, ErrUnknownProvider)) {
		h.log.Warn("billing_webhook_rejected",
			"provider", provider,
			"reason", err.Error(),
			"request_id", w.Header().Get("X-Request-ID"),
		)
	}
	h.respond(w, r, http.StatusOK, res, err)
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
	case errors.Is(err, ErrInvalidSignature):
		httpx.Error(w, r, http.StatusUnauthorized, "invalid_signature", err.Error())
	case errors.Is(err, ErrUnknownProvider):
		httpx.Error(w, r, http.StatusNotFound, "unknown_provider", err.Error())
	case errors.Is(err, ErrAmountMismatch):
		httpx.Error(w, r, http.StatusUnprocessableEntity, "amount_mismatch", err.Error())
	case errors.Is(err, ErrCurrencyMismatch):
		httpx.Error(w, r, http.StatusUnprocessableEntity, "currency_mismatch", err.Error())
	case errors.Is(err, ErrBillingUnavailable):
		httpx.Error(w, r, http.StatusServiceUnavailable, "billing_unavailable", err.Error())
	case errors.Is(err, ErrGatewayUnavailable):
		httpx.Error(w, r, http.StatusBadGateway, "payment_gateway_error", err.Error())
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
