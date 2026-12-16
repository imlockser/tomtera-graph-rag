package services

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestConversationTitle(t *testing.T) {
	title := conversationTitle("  " + strings.Repeat("🌞", 61) + " ")
	if title != strings.Repeat("🌞", 60) {
		t.Fatalf("unexpected title %q", title)
	}
}

func TestFlattenHistory(t *testing.T) {
	history, err := flattenHistory([][]byte{
		[]byte(`[{"role":"user","content":"first"},{"type":"function_call"}]`),
		[]byte(`[{"role":"user","content":"second"}]`),
	})
	if err != nil || len(history) != 3 || string(history[1]) != `{"type":"function_call"}` {
		t.Fatalf("wrong history: %s (%v)", history, err)
	}
	history, err = flattenHistory(nil)
	if err != nil || history == nil || len(history) != 0 {
		t.Fatalf("wrong empty history: %v (%v)", history, err)
	}
}

func TestRunDoneValidation(t *testing.T) {
	good := json.RawMessage(`{"kind":"done","output":[{"role":"user"}],"usage":null,"rounds":2,"duration_sec":0.1}`)
	if !validRunDone(good) {
		t.Fatal("valid result rejected")
	}
	for _, data := range []string{
		`{"kind":"failed"}`, `{}`,
		`{"kind":"done","output":null,"usage":null,"rounds":2,"duration_sec":0.1}`,
		`{"kind":"done","output":[null],"usage":null,"rounds":2,"duration_sec":0.1}`,
	} {
		if validRunDone(json.RawMessage(data)) {
			t.Fatalf("invalid result accepted: %s", data)
		}
	}
}
