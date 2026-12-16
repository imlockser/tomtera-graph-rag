package services

import (
	"backend/internal/database/dbgen"
	"backend/internal/models"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/dbos-inc/dbos-transact-golang/dbos"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type TerminalEvent struct {
	Kind string
	Data any
}

func (s *ConversationService) run(ctx context.Context, owner string, id, runID pgtype.UUID) (dbos.WorkflowStatus, error) {
	row, err := s.queue.lookup(ctx, runID.String(), false)
	if err == nil && !s.queue.belongs(row, id.String(), owner) {
		err = models.ErrNotFound
	}
	return row, err
}

func (s *ConversationService) CheckRun(ctx context.Context, owner string, id, runID pgtype.UUID) error {
	_, err := s.repo.GetConversation(ctx, dbgen.GetConversationParams{ID: id, OwnerID: owner})
	if errors.Is(err, pgx.ErrNoRows) {
		return models.ErrNotFound
	}
	if err != nil {
		return err
	}
	_, err = s.run(ctx, owner, id, runID)
	return err
}

func (s *ConversationService) ReadEvents(ctx context.Context, runID pgtype.UUID, offset int) ([]json.RawMessage, error) {
	return s.queue.stream(ctx, runID.String(), offset)
}

func (s *ConversationService) Terminal(ctx context.Context, owner string, id, runID pgtype.UUID) (*TerminalEvent, error) {
	row, err := s.run(ctx, owner, id, runID)
	if err != nil {
		return nil, err
	}
	switch lifecycleOf(row) {
	case saved:
		data, err := s.repo.GetTurnCompletion(ctx, dbgen.GetTurnCompletionParams{ConversationID: id, ID: runID})
		if err != nil {
			return nil, err
		}
		return &TerminalEvent{Kind: "done", Data: json.RawMessage(data)}, nil
	case cancelled:
		return &TerminalEvent{Kind: "cancelled", Data: map[string]string{"run_id": row.ID}}, nil
	case failed:
		return &TerminalEvent{Kind: "run_failed", Data: map[string]string{"run_id": row.ID}}, nil
	default:
		return nil, nil
	}
}

func (s *ConversationService) Cancel(ctx context.Context, owner string, id, runID pgtype.UUID) error {
	return s.queue.lock(ctx, id.String(), "", func(_ pgx.Tx) error {
		return s.repo.WithConversation(ctx, id, owner, func(q *dbgen.Queries, _ dbgen.Conversation) error {
			row, err := s.run(ctx, owner, id, runID)
			if err != nil {
				return err
			}
			_, err = q.GetTurn(ctx, dbgen.GetTurnParams{ConversationID: id, ID: runID})
			if err == nil {
				return models.ErrConflict
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}

			switch lifecycleOf(row) {
			case cancelled, cancelRequested:
				return nil
			case active:
				return s.queue.mark(ctx, row.ID, cancelRequested)
			default:
				return models.ErrConflict
			}
		})
	})
}

func (s *ConversationService) FinalizeRuns(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		for _, state := range []string{active, cancelRequested} {
			pollCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			rows, err := s.queue.list(pollCtx, map[string]any{"lifecycle": state}, false)
			cancel()
			if err != nil && ctx.Err() == nil {
				slog.WarnContext(ctx, "Could not list runs for finalization")
			}
			for _, row := range rows {
				if ctx.Err() != nil {
					return
				}
				if !isTerminal(row.Status) {
					continue
				}
				workCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
				err := s.finalize(workCtx, row)
				cancel()
				if err != nil && ctx.Err() == nil {
					slog.WarnContext(ctx, "Run finalization will be retried", "run_id", row.ID, "error", err)
				}
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func isTerminal(status dbos.WorkflowStatusType) bool {
	switch status {
	case dbos.WorkflowStatusSuccess, dbos.WorkflowStatusError, dbos.WorkflowStatusCancelled, dbos.WorkflowStatusMaxRecoveryAttemptsExceeded:
		return true
	default:
		return false
	}
}

func (s *ConversationService) finalize(ctx context.Context, candidate dbos.WorkflowStatus) error {
	var id, runID pgtype.UUID
	conversationID, _ := candidate.Attributes["conversation_id"].(string)
	owner, _ := candidate.Attributes["owner_id"].(string)
	if err := id.Scan(conversationID); err != nil {
		return err
	}
	if err := runID.Scan(candidate.ID); err != nil {
		return err
	}
	if owner == "" {
		return errors.New("missing workflow owner")
	}

	// Serialize finalization, including cleanup, with cancel, delete and enqueue.
	return s.queue.lock(ctx, id.String(), "", func(_ pgx.Tx) error {
		mark := ""
		var runNumber int64
		err := s.repo.WithConversation(ctx, id, owner, func(q *dbgen.Queries, _ dbgen.Conversation) error {
			row, err := s.run(ctx, owner, id, runID)
			if err != nil {
				return err
			}
			switch lifecycleOf(row) {
			case active, cancelRequested:
				if !isTerminal(row.Status) {
					return nil
				}
			default:
				return nil
			}

			_, err = q.GetTurn(ctx, dbgen.GetTurnParams{ConversationID: id, ID: runID})
			if err == nil {
				mark = saved
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}

			runNumber = runNumberOf(row)
			switch row.Status {
			case dbos.WorkflowStatusCancelled:
				mark = cancelled
			case dbos.WorkflowStatusSuccess:
				data, err := s.queue.result(ctx, row.ID)
				if err != nil {
					return err
				}
				switch {
				case validRunDone(data):
					if err := q.SaveTurn(ctx, dbgen.SaveTurnParams{
						ID: runID, ConversationID: id, RunNumber: runNumber, Data: data,
					}); err != nil {
						return err
					}
					mark = saved
				case isCancelledResult(data):
					mark = cancelled
				default:
					slog.WarnContext(ctx, "Invalid agent result", "run_id", row.ID)
					mark = failed
				}
			default:
				mark = failed
			}
			return nil
		})
		if err != nil || mark == "" {
			return err
		}
		// WithConversation has committed; the queue lock still serializes this run's finalization.
		if mark == cancelled || mark == failed {
			if err := s.artifacts.deleteRun(ctx, id.String(), runNumber); err != nil {
				return err
			}
		}
		return s.queue.mark(ctx, candidate.ID, mark)
	})
}

func isCancelledResult(data json.RawMessage) bool {
	var result struct {
		Kind string `json:"kind"`
	}
	return json.Unmarshal(data, &result) == nil && result.Kind == cancelled
}

func validRunDone(data json.RawMessage) bool {
	var result struct {
		Kind     string                       `json:"kind"`
		Output   []map[string]json.RawMessage `json:"output"`
		Usage    json.RawMessage              `json:"usage"`
		Rounds   int                          `json:"rounds"`
		Duration *float64                     `json:"duration_sec"`
	}
	if json.Unmarshal(data, &result) != nil || result.Kind != "done" || result.Output == nil ||
		len(result.Usage) == 0 || (result.Usage[0] != '{' && string(result.Usage) != "null") ||
		result.Rounds < 1 || result.Duration == nil || *result.Duration < 0 {
		return false
	}
	for _, event := range result.Output {
		if event == nil {
			return false
		}
	}
	return true
}
