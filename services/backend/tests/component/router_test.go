package component_test

import (
	"backend/internal/handlers"
	"backend/internal/models"
	"backend/internal/router"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

type stubService struct {
	handlers.ConversationService
	owner string
}

func (s *stubService) Start(_ context.Context, owner string, id, runID pgtype.UUID, query string, first bool) (models.StartResponse, error) {
	s.owner = owner
	return models.StartResponse{ConversationID: id.String(), ID: runID.String(), RunNumber: 1,
		Active: true, Title: query}, nil
}

func TestConversationRoutes(t *testing.T) {
	service := &stubService{}
	r := router.New(handlers.NewConversationHandler(service), nil, nil, "http://localhost:5173")

	const valid = `{"request_id":"9be5235e-c0d5-49df-aa72-2e5a56fcf39e","query":"Test"}`
	for _, test := range []struct {
		method, path, body string
		status             int
	}{
		{http.MethodPost, "/conversations", valid, http.StatusAccepted},
		{http.MethodPost, "/conversations", `{"query":" "}`, http.StatusBadRequest},
		{http.MethodPost, "/conversations", `{`, http.StatusBadRequest},
		{http.MethodPost, "/conversations/nope/runs", valid, http.StatusBadRequest},
		{http.MethodOptions, "/conversations", "", http.StatusNoContent},
	} {
		req := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
		req.Header.Set("Origin", "http://localhost:5173")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != test.status || rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
			t.Fatalf("%s %s: %d %v %s", test.method, test.path, rec.Code, rec.Header(), rec.Body.String())
		}
		if !strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "Last-Event-ID") {
			t.Fatal("missing reconnect header in CORS")
		}
	}
	if service.owner != "test-user" {
		t.Fatalf("owner = %q", service.owner)
	}
}
