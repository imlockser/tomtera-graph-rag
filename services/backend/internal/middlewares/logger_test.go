package middlewares

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5/middleware"
)

func TestLogger(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	tests := []struct {
		name       string
		status     int
		body       string
		wantStatus int
	}{
		{name: "explicit status", status: http.StatusCreated, body: "created", wantStatus: http.StatusCreated},
		{name: "implicit status after write", body: "ok", wantStatus: http.StatusOK},
		{name: "implicit status with no writes", wantStatus: http.StatusOK},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			logs.Reset()
			handler := middleware.RequestID(Logger(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if test.status != 0 {
					w.WriteHeader(test.status)
				}
				if test.body != "" {
					if _, err := io.WriteString(w, test.body); err != nil {
						t.Fatal(err)
					}
				}
			})))

			request := httptest.NewRequest(http.MethodPost, "/users?source=test", nil)
			request.Header.Set(middleware.RequestIDHeader, "test-request-id")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != test.wantStatus || response.Body.String() != test.body {
				t.Fatalf("response = %d %q, want %d %q", response.Code, response.Body, test.wantStatus, test.body)
			}

			var entry struct {
				RequestID string `json:"request_id"`
				Method    string `json:"method"`
				Path      string `json:"path"`
				Status    int    `json:"status"`
				Bytes     *int   `json:"bytes"`
				Duration  *int64 `json:"duration_ms"`
			}
			if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
				t.Fatalf("decode request log: %v", err)
			}
			if entry.RequestID != "test-request-id" || entry.Method != http.MethodPost || entry.Path != "/users" || entry.Status != test.wantStatus {
				t.Fatalf("unexpected request log: %s", &logs)
			}
			if entry.Bytes == nil || *entry.Bytes != len(test.body) || entry.Duration == nil || *entry.Duration < 0 {
				t.Fatalf("unexpected size or duration in request log: %s", &logs)
			}
		})
	}
}
