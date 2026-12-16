package httpx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeJSON(t *testing.T) {
	const prefix = `{"name":"`
	const suffix = `"}`
	const limit = 1 << 20

	tests := []struct {
		name     string
		body     string
		wantName string
		wantErr  string
		tooLarge bool
	}{
		{name: "object", body: `{"name":"Alice"}`, wantName: "Alice"},
		{name: "trailing whitespace", body: "{\"name\":\"Alice\"}\n\t ", wantName: "Alice"},
		{name: "unknown field", body: `{"name":"Alice","unknown":true}`, wantErr: "unknown field"},
		{name: "multiple values", body: `{"name":"Alice"} {}`, wantErr: "single JSON value"},
		{name: "malformed JSON", body: `{"name":`, wantErr: "unexpected EOF"},
		{
			name: "at size limit", body: prefix + strings.Repeat("x", limit-len(prefix)-len(suffix)) + suffix,
			wantName: strings.Repeat("x", limit-len(prefix)-len(suffix)),
		},
		{
			name: "above size limit", body: prefix + strings.Repeat("x", limit-len(prefix)-len(suffix)+1) + suffix,
			tooLarge: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(test.body))
			var target struct {
				Name string `json:"name"`
			}

			err := DecodeJSON(httptest.NewRecorder(), request, &target)
			switch {
			case test.tooLarge:
				var limitErr *http.MaxBytesError
				if !errors.As(err, &limitErr) || limitErr.Limit != limit {
					t.Fatalf("error = %v, want MaxBytesError with limit %d", err, limit)
				}
			case test.wantErr != "":
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("error = %v, want it to contain %q", err, test.wantErr)
				}
			default:
				if err != nil {
					t.Fatalf("DecodeJSON returned %v", err)
				}
				if target.Name != test.wantName {
					t.Fatalf("name mismatch, got %d bytes, want %d", len(target.Name), len(test.wantName))
				}
			}
		})
	}
}
