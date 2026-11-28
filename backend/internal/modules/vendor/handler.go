package vendor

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

// Mount: read = vendor.read, perubahan = vendor.manage.
func (h *Handler) Mount(r chi.Router, authn func(http.Handler) http.Handler, require func(code string) func(http.Handler) http.Handler) {
	r.Group(func(pr chi.Router) {
		pr.Use(authn)
		pr.With(require("vendor.read")).Get("/vendors", h.list)
		pr.With(require("vendor.read")).Get("/vendors/{id}", h.get)
		pr.With(require("vendor.manage")).Post("/vendors", h.create)
		pr.With(require("vendor.manage")).Patch("/vendors/{id}", h.update)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	qv := r.URL.Query()
	f := Filter{Status: qv.Get("status"), Q: qv.Get("q"), Cursor: qv.Get("cursor")}
	if v := qv.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			h.fail(w, r, ErrInvalidInput)
			return
		}
		f.Limit = n
	}
	page, err := h.svc.List(r.Context(), p.OrgID, f)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, page)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	v, err := h.svc.Get(r.Context(), p.OrgID, chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in CreateInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	v, err := h.svc.Create(r.Context(), p, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, v)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in UpdateInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	v, err := h.svc.Update(r.Context(), p, chi.URLParam(r, "id"), in)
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
	case errors.Is(err, ErrConflict):
		httpx.Error(w, r, http.StatusConflict, "conflict", err.Error())
	default:
		h.log.Error("vendor_error", "error", err, "request_id", w.Header().Get("X-Request-ID"))
		httpx.Error(w, r, http.StatusInternalServerError, "internal_error", "terjadi kesalahan pada server")
	}
}
