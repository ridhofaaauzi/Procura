package quotation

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

// Mount: baca = quotation.read, perubahan = quotation.manage.
func (h *Handler) Mount(r chi.Router, authn func(http.Handler) http.Handler, require func(code string) func(http.Handler) http.Handler) {
	r.Group(func(g chi.Router) {
		g.Use(authn)
		read, manage := require("quotation.read"), require("quotation.manage")
		g.With(read).Get("/quotations", h.list)
		g.With(read).Get("/quotations/{id}", h.get)
		g.With(read).Get("/purchase-requests/{id}/quotations", h.listForPR)
		g.With(manage).Post("/purchase-requests/{id}/quotations", h.create)
		g.With(manage).Patch("/quotations/{id}", h.update)
		g.With(manage).Post("/quotations/{id}/select", h.selectQ)
		g.With(manage).Post("/quotations/{id}/unselect", h.unselect)
		g.With(manage).Post("/quotations/{id}/withdraw", h.withdraw)
	})
}

func (h *Handler) filter(r *http.Request) (Filter, error) {
	qv := r.URL.Query()
	f := Filter{VendorID: qv.Get("vendor_id"), Status: qv.Get("status"), PRID: qv.Get("purchase_request_id"), Cursor: qv.Get("cursor")}
	if v := qv.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return f, ErrInvalidInput
		}
		f.Limit = n
	}
	if v := qv.Get("revision_no"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return f, ErrInvalidInput
		}
		f.RevisionNo = &n
	}
	return f, nil
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	f, err := h.filter(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	page, err := h.svc.List(r.Context(), p.OrgID, f)
	h.respond(w, r, http.StatusOK, page, err)
}

func (h *Handler) listForPR(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	f, err := h.filter(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	f.PRID = chi.URLParam(r, "id")
	if err := h.svc.PRExists(r.Context(), p.OrgID, f.PRID); err != nil {
		h.fail(w, r, err)
		return
	}
	page, err := h.svc.List(r.Context(), p.OrgID, f)
	h.respond(w, r, http.StatusOK, page, err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	d, err := h.svc.Get(r.Context(), p.OrgID, chi.URLParam(r, "id"))
	h.respond(w, r, http.StatusOK, d, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in CreateInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	d, err := h.svc.Create(r.Context(), p, chi.URLParam(r, "id"), in)
	h.respond(w, r, http.StatusCreated, d, err)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in UpdateInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	d, err := h.svc.Update(r.Context(), p, chi.URLParam(r, "id"), in)
	h.respond(w, r, http.StatusOK, d, err)
}

func (h *Handler) selectQ(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength != 0 && !httpx.Decode(w, r, &in) {
		return
	}
	d, err := h.svc.Select(r.Context(), p, chi.URLParam(r, "id"), in.Reason)
	h.respond(w, r, http.StatusOK, d, err)
}

func (h *Handler) unselect(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	d, err := h.svc.Unselect(r.Context(), p, chi.URLParam(r, "id"))
	h.respond(w, r, http.StatusOK, d, err)
}

func (h *Handler) withdraw(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	d, err := h.svc.Withdraw(r.Context(), p, chi.URLParam(r, "id"))
	h.respond(w, r, http.StatusOK, d, err)
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, status, v)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, r, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrInvalidInput):
		httpx.Error(w, r, http.StatusUnprocessableEntity, "invalid_input", err.Error())
	case errors.Is(err, ErrInvalidState):
		httpx.Error(w, r, http.StatusConflict, "invalid_state", err.Error())
	case errors.Is(err, ErrConflict):
		httpx.Error(w, r, http.StatusConflict, "conflict", err.Error())
	default:
		h.log.Error("quotation_error", "error", err, "request_id", w.Header().Get("X-Request-ID"))
		httpx.Error(w, r, http.StatusInternalServerError, "internal_error", "terjadi kesalahan pada server")
	}
}
