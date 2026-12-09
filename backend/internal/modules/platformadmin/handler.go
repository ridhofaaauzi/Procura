package platformadmin

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/procura/procura/backend/internal/modules/subscription"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/httpx"
)

type Handler struct {
	svc    *Service
	tokens *auth.PlatformTokenIssuer
	log    *slog.Logger
}

func NewHandler(svc *Service, tokens *auth.PlatformTokenIssuer, log *slog.Logger) *Handler {
	return &Handler{svc: svc, tokens: tokens, log: log}
}

// Mount mendaftarkan route Platform Management di bawah /api/v1/admin/*.
// Seluruh route privat dilindungi oleh Authn khusus platform-admin (terpisah total dari JWT tenant).
func (h *Handler) Mount(r chi.Router) {
	r.Route("/admin", func(ar chi.Router) {
		ar.Post("/auth/login", h.login)

		ar.Group(func(pr chi.Router) {
			pr.Use(h.Authn)
			pr.Get("/me", h.me)
			pr.Get("/mfa", h.mfaStatus)
			pr.Post("/mfa/setup", h.mfaSetup)
			pr.Post("/mfa/enable", h.mfaEnable)
			pr.Post("/mfa/disable", h.mfaDisable)
			pr.Get("/overview", h.overview)
			pr.Get("/organizations", h.listOrganizations)
			pr.Patch("/organizations/{orgID}/status", h.updateOrgStatus)
			pr.Put("/organizations/{orgID}/subscription", h.updateOrgPlan)
			pr.Get("/invoices", h.listInvoices)
			pr.Post("/invoices/{invoiceID}/reconcile", h.reconcileInvoice)
			pr.Get("/webhooks", h.listWebhooks)
			pr.Get("/audit-logs", h.listAuditLogs)
		})
	})
}

func (h *Handler) Authn(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hdr := r.Header.Get("Authorization")
		if !strings.HasPrefix(hdr, "Bearer ") {
			httpx.Error(w, r, http.StatusUnauthorized, "unauthenticated", ErrUnauthenticated.Error())
			return
		}
		p, err := h.tokens.Parse(strings.TrimPrefix(hdr, "Bearer "))
		if err != nil || h.svc.Authenticate(r.Context(), p.AdminID) != nil {
			httpx.Error(w, r, http.StatusUnauthorized, "unauthenticated", ErrUnauthenticated.Error())
			return
		}
		next.ServeHTTP(w, r.WithContext(auth.WithPlatformPrincipal(r.Context(), p)))
	})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		MFACode  string `json:"mfa_code"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	sess, err := h.svc.LoginWithMFA(r.Context(), in.Email, in.Password, in.MFACode, meta(r))
	h.respond(w, r, http.StatusOK, sess, err)
}

func (h *Handler) mfaStatus(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PlatformPrincipalFrom(r.Context())
	st, err := h.svc.GetMFAStatus(r.Context(), p.AdminID)
	h.respond(w, r, http.StatusOK, st, err)
}

func (h *Handler) mfaSetup(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PlatformPrincipalFrom(r.Context())
	setup, err := h.svc.SetupMFA(r.Context(), p.AdminID)
	h.respond(w, r, http.StatusOK, setup, err)
}

func (h *Handler) mfaEnable(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PlatformPrincipalFrom(r.Context())
	var in struct {
		Code string `json:"code"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	res, err := h.svc.EnableMFA(r.Context(), p.AdminID, in.Code, meta(r))
	h.respond(w, r, http.StatusOK, res, err)
}

func (h *Handler) mfaDisable(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PlatformPrincipalFrom(r.Context())
	var in struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	err := h.svc.DisableMFA(r.Context(), p.AdminID, in.Password, in.Code, meta(r))
	h.respond(w, r, http.StatusOK, map[string]bool{"enabled": false}, err)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PlatformPrincipalFrom(r.Context())
	prof, err := h.svc.Me(r.Context(), p.AdminID)
	h.respond(w, r, http.StatusOK, prof, err)
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request) {
	ov, err := h.svc.Overview(r.Context())
	h.respond(w, r, http.StatusOK, ov, err)
}

