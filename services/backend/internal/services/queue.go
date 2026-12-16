package services

import (
	"backend/internal/models"
	"context"
	"encoding/json"
	"fmt"

	"github.com/dbos-inc/dbos-transact-golang/dbos"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	workflowName = "agent_workflow"
	streamName   = "agent_events"

	active          = "active"
	saved           = "saved"
	cancelRequested = "cancel_requested"
	cancelled       = "cancelled"
	failed          = "failed"
)

type agentQueue struct {
	dbos.Context
	pool *pgxpool.Pool
	app  string
	name string
}

func (a agentQueue) client(ctx context.Context) dbos.Client {
	return dbos.From(a.Context, ctx)
}

func (a agentQueue) lookup(ctx context.Context, id string, loadInput bool) (dbos.WorkflowStatus, error) {
	// Search across applications because the workflow ID is globally unique.
	rows, err := dbos.ListWorkflows(a.client(ctx), dbos.WithFilterWorkflowIDs(id),
		dbos.WithFilterLoadInput(loadInput), dbos.WithFilterLoadOutput(false))
	if err != nil {
		return dbos.WorkflowStatus{}, queueError(err)
	}
	if len(rows) == 0 {
		return dbos.WorkflowStatus{}, models.ErrNotFound
	}
	return rows[0], nil
}

func (a agentQueue) list(ctx context.Context, attributes map[string]any, input bool) ([]dbos.WorkflowStatus, error) {
	rows, err := dbos.ListWorkflows(a.client(ctx),
		dbos.WithFilterApplicationName(a.app), dbos.WithFilterName(workflowName),
		dbos.WithFilterAttributes(attributes), dbos.WithFilterLoadInput(input), dbos.WithFilterLoadOutput(false))
	if err != nil {
		return nil, queueError(err)
	}
	return rows, nil
}

func (a agentQueue) mark(ctx context.Context, id, lifecycle string) error {
	return queueError(dbos.SetWorkflowAttributes(a.client(ctx), id,
		map[string]any{"lifecycle": lifecycle}, dbos.WithMergeAttributes()))
}

func (a agentQueue) result(ctx context.Context, id string) (json.RawMessage, error) {
	handle, err := dbos.RetrieveWorkflow[json.RawMessage](a.client(ctx), id)
	if err != nil {
		return nil, queueError(err)
	}
	data, err := handle.GetResult()
	return data, queueError(err)
}

func (a agentQueue) stream(ctx context.Context, id string, offset int) ([]json.RawMessage, error) {
	data, _, err := dbos.ReadStream[json.RawMessage](a.client(ctx), id, streamName,
		dbos.WithReadStreamSnapshot(), dbos.WithReadStreamFromOffset(offset))
	return data, queueError(err)
}

func (a agentQueue) enqueue(ctx context.Context, tx pgx.Tx, id, conversationID, owner, query string, runNumber int64, history []json.RawMessage) error {
	_, err := dbos.Enqueue[json.RawMessage](a.client(ctx), a.name, workflowName,
		dbos.PortableWorkflowArgs{
			PositionalArgs: []any{query, history, conversationID, runNumber},
			NamedArgs:      map[string]any{},
		},
		dbos.WithEnqueueTransaction(tx), dbos.WithEnqueueApplicationName(a.app),
		dbos.WithEnqueueWorkflowID(id), dbos.WithEnqueueWorkflowIDReusePolicy(dbos.WorkflowIDReusePolicyReject),
		dbos.WithEnqueueAttributes(map[string]any{
			"conversation_id": conversationID,
			"owner_id":        owner,
			"run_number":      runNumber,
			"lifecycle":       active,
		}))
	return queueError(err)
}

func (a agentQueue) lock(ctx context.Context, conversationID, runID string, fn func(pgx.Tx) error) error {
	tx, err := a.pool.Begin(ctx)
	if err != nil {
		return queueError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// A later request waits for the DBOS transaction even if its caller lost the commit response.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(1, hashtext($1))", conversationID); err != nil {
		return queueError(err)
	}
	if runID != "" {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(2, hashtext($1))", runID); err != nil {
			return queueError(err)
		}
	}
	if err := fn(tx); err != nil {
		return err
	}
	return queueError(tx.Commit(ctx))
}

func queueError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", models.ErrUnavailable, err)
}

func lifecycleOf(row dbos.WorkflowStatus) string {
	value, _ := row.Attributes["lifecycle"].(string)
	return value
}

func runNumberOf(row dbos.WorkflowStatus) int64 {
	number, _ := row.Attributes["run_number"].(float64)
	return int64(number)
}

func workflowQuery(row dbos.WorkflowStatus, conversationID string) (string, bool) {
	input, _ := row.Input.(map[string]any)
	args, _ := input["positionalArgs"].([]any)
	if len(args) != 4 {
		return "", false
	}
	query, ok := args[0].(string)
	return query, ok && args[2] == conversationID && args[3] == row.Attributes["run_number"]
}

func (a agentQueue) belongs(row dbos.WorkflowStatus, conversationID, owner string) bool {
	return row.ApplicationName == a.app && row.Name == workflowName &&
		row.Attributes["conversation_id"] == conversationID && row.Attributes["owner_id"] == owner &&
		runNumberOf(row) > 0
}
