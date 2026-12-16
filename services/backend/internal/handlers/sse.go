package handlers

import (
	"backend/internal/httpx"
	"backend/internal/services"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type RunStream interface {
	CheckRun(context.Context, string, pgtype.UUID, pgtype.UUID) error
	ReadEvents(context.Context, pgtype.UUID, int) ([]json.RawMessage, error)
	Terminal(context.Context, string, pgtype.UUID, pgtype.UUID) (*services.TerminalEvent, error)
}

type SSEHandler struct {
	service RunStream
}

func NewSSEHandler(service RunStream) *SSEHandler {
	return &SSEHandler{service: service}
}

func (h *SSEHandler) Stream(w http.ResponseWriter, r *http.Request) {
	id, ok := uuid(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	runID, ok := uuid(w, chi.URLParam(r, "run_id"))
	if !ok {
		return
	}
	offset := 0
	if last := r.Header.Get("Last-Event-ID"); last != "" {
		var err error
		offset, err = strconv.Atoi(last)
		if err != nil || offset < 0 || offset > 2147483647 {
			httpx.Error(w, http.StatusBadRequest, "Invalid Last-Event-ID")
			return
		}
	}

	ctx := r.Context()
	owner := ownerID(r)
	check, cancel := context.WithTimeout(ctx, 5*time.Second)
	err := h.service.CheckRun(check, owner, id, runID)
	cancel()
	if err != nil {
		respond(w, r, nil, 0, err)
		return
	}

	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "Streaming unavailable")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	if err := rc.Flush(); err != nil {
		return
	}

	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for ctx.Err() == nil {
		poll, cancel := context.WithTimeout(ctx, 5*time.Second)
		// Read status first so a terminal snapshot includes every event written before completion.
		terminal, err := h.service.Terminal(poll, owner, id, runID)
		var events []json.RawMessage
		if err == nil {
			events, err = h.service.ReadEvents(poll, runID, offset)
		}
		cancel()
		if err != nil {
			if ctx.Err() == nil {
				slog.WarnContext(ctx, "Stream read interrupted", "run_id", runID.String())
			}
			return
		}

		for _, data := range events {
			var event struct {
				Kind string `json:"kind"`
			}
			if json.Unmarshal(data, &event) != nil || event.Kind == "" {
				return
			}
			offset++
			if !writeSSE(w, rc, offset, event.Kind, data) {
				return
			}
		}

		if terminal != nil {
			data, err := json.Marshal(terminal.Data)
			if err == nil {
				writeSSE(w, rc, 0, terminal.Kind, data)
			}
			return
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-heartbeat.C:
			if rc.SetWriteDeadline(time.Now().Add(5*time.Second)) != nil {
				return
			}
			if _, err := fmt.Fprint(w, ": heartbeat\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		}
	}
}

func writeSSE(w http.ResponseWriter, rc *http.ResponseController, id int, kind string, data json.RawMessage) bool {
	if rc.SetWriteDeadline(time.Now().Add(5*time.Second)) != nil {
		return false
	}
	if id != 0 {
		if _, err := fmt.Fprintf(w, "id: %d\n", id); err != nil {
			return false
		}
	}
	if _, err := fmt.Fprintf(w, "event: %s\n", kind); err != nil {
		return false
	}
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		if _, err := fmt.Fprintf(w, "data: %s\n", line); err != nil {
			return false
		}
	}
	_, err := fmt.Fprintln(w)
	return err == nil && rc.Flush() == nil
}
