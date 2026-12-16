# Backend

Go HTTP API for conversations, agent runs, and artifacts. Follow the [local setup](../../README.md#run-locally) before starting it.

```sh
goose -env ../../env/backend.env up
go run ./cmd/server
```

The first command applies the database migrations. The API listens on port 8080 by default.

## Tests

Run from `services/backend`.

- `make test-unit` runs unit tests.
- `make test-component` runs component tests.
- `make test-integration` runs PostgreSQL integration tests.
- `make test-e2e` runs end-to-end tests.
- `make test-all` runs the full suite.

Integration and end-to-end tests start PostgreSQL in Docker.
