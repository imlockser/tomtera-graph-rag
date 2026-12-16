package models

import "errors"

var (
	ErrNotFound    = errors.New("not found")
	ErrConflict    = errors.New("conversation or run state conflict")
	ErrUnavailable = errors.New("agent queue unavailable")
)
