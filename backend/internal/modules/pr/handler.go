package pr

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/procura/procura/backend/internal/modules/approval"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/httpx"
)

type Handler struct {
	svc *Service
	log *slog.Logger
}

func NewHandler(svc *Service, log *slog.Logger) *Handler { return &Handler{svc: svc, log: log} }

// Mount: baca = pr.read atau pr.read_all (cakupan data ditentukan service); perubahan = pr.create
// dan hanya pemohon yang boleh mengubah PR-nya.
func (h *Handler) Mount(r chi.Router, authn func(http.Handler) http.Handler, require func(code string) func(http.Handler) http.Handler,
	requireAny func(codes ...string) func(http.Handler) http.Handler) {
	r.Group(func(pr chi.Router) {
		pr.Use(authn)
		read := requireAny("pr.read", "pr.read_all", "pr.approve")
		pr.With(read).Get("/purchase-requests", h.list)
		pr.With(read).Get("/purchase-requests/export.csv", h.export) // statis: didahulukan chi atas /{id}
		pr.With(read).Get("/purchase-requests/{id}", h.get)
		pr.With(read).Get("/purchase-requests/{id}/revisions/{no}", h.revision)
		pr.With(read).Get("/purchase-requests/{id}/timeline", h.timeline)
		pr.With(read).Get("/purchase-requests/{id}/approvals", h.approvals)
		write := require("pr.create")
		pr.With(write).Post("/purchase-requests", h.create)
		pr.With(write).Patch("/purchase-requests/{id}", h.update)
		pr.With(write).Put("/purchase-requests/{id}/items", h.replaceItems)
		pr.With(write).Post("/purchase-requests/{id}/submit", h.submit)
		pr.With(write).Post("/purchase-requests/{id}/cancel", h.cancel)
		pr.With(write).Post("/purchase-requests/{id}/revise", h.revise)
	})
}

func (h *Handler) filterFrom(r *http.Request) (Filter, error) {
	qv := r.URL.Query()
	f := Filter{Status: qv.Get("status"), DepartmentID: qv.Get("department_id"), Q: qv.Get("q"), Cursor: qv.Get("cursor")}
	if v := qv.Get("mine"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return f, ErrInvalidInput
		}
		f.Mine = b
	}
	limit, ok := httpx.ParseLimit(qv.Get("limit"))
	if !ok {
		return f, ErrInvalidInput
	}
	f.Limit = limit
	return f, nil
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	f, err := h.filterFrom(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	page, err := h.svc.List(r.Context(), p, f)
	h.respond(w, r, http.StatusOK, page, err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	d, err := h.svc.Get(r.Context(), p, chi.URLParam(r, "id"))
	h.respond(w, r, http.StatusOK, d, err)
}

func (h *Handler) revision(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	no, err := strconv.Atoi(chi.URLParam(r, "no"))
	if err != nil || no < 1 {
		h.fail(w, r, ErrNotFound)
		return
	}
	rev, err := h.svc.GetRevision(r.Context(), p, chi.URLParam(r, "id"), no)
	h.respond(w, r, http.StatusOK, rev, err)
}

func (h *Handler) timeline(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	ev, err := h.svc.Timeline(r.Context(), p, chi.URLParam(r, "id"))
	h.respond(w, r, http.StatusOK, map[string]any{"events": ev}, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in CreateInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	d, err := h.svc.Create(r.Context(), p, in)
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

func (h *Handler) replaceItems(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in struct {
		Items []ItemInput `json:"items"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	d, err := h.svc.ReplaceItems(r.Context(), p, chi.URLParam(r, "id"), in.Items)
	h.respond(w, r, http.StatusOK, d, err)
}

func (h *Handler) submit(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	d, err := h.svc.Submit(r.Context(), p, chi.URLParam(r, "id"))
	h.respond(w, r, http.StatusOK, d, err)
}

func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	var in struct {
		Reason string `json:"reason"`
	}
	// body opsional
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
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, r, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrForbidden):
		httpx.Error(w, r, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, ErrInvalidInput):
		httpx.Error(w, r, http.StatusUnprocessableEntity, "invalid_input", err.Error())
	case errors.Is(err, ErrInvalidState):
		httpx.Error(w, r, http.StatusConflict, "invalid_state", err.Error())
	case errors.Is(err, ErrHasIssuedPO):
		httpx.Error(w, r, http.StatusConflict, "po_issued", err.Error())
	case approval.MapError(w, r, err): // submit/cancel memanggil mesin approval
	default:
		httpx.Internal(w, r, h.log, "pr_error", err)
	}
}

func (h *Handler) approvals(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	v, err := h.svc.Approvals(r.Context(), p, chi.URLParam(r, "id"))
	h.respond(w, r, http.StatusOK, map[string]any{"cycles": v}, err)
}

func (h *Handler) revise(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	d, err := h.svc.Revise(r.Context(), p, chi.URLParam(r, "id"))
	h.respond(w, r, http.StatusOK, d, err)
}

// export: unduhan CSV dengan filter dan hak baca yang sama seperti daftar (pr.read vs pr.read_all). Dicatat di audit trail.
func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	f, err := h.filterFrom(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	items, err := h.svc.Export(r.Context(), p, f)
	if errors.Is(err, httpx.ErrTooManyRows) {
		httpx.Error(w, r, http.StatusUnprocessableEntity, "export_too_large", err.Error())
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.svc.RecordExport(r.Context(), p, f, len(items)); err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteCSV(w, "purchase-requests-"+time.Now().UTC().Format("2006-01-02")+".csv", CSVHeader(), CSVRows(items))
}
