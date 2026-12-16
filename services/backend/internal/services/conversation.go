// Package services coordinates conversations and agent workflows.
package services

import (
	"backend/internal/database/dbgen"
	"backend/internal/models"
	"backend/internal/repositories"
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/dbos-inc/dbos-transact-golang/dbos"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ConversationService struct {
	repo             *repositories.ConversationRepository
	queue            agentQueue
	artifacts        *ArtifactStore
	historyTurnLimit int64
}

func NewConversationService(repo *repositories.ConversationRepository, client dbos.Context, systemPool *pgxpool.Pool, app, queue string, artifacts *ArtifactStore, historyTurnLimit int64) *ConversationService {
	return &ConversationService{
		repo: repo, queue: agentQueue{Context: client, pool: systemPool, app: app, name: queue}, artifacts: artifacts,
		historyTurnLimit: historyTurnLimit,
	}
}

func (s *ConversationService) Start(ctx context.Context, owner string, conversationID, runID pgtype.UUID, query string, first bool) (models.StartResponse, error) {
	var response models.StartResponse

	err := s.queue.lock(ctx, conversationID.String(), runID.String(), func(systemTx pgx.Tx) error {
		existing, err := s.queue.lookup(ctx, runID.String(), true)
		exists := err == nil
		if err != nil && !errors.Is(err, models.ErrNotFound) {
			return err
		}
		if exists {
			previousQuery, valid := workflowQuery(existing, conversationID.String())
			if !s.queue.belongs(existing, conversationID.String(), owner) || !valid || previousQuery != query {
				return models.ErrConflict
			}
		}

		if first && !exists {
			err := s.repo.CreateConversation(ctx, dbgen.CreateConversationParams{
				ID: conversationID, OwnerID: owner, Title: conversationTitle(query),
			})
			if err != nil {
				return err
			}
		}

		var history []json.RawMessage
		err = s.repo.WithConversation(ctx, conversationID, owner, func(q *dbgen.Queries, c dbgen.Conversation) error {
			response.ConversationID = c.ID.String()
			response.ID = runID.String()
			if first {
				response.Title = c.Title
			}
			if exists {
				state := lifecycleOf(existing)
				response.RunNumber = runNumberOf(existing)
				response.Active = state == active || state == cancelRequested
				response.CancelRequested = state == cancelRequested
				return nil
			}

			if !first {
				// An interrupted first POST can leave a conversation before its enqueue commits.
				initial, err := s.queue.lookup(ctx, conversationID.String(), false)
				if errors.Is(err, models.ErrNotFound) {
					return models.ErrConflict
				}
				if err != nil {
					return err
				}
				if !s.queue.belongs(initial, c.ID.String(), owner) {
					return models.ErrConflict
				}
			}

			active, err := s.activeRun(ctx, c)
			if err != nil {
				return err
			}
			if active != nil {
				return models.ErrConflict
			}

			outputs, err := q.ListHistory(ctx, dbgen.ListHistoryParams{
				ConversationID:   c.ID,
				HistoryTurnLimit: s.historyTurnLimit,
			})
			if err != nil {
				return err
			}
			history, err = flattenHistory(outputs)
			if err != nil {
				return err
			}

			response.RunNumber, err = q.ReserveRunNumber(ctx, c.ID)
			if err != nil {
				return err
			}
			response.Active = true
			response.CancelRequested = false

			return nil
		})
		if err != nil || exists {
			return err
		}

		// WithConversation has committed the reservation; the advisory lock still covers enqueue.
		return s.queue.enqueue(ctx, systemTx, response.ID, response.ConversationID, owner, query, response.RunNumber, history)
	})
	return response, err
}

func conversationTitle(query string) string {
	characters := []rune(strings.TrimSpace(query))
	return string(characters[:min(60, len(characters))])
}

func flattenHistory(outputs [][]byte) ([]json.RawMessage, error) {
	history := []json.RawMessage{}
	for _, output := range outputs {
		var messages []json.RawMessage
		if err := json.Unmarshal(output, &messages); err != nil {
			return nil, err
		}
		history = append(history, messages...)
	}
	return history, nil
}

