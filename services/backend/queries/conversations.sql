-- name: CreateConversation :exec
INSERT INTO conversations (id, owner_id, title) VALUES ($1, $2, $3)
ON CONFLICT (id) DO NOTHING;

-- name: ListConversations :many
SELECT * FROM conversations WHERE owner_id = $1 ORDER BY updated_at DESC, id;

-- name: GetConversation :one
SELECT * FROM conversations WHERE id = $1 AND owner_id = $2;

-- name: LockConversation :one
SELECT * FROM conversations WHERE id = $1 AND owner_id = $2 FOR UPDATE;

-- name: RenameConversation :one
UPDATE conversations SET title = $3, updated_at = now()
WHERE id = $1 AND owner_id = $2 RETURNING *;

-- name: DeleteConversation :exec
DELETE FROM conversations WHERE id = $1 AND owner_id = $2;

-- name: ReserveRunNumber :one
UPDATE conversations
SET last_run_number = last_run_number + 1
WHERE id = $1
RETURNING last_run_number;

-- name: ListTurns :many
SELECT id, run_number, (data - 'output')::jsonb AS data, created_at
FROM turns WHERE conversation_id = $1 ORDER BY run_number;

-- name: GetTurnCompletion :one
SELECT jsonb_build_object(
    'usage', data->'usage',
    'rounds', data->'rounds',
    'duration_sec', data->'duration_sec'
)::jsonb AS event_data
FROM turns WHERE conversation_id = $1 AND id = $2;

-- name: GetTurn :one
SELECT * FROM turns WHERE conversation_id = $1 AND id = $2;

-- name: ListHistory :many
SELECT output FROM (
    SELECT (data->'output')::jsonb AS output, run_number FROM turns
    WHERE conversation_id = $1
    ORDER BY run_number DESC
    LIMIT sqlc.arg(history_turn_limit)::bigint
) AS recent_turns
ORDER BY run_number;

-- name: SaveTurn :exec
WITH inserted AS (
    INSERT INTO turns (id, conversation_id, run_number, data)
    VALUES ($1, $2, $3, $4)
    ON CONFLICT (id) DO NOTHING
    RETURNING conversation_id
)
UPDATE conversations SET updated_at = now()
FROM inserted WHERE conversations.id = inserted.conversation_id;
