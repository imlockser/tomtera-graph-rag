// Package router configures HTTP routes and middleware.
package router

import (
	"backend/internal/handlers"
	"backend/internal/middlewares"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func New(conversations *handlers.ConversationHandler, sse *handlers.SSEHandler, documents *handlers.DocumentHandler, origin string) *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middlewares.Logger)
	r.Use(middleware.Recoverer)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			w.Header().Add("Vary", "Origin")
			if origin != "" && req.Header.Get("Origin") == origin {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Last-Event-ID, Range")
				w.Header().Set("Access-Control-Expose-Headers", "Accept-Ranges, Content-Range")
			}
			if req.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, req.WithContext(handlers.WithOwner(req.Context(), "test-user")))
		})
	})

	r.Get("/health", handlers.Health)
	r.Get("/api/documents/{document_id}", documents.Get)
	r.Post("/conversations", conversations.Create)
	r.Get("/conversations", conversations.List)
	r.Get("/conversations/{id}", conversations.Get)
	r.Get("/conversations/{id}/artifacts/{artifact_ref}", conversations.GetArtifact)
	r.Get("/conversations/{id}/active-run", conversations.GetActiveRun)
	r.Patch("/conversations/{id}", conversations.Rename)
	r.Delete("/conversations/{id}", conversations.Delete)
	r.Post("/conversations/{id}/runs", conversations.Start)
	r.Get("/conversations/{id}/runs/{run_id}/events", sse.Stream)
	r.Post("/conversations/{id}/runs/{run_id}/cancel", conversations.Cancel)

	return r
}