func (s *ConversationService) List(ctx context.Context, owner string) ([]models.Conversation, error) {
	rows, err := s.repo.ListConversations(ctx, owner)
	if err != nil {
		return nil, err
	}
	conversations := make([]models.Conversation, 0, len(rows))
	for _, row := range rows {
		conversations = append(conversations, conversation(row))
	}
	return conversations, nil
}

func (s *ConversationService) Get(ctx context.Context, owner string, id pgtype.UUID) (models.ConversationDetail, error) {
	var detail models.ConversationDetail
	err := s.repo.WithConversation(ctx, id, owner, func(q *dbgen.Queries, c dbgen.Conversation) error {
		detail.Conversation = conversation(c)
		rows, err := q.ListTurns(ctx, id)
		if err != nil {
			return err
		}
		detail.Turns = make([]models.Turn, 0, len(rows))
		for _, row := range rows {
			detail.Turns = append(detail.Turns, models.Turn{
				ID: row.ID.String(), RunNumber: row.RunNumber, Data: row.Data, CreatedAt: row.CreatedAt.Time,
			})
		}
		detail.ActiveRun, err = s.activeRun(ctx, c)
		return err
	})
	if err != nil {
		return detail, err
	}
	detail.Artifacts, err = s.artifacts.loadConversation(ctx, id.String())
	return detail, err
}

func (s *ConversationService) GetArtifact(ctx context.Context, owner string, id pgtype.UUID, ref string) (json.RawMessage, error) {
	if _, err := s.ownedConversation(ctx, owner, id); err != nil {
		return nil, err
	}
	return s.artifacts.get(ctx, id.String(), ref)
}

func (s *ConversationService) GetActiveRun(ctx context.Context, owner string, id pgtype.UUID) (*models.Run, error) {
	c, err := s.ownedConversation(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	return s.activeRun(ctx, c)
}

func (s *ConversationService) ownedConversation(ctx context.Context, owner string, id pgtype.UUID) (dbgen.Conversation, error) {
	c, err := s.repo.GetConversation(ctx, dbgen.GetConversationParams{ID: id, OwnerID: owner})
	if errors.Is(err, pgx.ErrNoRows) {
		return c, models.ErrNotFound
	}
	return c, err
}

func (s *ConversationService) Rename(ctx context.Context, owner string, id pgtype.UUID, title string) (models.Conversation, error) {
	row, err := s.repo.RenameConversation(ctx, dbgen.RenameConversationParams{ID: id, OwnerID: owner, Title: title})
	if errors.Is(err, pgx.ErrNoRows) {
		err = models.ErrNotFound
	}
	return conversation(row), err
}

func (s *ConversationService) Delete(ctx context.Context, owner string, id pgtype.UUID) error {
	return s.queue.lock(ctx, id.String(), "", func(_ pgx.Tx) error {
		return s.repo.WithConversation(ctx, id, owner, func(q *dbgen.Queries, c dbgen.Conversation) error {
			active, err := s.activeRun(ctx, c)
			if err != nil {
				return err
			}
			if active != nil {
				return models.ErrConflict
			}
			return q.DeleteConversation(ctx, dbgen.DeleteConversationParams{ID: id, OwnerID: owner})
		})
	})
}

func (s *ConversationService) activeRun(ctx context.Context, c dbgen.Conversation) (*models.Run, error) {
	for _, state := range []string{active, cancelRequested} {
		rows, err := s.queue.list(ctx, map[string]any{
			"conversation_id": c.ID.String(), "owner_id": c.OwnerID, "lifecycle": state,
		}, true)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			query, valid := workflowQuery(row, c.ID.String())
			if !valid {
				return nil, errors.New("invalid agent workflow input")
			}
			return &models.Run{
				ID:              row.ID,
				RunNumber:       runNumberOf(row),
				Query:           query,
				CancelRequested: lifecycleOf(row) == cancelRequested,
			}, nil
		}
	}
	return nil, nil
}

func conversation(row dbgen.Conversation) models.Conversation {
	return models.Conversation{ID: row.ID.String(), Title: row.Title, CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time}
}
