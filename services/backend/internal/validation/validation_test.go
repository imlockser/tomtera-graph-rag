package validation

import (
	"backend/internal/models"
	"errors"
	"testing"

	"github.com/go-playground/validator/v10"
)

func TestStartRequestValidation(t *testing.T) {
	for query, want := range map[string]string{"": "required", " \t ": "notblank", " Analyze solar ": ""} {
		err := Struct(models.StartRequest{Query: query})
		if want == "" {
			if err != nil {
				t.Fatalf("valid query rejected: %v", err)
			}
			continue
		}
		var fields validator.ValidationErrors
		if !errors.As(err, &fields) || len(fields) != 1 || fields[0].Tag() != want {
			t.Fatalf("query %q: expected %s, got %v", query, want, err)
		}
	}
}
