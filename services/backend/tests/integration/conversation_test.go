package integration_test

import (
	"backend/internal/database/dbgen"
	"backend/tests/internal/testsupport"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestConversationPersistence(t *testing.T) {
	if testing.Short() {
		t.Skip("repository integration tests require Docker")
	}
	_, pool := testsupport.StartPostgres(t, os.DirFS("../../migrations"))
	ctx := t.Context()
	q := dbgen.New(pool)
	var id, runID pgtype.UUID
	if err := id.Scan("9be5235e-c0d5-49df-aa72-2e5a56fcf39e"); err != nil {
		t.Fatal(err)
	}
	if err := runID.Scan("8be5235e-c0d5-49df-aa72-2e5a56fcf39e"); err != nil {
		t.Fatal(err)
	}
	if err := q.CreateConversation(ctx, dbgen.CreateConversationParams{ID: id, OwnerID: "owner", Title: "Title"}); err != nil {
		t.Fatal(err)
	}
	original, err := q.GetConversation(ctx, dbgen.GetConversationParams{ID: id, OwnerID: "owner"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.GetConversation(ctx, dbgen.GetConversationParams{ID: id, OwnerID: "other"}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("another owner fetched the conversation: %v", err)
	}
	if rows, err := q.ListConversations(ctx, "other"); err != nil || len(rows) != 0 {
		t.Fatalf("another owner listed the conversation: %v %v", rows, err)
	}
	if _, err := q.RenameConversation(ctx, dbgen.RenameConversationParams{ID: id, OwnerID: "other", Title: "No"}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("another owner renamed the conversation: %v", err)
	}
	number, err := q.ReserveRunNumber(ctx, id)
	if err != nil || number != 1 {
		t.Fatalf("first run number: %d %v", number, err)
	}
	var otherID pgtype.UUID
	if err := otherID.Scan("f89dddd1-7cf8-41cd-a448-16850fac78ba"); err != nil {
		t.Fatal(err)
	}
	if err := q.CreateConversation(ctx, dbgen.CreateConversationParams{ID: otherID, OwnerID: "owner", Title: "Other"}); err != nil {
		t.Fatal(err)
	}
	if first, err := q.ReserveRunNumber(ctx, otherID); err != nil || first != 1 {
		t.Fatalf("other conversation's first run number: %d %v", first, err)
	}
	if next, err := q.ReserveRunNumber(ctx, id); err != nil || next != 2 {
		t.Fatalf("next run number without a saved turn: %d %v", next, err)
	}
	turn := dbgen.SaveTurnParams{ID: runID, ConversationID: id, RunNumber: number, Data: []byte(`{"output":[{"role":"user"}]}`)}
	if err := q.SaveTurn(ctx, turn); err != nil {
		t.Fatal(err)
	}
	saved, err := q.GetConversation(ctx, dbgen.GetConversationParams{ID: id, OwnerID: "owner"})
	if err != nil || !saved.UpdatedAt.Time.After(original.UpdatedAt.Time) {
		t.Fatalf("save did not update conversation: %+v %v", saved, err)
	}
	if err := q.SaveTurn(ctx, turn); err != nil {
		t.Fatal(err)
	}
	repeated, err := q.GetConversation(ctx, dbgen.GetConversationParams{ID: id, OwnerID: "owner"})
	if err != nil || !repeated.UpdatedAt.Time.Equal(saved.UpdatedAt.Time) {
		t.Fatalf("duplicate save updated conversation: %+v %v", repeated, err)
	}
	if outputs, err := q.ListHistory(ctx, dbgen.ListHistoryParams{ConversationID: id, HistoryTurnLimit: 5}); err != nil || len(outputs) != 1 {
		t.Fatalf("unexpected history: %s %v", outputs, err)
	}
	t.Run("history limit", func(t *testing.T) {
		for _, number := range []int64{3, 2} {
			if err := q.SaveTurn(ctx, dbgen.SaveTurnParams{
				ID:             pgtype.UUID{Bytes: [16]byte{byte(number)}, Valid: true},
				ConversationID: id,
				RunNumber:      number,
				Data:           []byte(fmt.Sprintf(`{"output":[%d]}`, number)),
			}); err != nil {
				t.Fatal(err)
			}
		}

		for _, limit := range []int64{2, 0} {
			outputs, err := q.ListHistory(ctx, dbgen.ListHistoryParams{
				ConversationID:   id,
				HistoryTurnLimit: limit,
			})
			if err != nil || len(outputs) != int(limit) {
				t.Fatalf("history with limit %d: %s (%v)", limit, outputs, err)
			}
			if limit == 2 && (string(outputs[0]) != "[2]" || string(outputs[1]) != "[3]") {
				t.Fatalf("expected newest turns in chronological order, got %s", outputs)
			}
		}
	})
	if err := q.DeleteConversation(ctx, dbgen.DeleteConversationParams{ID: id, OwnerID: "owner"}); err != nil {
		t.Fatal(err)
	}
	if rows, err := q.ListTurns(ctx, id); err != nil || len(rows) != 0 {
		t.Fatalf("conversation deletion did not cascade: %v %v", rows, err)
	}
}
