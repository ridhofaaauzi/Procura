package po

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/httpx"
)

type Handler struct {
	svc *Service
	log *slog.Logger
}

func NewHandler(svc *Service, log *slog.Logger) *Handler { return &Handler{svc: svc, log: log} }

// Mount: baca = po.read, perubahan = po.manage.
func (h *Handler) Mount(r chi.Router, authn func(http.Handler) http.Handler, require func(code string) func(http.Handler) http.Handler) {
	r.Group(func(g chi.Router) {
		g.Use(authn)
		read, manage := require("po.read"), require("po.manage")
		g.With(read).Get("/purchase-orders", h.list)
		g.With(read).Get("/purchase-orders/export.csv", h.export)
		g.With(read).Get("/purchase-orders/{id}", h.get)
		g.With(read).Get("/purchase-requests/{id}/purchase-orders", h.listForPR)
		g.With(read).Get("/purchase-requests/{id}/order-status", h.orderStatus)
		g.With(manage).Post("/purchase-requests/{id}/purchase-orders", h.create)
		g.With(manage).Patch("/purchase-orders/{id}", h.update)
		g.With(manage).Post("/purchase-orders/{id}/issue", h.issue)
		g.With(manage).Post("/purchase-orders/{id}/cancel", h.cancel)
	})
}

func (h *Handler) filter(r *http.Request) (Filter, error) {
	qv := r.URL.Query()
	f := Filter{VendorID: qv.Get("vendor_id"), Status: qv.Get("status"), PRID: qv.Get("purchase_request_id"), Q: qv.Get("q"), Cursor: qv.Get("cursor")}
	limit, ok := httpx.ParseLimit(qv.Get("limit"))
	if !ok {
		return f, ErrInvalidInput
	}
	f.Limit = limit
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

func (h *Handler) orderStatus(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	v, err := h.svc.OrderStatus(r.Context(), p.OrgID, chi.URLParam(r, "id"))
	h.respond(w, r, http.StatusOK, v, err)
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

func (h *Handler) issue(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	d, err := h.svc.Issue(r.Context(), p, chi.URLParam(r, "id"))
	h.respond(w, r, http.StatusOK, d, err)
}

func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength != 0 && !httpx.Decode(w, r, &in) {
		return
	}
	d, err := h.svc.Cancel(r.Context(), p, chi.URLParam(r, "id"), in.Reason)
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
	case errors.Is(err, httpx.ErrTooManyRows):
		httpx.Error(w, r, http.StatusUnprocessableEntity, "export_too_large", err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, r, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrInvalidInput):
		httpx.Error(w, r, http.StatusUnprocessableEntity, "invalid_input", err.Error())
	case errors.Is(err, ErrInvalidState):
		httpx.Error(w, r, http.StatusConflict, "invalid_state", err.Error())
	case errors.Is(err, ErrQuantity):
		httpx.Error(w, r, http.StatusConflict, "quantity_exceeded", err.Error())
	case errors.Is(err, ErrBudget):
		httpx.Error(w, r, http.StatusConflict, "budget_unavailable", err.Error())
	default:
		httpx.Internal(w, r, h.log, "po_error", err)
	}
}

// export: unduhan CSV dengan filter yang sama seperti daftar PO (po.read). Dicatat di audit trail.
func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	f, err := h.filter(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	items, err := h.svc.Export(r.Context(), p.OrgID, f)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.svc.RecordExport(r.Context(), p, f, len(items)); err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteCSV(w, "purchase-orders-"+time.Now().UTC().Format("2006-01-02")+".csv", CSVHeader(), CSVRows(items))
}
