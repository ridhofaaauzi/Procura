package identity

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/httpx"
)

// Authorizer dipenuhi modul access: penegakan permission dan guard eskalasi role.
type Authorizer interface {
	Require(code string) func(http.Handler) http.Handler
	CanAssignRole(r *http.Request, p auth.Principal, roleCode string) error
}

type Handler struct {
	svc    *Service
	tokens *auth.TokenIssuer
	log    *slog.Logger
	authz  Authorizer
}

func NewHandler(svc *Service, tokens *auth.TokenIssuer, log *slog.Logger, authz Authorizer) *Handler {
	return &Handler{svc: svc, tokens: tokens, log: log, authz: authz}
}

// Mount mendaftarkan route Identity pada router /api/v1.
func (h *Handler) Mount(r chi.Router) {
	r.Post("/auth/register", h.register)
	r.Post("/auth/login", h.login)
	r.Post("/auth/refresh", h.refresh)
	r.Post("/auth/logout", h.logout)
	r.Post("/auth/switch-org", h.switchOrg)
	r.Post("/invitations/accept", h.acceptInvitation)

	r.Group(func(pr chi.Router) {
		pr.Use(h.Authn)
		pr.Get("/me", h.me)
		pr.With(h.authz.Require("member.invite")).Post("/invitations", h.createInvitation)
	})
}

// Authn: autentikasi bearer token + validasi user/membership/organisasi di database (NFR-01, NFR-02).
func (h *Handler) Authn(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := h.bearerPrincipal(r)
		if !ok || h.svc.Authenticate(r.Context(), p) != nil {
			httpx.Error(w, r, http.StatusUnauthorized, "unauthenticated", ErrUnauthenticated.Error())
			return
		}
		next.ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), p)))
	})
}

func (h *Handler) bearerPrincipal(r *http.Request) (auth.Principal, bool) {
	hdr := r.Header.Get("Authorization")
	if !strings.HasPrefix(hdr, "Bearer ") {
		return auth.Principal{}, false
	}
	p, err := h.tokens.Parse(strings.TrimPrefix(hdr, "Bearer "))
	return p, err == nil
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email            string `json:"email"`
		Password         string `json:"password"`
		FullName         string `json:"full_name"`
		OrganizationName string `json:"organization_name"`
	}
	if !decode(w, r, &in) {
		return
	}
	sess, err := h.svc.Register(r.Context(), RegisterInput{in.Email, in.Password, in.FullName, in.OrganizationName}, meta(r))
	h.respond(w, r, http.StatusCreated, sess, err)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email          string `json:"email"`
		Password       string `json:"password"`
		OrganizationID string `json:"organization_id"`
	}
	if !decode(w, r, &in) {
		return
	}
	sess, err := h.svc.Login(r.Context(), in.Email, in.Password, in.OrganizationID, meta(r))
	h.respond(w, r, http.StatusOK, sess, err)
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RefreshToken string `json:"refresh_token"`
	}
	if !decode(w, r, &in) {
		return
	}
	sess, err := h.svc.Refresh(r.Context(), in.RefreshToken, meta(r))
	h.respond(w, r, http.StatusOK, sess, err)
}

func (h *Handler) switchOrg(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RefreshToken   string `json:"refresh_token"`
		OrganizationID string `json:"organization_id"`
	}
	if !decode(w, r, &in) {
		return
	}
	sess, err := h.svc.SwitchOrg(r.Context(), in.RefreshToken, in.OrganizationID, meta(r))
	h.respond(w, r, http.StatusOK, sess, err)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RefreshToken string `json:"refresh_token"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.Logout(r.Context(), in.RefreshToken); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	prof, err := h.svc.Me(r.Context(), p)
	h.respond(w, r, http.StatusOK, prof, err)
}

func (h *Handler) createInvitation(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := h.authz.CanAssignRole(r, p, in.Role); err != nil {
		httpx.Error(w, r, http.StatusForbidden, "forbidden", "tidak boleh mengundang dengan role tersebut")
		return
	}
	inv, err := h.svc.CreateInvitation(r.Context(), p, in.Email, in.Role)
	h.respond(w, r, http.StatusCreated, inv, err)
}

func (h *Handler) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
		FullName string `json:"full_name"`
	}
	if !decode(w, r, &in) {
		return
	}
	ai := AcceptInput{Token: in.Token, Password: in.Password, FullName: in.FullName}
	if p, ok := h.bearerPrincipal(r); ok {
		ai.CallerUserID = p.UserID
	}
	sess, err := h.svc.AcceptInvitation(r.Context(), ai, meta(r))
	h.respond(w, r, http.StatusOK, sess, err)
}

// ---------- helpers ----------

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, okStatus int, v any, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, okStatus, v)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	status, code := http.StatusInternalServerError, "internal_error"
	switch {
	case errors.Is(err, ErrInvalidInput):
		status, code = http.StatusUnprocessableEntity, "invalid_input"
	case errors.Is(err, ErrEmailTaken), errors.Is(err, ErrConflict):
		status, code = http.StatusConflict, "conflict"
	case errors.Is(err, ErrInvalidCredentials), errors.Is(err, ErrInvalidToken), errors.Is(err, ErrUnauthenticated):
		status, code = http.StatusUnauthorized, "unauthenticated"
	case errors.Is(err, ErrForbidden):
		status, code = http.StatusForbidden, "forbidden"
	case errors.Is(err, ErrEmailNotConfigured):
		status, code = http.StatusServiceUnavailable, "email_not_configured"
	case errors.Is(err, ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	}
	if status == http.StatusInternalServerError {
		h.log.Error("identity_error", "error", err, "request_id", w.Header().Get("X-Request-ID"))
		httpx.Error(w, r, status, code, "terjadi kesalahan pada server")
		return
	}
	httpx.Error(w, r, status, code, err.Error())
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		httpx.Error(w, r, http.StatusBadRequest, "bad_request", "body JSON tidak valid")
		return false
	}
	return true
}

func meta(r *http.Request) Meta {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = ""
	}
	return Meta{UserAgent: r.UserAgent(), IP: host}
}
