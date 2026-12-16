# MCP server

Local MCP tools for the agent. Prepare `env/mcp.env` as shown in the [local setup](../../README.md#run-locally).

```sh
uv run -m app.server
```

The server exposes `http://localhost:8000/mcp`.

## MCP Inspector

With the server running, open Inspector from `services/mcp` and select `local-mcp`.

```sh
pnpm dlx @modelcontextprotocol/inspector@2 --config ./mcp.json
```

Check the [Inspector v2 Node.js requirements](https://github.com/modelcontextprotocol/inspector#quick-start-development).

## GraphRAG tools

- `search_entities` retrieves candidate classes and individuals from the `entities` collection. Tune `ENTITY_SCORE_THRESHOLD` for the shared embedding model.
- `query_graph` runs local SPARQL on the repository ontology loaded at startup. It supports SELECT (CSV), ASK (boolean), and CONSTRUCT or DESCRIBE (Turtle). SPARQL updates, SERVICE, and FROM clauses are disabled.
- `search_chunks` fuses dense and BM25 retrieval in the `chunks` collection and returns PDF provenance as a document artifact. It keeps RRF ordering and rejects passages below `CHUNK_DENSE_SCORE_THRESHOLD` (cosine, default `0.55` for BGE-M3). Recalibrate the threshold if the embedding model or corpus changes.

Run the ingest commands in the [ingest guide](../ingest/README.md) to populate the Qdrant collections. Use the same embedding model, collection names, and ontology file in both services.
