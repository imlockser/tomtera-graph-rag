#!/usr/bin/env bash

cd "$(dirname "$0")" || exit 1

trap 'kill $(jobs -pr) 2>/dev/null; wait; exit 0' SIGINT SIGTERM

(cd frontend && exec pnpm dev --port 5173 --strictPort) &
(cd services/backend && exec go run ./cmd/server) &
(cd services/mcp && exec uv run -m app.server) &
(cd services/agent && exec uv run -m app.main) &

wait