func (h *Handler) listOrganizations(w http.ResponseWriter, r *http.Request) {
	limit, ok := httpx.ParseLimit(r.URL.Query().Get("limit"))
	if !ok {
		h.fail(w, r, ErrInvalidInput)
		return
	}
	f := OrgFilter{
		Query:  r.URL.Query().Get("q"),
		Plan:   r.URL.Query().Get("plan"),
		Status: r.URL.Query().Get("status"),
	}
	page, err := h.svc.ListOrganizations(r.Context(), f, limit, r.URL.Query().Get("cursor"))
	h.respond(w, r, http.StatusOK, page, err)
}

func (h *Handler) updateOrgStatus(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PlatformPrincipalFrom(r.Context())
	var in struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	org, err := h.svc.UpdateOrganizationStatus(r.Context(), p, chi.URLParam(r, "orgID"), in.Status, in.Reason, meta(r))
	h.respond(w, r, http.StatusOK, org, err)
}

func (h *Handler) updateOrgPlan(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PlatformPrincipalFrom(r.Context())
	var in UpdatePlanInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	org, err := h.svc.UpdateOrganizationPlan(r.Context(), p, chi.URLParam(r, "orgID"), in, meta(r))
	h.respond(w, r, http.StatusOK, org, err)
}

func (h *Handler) listInvoices(w http.ResponseWriter, r *http.Request) {
	limit, ok := httpx.ParseLimit(r.URL.Query().Get("limit"))
	if !ok {
		h.fail(w, r, ErrInvalidInput)
		return
	}
	page, err := h.svc.ListInvoices(r.Context(), r.URL.Query().Get("status"), limit, r.URL.Query().Get("cursor"))
	h.respond(w, r, http.StatusOK, page, err)
}

func (h *Handler) reconcileInvoice(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PlatformPrincipalFrom(r.Context())
	res, err := h.svc.ReconcileInvoice(r.Context(), p, chi.URLParam(r, "invoiceID"), meta(r))
	h.respond(w, r, http.StatusOK, res, err)
}

func (h *Handler) listWebhooks(w http.ResponseWriter, r *http.Request) {
	limit, ok := httpx.ParseLimit(r.URL.Query().Get("limit"))
	if !ok {
		h.fail(w, r, ErrInvalidInput)
		return
	}
	items, err := h.svc.ListWebhookEvents(r.Context(), limit)
	h.respond(w, r, http.StatusOK, map[string]any{"items": items}, err)
}

func (h *Handler) listAuditLogs(w http.ResponseWriter, r *http.Request) {
	limit, ok := httpx.ParseLimit(r.URL.Query().Get("limit"))
	if !ok {
		h.fail(w, r, ErrInvalidInput)
		return
	}
	items, err := h.svc.ListAuditLogs(r.Context(), limit)
	h.respond(w, r, http.StatusOK, map[string]any{"items": items}, err)
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, status, v)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if subscription.MapError(w, r, err) {
		return
	}
	switch {
	case errors.Is(err, ErrInvalidInput):
		httpx.Error(w, r, http.StatusUnprocessableEntity, "invalid_input", err.Error())
	case errors.Is(err, ErrInvalidCredentials), errors.Is(err, ErrUnauthenticated):
		httpx.Error(w, r, http.StatusUnauthorized, "unauthenticated", err.Error())
	case errors.Is(err, ErrMFARequired):
		httpx.Error(w, r, http.StatusUnauthorized, "mfa_required", err.Error())
	case errors.Is(err, ErrInvalidMFACode):
		httpx.Error(w, r, http.StatusUnauthorized, "invalid_mfa_code", err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, r, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrEmailTaken), errors.Is(err, ErrConflict):
		httpx.Error(w, r, http.StatusConflict, "conflict", err.Error())
	default:
		httpx.Internal(w, r, h.log, "platform_admin_error", err)
	}
}

func meta(r *http.Request) Meta {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return Meta{UserAgent: r.UserAgent(), IP: host}
}
