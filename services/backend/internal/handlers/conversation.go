package handlers

import (
	"backend/internal/httpx"
	"backend/internal/models"
	"backend/internal/services"
	"backend/internal/validation"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ConversationService interface {
	Start(context.Context, string, pgtype.UUID, pgtype.UUID, string, bool) (models.StartResponse, error)
	List(context.Context, string) ([]models.Conversation, error)
	Get(context.Context, string, pgtype.UUID) (models.ConversationDetail, error)
	GetArtifact(context.Context, string, pgtype.UUID, string) (json.RawMessage, error)
	GetActiveRun(context.Context, string, pgtype.UUID) (*models.Run, error)
	Rename(context.Context, string, pgtype.UUID, string) (models.Conversation, error)
	Delete(context.Context, string, pgtype.UUID) error
	Cancel(context.Context, string, pgtype.UUID, pgtype.UUID) error
}

type ConversationHandler struct {
	service ConversationService
}

func NewConversationHandler(service ConversationService) *ConversationHandler {
	return &ConversationHandler{service: service}
}

type ownerKey struct{}

func WithOwner(ctx context.Context, owner string) context.Context {
	return context.WithValue(ctx, ownerKey{}, owner)
}

func ownerID(r *http.Request) string {
	owner, _ := r.Context().Value(ownerKey{}).(string)
	return owner
}

func (h *ConversationHandler) Create(w http.ResponseWriter, r *http.Request) {
	h.start(w, r, true)
}

func (h *ConversationHandler) Start(w http.ResponseWriter, r *http.Request) {
	h.start(w, r, false)
}

func (h *ConversationHandler) start(w http.ResponseWriter, r *http.Request, first bool) {
	var req models.StartRequest
	if !decode(w, r, &req) {
		return
	}
	runID, ok := uuid(w, req.RequestID)
	if !ok {
		return
	}
	id := runID
	if !first {
		id, ok = uuid(w, chi.URLParam(r, "id"))
		if !ok {
			return
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	response, err := h.service.Start(ctx, ownerID(r), id, runID, req.Query, first)
	respond(w, r, response, http.StatusAccepted, err)
}

func (h *ConversationHandler) List(w http.ResponseWriter, r *http.Request) {
	result, err := h.service.List(r.Context(), ownerID(r))
	respond(w, r, result, http.StatusOK, err)
}

func (h *ConversationHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := uuid(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	result, err := h.service.Get(ctx, ownerID(r), id)
	respond(w, r, result, http.StatusOK, err)
}

func (h *ConversationHandler) GetArtifact(w http.ResponseWriter, r *http.Request) {
	id, ok := uuid(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	ref := chi.URLParam(r, "artifact_ref")
	if !services.ValidArtifactRef(ref) {
		httpx.Error(w, http.StatusBadRequest, "Invalid artifact reference")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	artifact, err := h.service.GetArtifact(ctx, ownerID(r), id, ref)
	if err != nil {
		respond(w, r, nil, http.StatusOK, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if _, err := w.Write(artifact); err != nil {
		slog.ErrorContext(ctx, "Failed to write artifact response", "error", err)
	}
}

func (h *ConversationHandler) GetActiveRun(w http.ResponseWriter, r *http.Request) {
	id, ok := uuid(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	run, err := h.service.GetActiveRun(ctx, ownerID(r), id)
	respond(w, r, map[string]*models.Run{"active_run": run}, http.StatusOK, err)
}

func (h *ConversationHandler) Rename(w http.ResponseWriter, r *http.Request) {
	id, ok := uuid(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var req models.RenameRequest
	if !decode(w, r, &req) {
		return
	}
	result, err := h.service.Rename(r.Context(), ownerID(r), id, strings.TrimSpace(req.Title))
	respond(w, r, result, http.StatusOK, err)
}

func (h *ConversationHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := uuid(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	respond(w, r, nil, http.StatusNoContent, h.service.Delete(ctx, ownerID(r), id))
}

func (h *ConversationHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	id, ok := uuid(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	runID, ok := uuid(w, chi.URLParam(r, "run_id"))
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	err := h.service.Cancel(ctx, ownerID(r), id, runID)
	respond(w, r, map[string]string{"run_id": runID.String()}, http.StatusAccepted, err)
}

func uuid(w http.ResponseWriter, input string) (pgtype.UUID, bool) {
	var id pgtype.UUID
	if len(input) != 36 || input[8] != '-' || input[13] != '-' || input[18] != '-' || input[23] != '-' ||
		id.Scan(input) != nil || id.Bytes == [16]byte{} {
		httpx.Error(w, http.StatusBadRequest, "Invalid UUID")
		return id, false
	}
	return id, true
}

func decode(w http.ResponseWriter, r *http.Request, input any) bool {
	if err := httpx.DecodeJSON(w, r, input); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Invalid JSON")
		return false
	}
	if err := validation.Struct(input); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Invalid request")
		return false
	}
	return true
}

func respond(w http.ResponseWriter, r *http.Request, data any, status int, err error) {
	switch {
	case errors.Is(err, models.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "Not found")
	case errors.Is(err, models.ErrConflict):
		httpx.Error(w, http.StatusConflict, "Conversation or run state conflict")
	case errors.Is(err, models.ErrUnavailable), errors.Is(err, context.DeadlineExceeded):
		slog.WarnContext(r.Context(), "Agent dependency unavailable")
		httpx.Error(w, http.StatusServiceUnavailable, "Service unavailable")
	case err != nil:
		slog.ErrorContext(r.Context(), "Conversation operation failed", "error_type", fmt.Sprintf("%T", err), "path", r.URL.Path)
		httpx.Error(w, http.StatusInternalServerError, "Internal server error")
	case status == http.StatusNoContent:
		w.WriteHeader(status)
	default:
		httpx.JSON(w, status, data)
	}
}
