# Backend

The Go API manages conversations and turns in PostgreSQL. It loads recent conversation history when starting a run, enqueues the agent workflow through DBOS, and relays workflow events to the browser over SSE. Completed turns are available through the history API.

The API retrieves saved artifacts from S3-compatible storage. The document endpoint, `GET /api/documents/{document_id}`, streams the original PDF from S3 and supports byte ranges for the viewer. The current app uses a single local user identity.
