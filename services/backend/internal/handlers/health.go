// Package handlers provides HTTP request handlers.
package handlers

import (
	"net/http"

	"backend/internal/httpx"
	"backend/internal/models"
)

func Health(w http.ResponseWriter, _ *http.Request) {
	httpx.JSON(w, http.StatusOK, models.HealthResponse{
		Status: "ok",
	})
}
