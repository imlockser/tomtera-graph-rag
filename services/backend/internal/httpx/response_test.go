package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestJSON(t *testing.T) {
	response := httptest.NewRecorder()
	JSON(response, http.StatusCreated, map[string]int{"id": 7})

	assertJSONStatus(t, response, http.StatusCreated)
	var body map[string]int
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || len(body) != 1 || body["id"] != 7 {
		t.Fatalf("unexpected JSON response %s (decode error: %v)", response.Body, err)
	}
}

func TestError(t *testing.T) {
	response := httptest.NewRecorder()
	Error(response, http.StatusConflict, "User already exist")

	assertJSONStatus(t, response, http.StatusConflict)
	var body map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || len(body) != 1 || body["error"] != "User already exist" {
		t.Fatalf("unexpected JSON error %s (decode error: %v)", response.Body, err)
	}
}

func TestJSONMarshalFailure(t *testing.T) {
	response := httptest.NewRecorder()
	JSON(response, http.StatusOK, make(chan int))

	assertJSONStatus(t, response, http.StatusInternalServerError)
	var body map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("fallback is not JSON: %v", err)
	}
	if len(body) != 1 || strings.TrimSpace(body["error"]) == "" || strings.Contains(body["error"], "chan int") {
		t.Fatalf("fallback must contain a generic error, got %q", body["error"])
	}
}

func assertJSONStatus(t *testing.T, response *httptest.ResponseRecorder, status int) {
	t.Helper()

	if response.Code != status {
		t.Fatalf("status = %d, want %d", response.Code, status)
	}
	if value := response.Header().Get("Content-Type"); value != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", value)
	}
}
