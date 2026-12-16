// Package repositories manages transactions for application data.
package repositories

import (
	"backend/internal/database/dbgen"
	"backend/internal/models"
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ConversationRepository struct {
	*dbgen.Queries
	pool *pgxpool.Pool
}

func NewConversationRepository(pool *pgxpool.Pool) *ConversationRepository {
	return &ConversationRepository{Queries: dbgen.New(pool), pool: pool}
}

func (r *ConversationRepository) WithConversation(ctx context.Context, id pgtype.UUID, owner string, fn func(*dbgen.Queries, dbgen.Conversation) error) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.WithTx(tx)
		row, err := q.LockConversation(ctx, dbgen.LockConversationParams{ID: id, OwnerID: owner})
		if errors.Is(err, pgx.ErrNoRows) {
			return models.ErrNotFound
		}
		if err != nil {
			return err
		}
		return fn(q, row)
	})
}
