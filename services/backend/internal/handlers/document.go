package handlers

import (
	"backend/internal/httpx"
	"backend/internal/services"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"

	"github.com/go-chi/chi/v5"
)

var singleByteRange = regexp.MustCompile(`(?i)^bytes=(?:[0-9]+-[0-9]*|-[0-9]+)$`)

type DocumentHandler struct {
	store *services.ArtifactStore
}

func NewDocumentHandler(store *services.ArtifactStore) *DocumentHandler {
	return &DocumentHandler{store: store}
}

func (h *DocumentHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := uuid(w, chi.URLParam(r, "document_id"))
	if !ok {
		return
	}

	var byteRange *string
	if value := r.Header.Get("Range"); singleByteRange.MatchString(value) && r.Header.Get("If-Range") == "" {
		normalized := "bytes=" + value[len("bytes="):]
		byteRange = &normalized
	}
	object, err := h.store.OpenDocument(r.Context(), id.String(), byteRange)

	headers := w.Header()
	headers.Set("Cache-Control", "no-store")
	if errors.Is(err, services.ErrDocumentRange) {
		headers.Set("Accept-Ranges", "bytes")
		if object != nil && object.ContentRange != nil {
			headers.Set("Content-Range", *object.ContentRange)
		}
		httpx.Error(w, http.StatusRequestedRangeNotSatisfiable, "Range not satisfiable")
		return
	}
	if err != nil {
		respond(w, r, nil, http.StatusOK, err)
		return
	}
	defer object.Body.Close()

	headers.Set("Content-Type", "application/pdf")
	headers.Set("X-Content-Type-Options", "nosniff")
	headers.Set("Accept-Ranges", "bytes")
	if object.ContentLength != nil {
		headers.Set("Content-Length", strconv.FormatInt(*object.ContentLength, 10))
	}
	if object.ContentRange != nil {
		headers.Set("Content-Range", *object.ContentRange)
		w.WriteHeader(http.StatusPartialContent)
	}

	if _, err := io.Copy(w, object.Body); err != nil && r.Context().Err() == nil {
		slog.ErrorContext(r.Context(), "Failed to stream PDF", "error", err)
	}
}
