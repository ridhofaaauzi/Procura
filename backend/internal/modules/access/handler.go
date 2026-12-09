package access

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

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

// Require memastikan principal memiliki permission; harus dipasang setelah middleware Authn.
func (h *Handler) Require(code string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := auth.PrincipalFrom(r.Context())
			if !ok {
				httpx.Error(w, r, http.StatusUnauthorized, "unauthenticated", "autentikasi diperlukan")
				return
			}
			has, err := h.svc.Has(r.Context(), p, code)
			if err != nil {
				h.fail(w, r, err)
				return
			}
			if !has {
				httpx.Error(w, r, http.StatusForbidden, "forbidden", "tidak memiliki permission: "+code)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireAny lolos bila principal memiliki salah satu permission.
func (h *Handler) RequireAny(codes ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := auth.PrincipalFrom(r.Context())
			if !ok {
				httpx.Error(w, r, http.StatusUnauthorized, "unauthenticated", "autentikasi diperlukan")
				return
			}
			set, err := h.svc.Resolve(r.Context(), p.OrgID, p.MembershipID)
			if err != nil {
				h.fail(w, r, err)
				return
			}
			for _, c := range codes {
				if set[c] {
					next.ServeHTTP(w, r)
					return
				}
			}
			httpx.Error(w, r, http.StatusForbidden, "forbidden", "tidak memiliki permission: "+strings.Join(codes, " atau "))
		})
	}
}

// CanAssignRole dipakai modul identity saat membuat undangan.
func (h *Handler) CanAssignRole(r *http.Request, p auth.Principal, roleCode string) error {
	return h.svc.CanAssignRole(r.Context(), p, roleCode)
}

// Mount mendaftarkan route; authn adalah middleware autentikasi dari modul identity.
func (h *Handler) Mount(r chi.Router, authn func(http.Handler) http.Handler) {
	r.Group(func(pr chi.Router) {
		pr.Use(authn)
		pr.Get("/me/permissions", h.myPermissions)
		pr.With(h.Require("member.read")).Get("/permissions", h.listPermissions)
		pr.With(h.Require("member.read")).Get("/roles", h.listRoles)
		pr.With(h.Require("role.manage")).Post("/roles", h.createRole)
		pr.With(h.Require("role.manage")).Delete("/roles/{roleID}", h.deleteRole)
		pr.With(h.Require("role.manage")).Put("/roles/{roleID}/permissions", h.setRolePermissions)
		pr.With(h.Require("member.read")).Get("/members", h.listMembers)
		pr.With(h.Require("member.read")).Get("/members/{membershipID}/permissions", h.memberPermissions)
		pr.With(h.Require("member.manage")).Put("/members/{membershipID}/role", h.changeRole)
		pr.With(h.Require("member.manage")).Put("/members/{membershipID}/overrides/{permission}", h.setOverride)
		pr.With(h.Require("member.manage")).Delete("/members/{membershipID}/overrides/{permission}", h.removeOverride)
	})
}

func (h *Handler) myPermissions(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	set, err := h.svc.Resolve(r.Context(), p.OrgID, p.MembershipID)
	h.respond(w, r, map[string]any{"permissions": sortedKeys(set)}, err)
}

func (h *Handler) listPermissions(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.ListPermissions(r.Context())
	h.respond(w, r, v, err)
}

func (h *Handler) listRoles(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	v, err := h.svc.ListRoles(r.Context(), p.OrgID)
	h.respond(w, r, v, err)
}

func (h *Handler) createRole(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in CreateRoleInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	role, err := h.svc.CreateRole(r.Context(), p, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, role)
}

func (h *Handler) deleteRole(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	h.respondEmpty(w, r, h.svc.DeleteRole(r.Context(), p, chi.URLParam(r, "roleID")))
}

func (h *Handler) setRolePermissions(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in struct {
		Permissions []string `json:"permissions"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	err := h.svc.SetRolePermissions(r.Context(), p, chi.URLParam(r, "roleID"), in.Permissions)
	h.respondEmpty(w, r, err)
}

func (h *Handler) listMembers(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	v, err := h.svc.ListMembers(r.Context(), p.OrgID)
	h.respond(w, r, v, err)
}

func (h *Handler) memberPermissions(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	v, err := h.svc.MemberPermissions(r.Context(), p.OrgID, chi.URLParam(r, "membershipID"))
	h.respond(w, r, v, err)
}

func (h *Handler) changeRole(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in struct {
		Role string `json:"role"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	h.respondEmpty(w, r, h.svc.ChangeMemberRole(r.Context(), p, chi.URLParam(r, "membershipID"), in.Role))
}

func (h *Handler) setOverride(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in struct {
		Effect string `json:"effect"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	h.respondEmpty(w, r, h.svc.SetOverride(r.Context(), p, chi.URLParam(r, "membershipID"), chi.URLParam(r, "permission"), in.Effect))
}

func (h *Handler) removeOverride(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	h.respondEmpty(w, r, h.svc.RemoveOverride(r.Context(), p, chi.URLParam(r, "membershipID"), chi.URLParam(r, "permission")))
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

func (h *Handler) respondEmpty(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if subscription.MapError(w, r, err) {
		return
	}
	switch {
	case errors.Is(err, ErrForbidden):
		httpx.Error(w, r, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, r, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrInvalidInput):
		httpx.Error(w, r, http.StatusUnprocessableEntity, "invalid_input", err.Error())
	case errors.Is(err, ErrConflict):
		httpx.Error(w, r, http.StatusConflict, "conflict", err.Error())
	default:
		httpx.Internal(w, r, h.log, "access_error", err)
	}
}
