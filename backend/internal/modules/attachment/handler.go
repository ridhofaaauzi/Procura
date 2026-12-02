package attachment

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/httpx"
)

// maxMultipartBody memberi sedikit ruang (1 MiB) untuk header multipart di atas batas berkas 10 MiB.
const maxMultipartBody = MaxFileSize + (1 << 20)

type Handler struct {
	svc *Service
	log *slog.Logger
}

func NewHandler(svc *Service, log *slog.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

func (h *Handler) Mount(r chi.Router, authn func(http.Handler) http.Handler) {
	r.Group(func(g chi.Router) {
		g.Use(authn)
		g.Get("/purchase-requests/{id}/attachments", h.list(EntityPR))
		g.Post("/purchase-requests/{id}/attachments", h.upload(EntityPR))
		g.Get("/quotations/{id}/attachments", h.list(EntityQuotation))
		g.Post("/quotations/{id}/attachments", h.upload(EntityQuotation))
		g.Get("/purchase-orders/{id}/attachments", h.list(EntityPO))
		g.Post("/purchase-orders/{id}/attachments", h.upload(EntityPO))
		g.Get("/attachments/{id}/download", h.download)
		g.Delete("/attachments/{id}", h.delete)
	})
}

func (h *Handler) list(entityType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.PrincipalFrom(r.Context())
		items, err := h.svc.List(r.Context(), p, entityType, chi.URLParam(r, "id"))
		if err != nil {
			h.fail(w, r, err)
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func (h *Handler) upload(entityType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.PrincipalFrom(r.Context())
		r.Body = http.MaxBytesReader(w, r.Body, maxMultipartBody)
		if err := r.ParseMultipartForm(MaxFileSize); err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				h.fail(w, r, ErrFileTooLarge)
				return
			}
			httpx.Error(w, r, http.StatusBadRequest, "invalid_multipart", "permintaan upload tidak valid")
			return
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			httpx.Error(w, r, http.StatusUnprocessableEntity, "invalid_input", "field 'file' wajib diisi")
			return
		}
		defer file.Close()

		att, err := h.svc.Upload(r.Context(), p, entityType, chi.URLParam(r, "id"), header.Filename, file)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		httpx.JSON(w, http.StatusCreated, att)
	}
}

func (h *Handler) download(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	res, err := h.svc.Download(r.Context(), p, chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer res.Body.Close()

	hdr := w.Header()
	hdr.Set("Content-Type", res.Attachment.ContentType)
	hdr.Set("Content-Disposition", `attachment; filename="`+HeaderFilename(res.Attachment.FileName)+`"`)
	hdr.Set("Content-Length", strconv.FormatInt(res.Attachment.SizeBytes, 10))
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, res.Body)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	if err := h.svc.Delete(r.Context(), p, chi.URLParam(r, "id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, r, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrForbidden):
		httpx.Error(w, r, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, ErrFileTooLarge):
		httpx.Error(w, r, http.StatusRequestEntityTooLarge, "file_too_large", err.Error())
	case errors.Is(err, ErrUnsupportedType):
		httpx.Error(w, r, http.StatusUnprocessableEntity, "unsupported_file_type", err.Error())
	case errors.Is(err, ErrInvalidInput):
		httpx.Error(w, r, http.StatusUnprocessableEntity, "invalid_input", err.Error())
	case errors.Is(err, ErrLimitExceeded):
		httpx.Error(w, r, http.StatusConflict, "limit_exceeded", err.Error())
	case errors.Is(err, ErrInvalidState):
		httpx.Error(w, r, http.StatusConflict, "invalid_state", err.Error())
	default:
		httpx.Internal(w, r, h.log, "attachment_error", err)
	}
}
