package budget

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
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

// Service dibuka agar modul PR/PO dapat memanggil Reserve/ReleaseAll dalam transaksinya.
func (h *Handler) Service() *Service { return h.svc }

// Mount: read = budget.read, perubahan = budget.manage. Reservation tidak punya endpoint HTTP.
func (h *Handler) Mount(r chi.Router, authn func(http.Handler) http.Handler, require func(code string) func(http.Handler) http.Handler) {
	r.Group(func(pr chi.Router) {
		pr.Use(authn)
		pr.With(require("budget.read")).Get("/budgets", h.list)
		pr.With(require("budget.read")).Get("/budgets/{id}", h.get)
		pr.With(require("budget.read")).Get("/budgets/{id}/transactions", h.transactions)
		pr.With(require("budget.read")).Get("/budgets/{id}/transactions/export.csv", h.exportTransactions)
		pr.With(require("budget.manage")).Post("/budgets", h.create)
		pr.With(require("budget.manage")).Patch("/budgets/{id}", h.update)
	})
}

func limitParam(r *http.Request) (int, error) {
	n, ok := httpx.ParseLimit(r.URL.Query().Get("limit"))
	if !ok {
		return 0, ErrInvalidInput
	}
	return n, nil
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	qv := r.URL.Query()
	f := Filter{DepartmentID: qv.Get("department_id"), Cursor: qv.Get("cursor")}
	var err error
	if f.Limit, err = limitParam(r); err != nil {
		h.fail(w, r, err)
		return
	}
	if v := qv.Get("fiscal_year"); v != "" {
		y, err := strconv.Atoi(v)
		if err != nil {
			h.fail(w, r, ErrInvalidInput)
			return
		}
		f.FiscalYear = &y
	}
	page, err := h.svc.List(r.Context(), p.OrgID, f)
	h.respond(w, r, http.StatusOK, page, err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	b, err := h.svc.Get(r.Context(), p.OrgID, chi.URLParam(r, "id"))
	h.respond(w, r, http.StatusOK, b, err)
}

func (h *Handler) transactions(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	limit, err := limitParam(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	page, err := h.svc.Transactions(r.Context(), p.OrgID, chi.URLParam(r, "id"), limit, r.URL.Query().Get("cursor"))
	h.respond(w, r, http.StatusOK, page, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in CreateInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	b, err := h.svc.Create(r.Context(), p, in)
	h.respond(w, r, http.StatusCreated, b, err)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in UpdateInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	b, err := h.svc.Update(r.Context(), p, chi.URLParam(r, "id"), in)
	h.respond(w, r, http.StatusOK, b, err)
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
	case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrBelowCommitments):
		httpx.Error(w, r, http.StatusUnprocessableEntity, "invalid_input", err.Error())
	case errors.Is(err, ErrConflict):
		httpx.Error(w, r, http.StatusConflict, "conflict", err.Error())
	default:
		httpx.Internal(w, r, h.log, "budget_error", err)
	}
}

// exportTransactions: unduhan CSV seluruh ledger satu budget (budget.read). Dicatat di audit trail.
func (h *Handler) exportTransactions(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	id := chi.URLParam(r, "id")
	items, err := h.svc.ExportTransactions(r.Context(), p.OrgID, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.svc.RecordExport(r.Context(), p, id, len(items)); err != nil {
		h.fail(w, r, err)
		return
	}
	short := id
	if len(short) > 8 {
		short = short[:8]
	}
	httpx.WriteCSV(w, "budget-"+short+"-ledger-"+time.Now().UTC().Format("2006-01-02")+".csv", CSVHeader(), CSVRows(items))
}
