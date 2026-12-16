// Package models defines the backend's HTTP request and response types.
package models

import (
	"encoding/json"
	"time"
)

type Conversation struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ConversationDetail struct {
	Conversation
	Turns     []Turn                     `json:"turns"`
	ActiveRun *Run                       `json:"active_run"`
	Artifacts map[string]json.RawMessage `json:"artifacts"`
}

type Turn struct {
	ID        string          `json:"id"`
	RunNumber int64           `json:"run_number"`
	Data      json.RawMessage `json:"data"`
	CreatedAt time.Time       `json:"created_at"`
}

type StartRequest struct {
	RequestID string `json:"request_id"`
	Query     string `json:"query" validate:"required,notblank"`
}

type RenameRequest struct {
	Title string `json:"title" validate:"required,notblank"`
}

type Run struct {
	ID              string `json:"run_id"`
	RunNumber       int64  `json:"run_number"`
	Query           string `json:"query"`
	CancelRequested bool   `json:"cancel_requested"`
}

type StartResponse struct {
	ConversationID  string `json:"conversation_id"`
	ID              string `json:"run_id"`
	RunNumber       int64  `json:"run_number"`
	Active          bool   `json:"active"`
	CancelRequested bool   `json:"cancel_requested"`
	Title           string `json:"title,omitempty"`
}
