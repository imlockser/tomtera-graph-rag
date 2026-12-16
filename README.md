# Tomtera GraphRAG

Tomtera is a local chat app with an MCP-enabled agent and a history-of-medicine knowledge base. The agent can search the shared OWL ontology and a PMC Open Access corpus, and the chat can open cited PDF passages with highlights. The API uses a single local user and has no authentication.

See the [architecture overview](docs/README.md) for component responsibilities and how data flows through the app.

## Run locally

Requires Docker Compose, Go 1.27.4+, Goose, Python 3.14+, uv, Node.js 22.18+ (22.x) or 24.12+, and pnpm.

1. Copy the environment templates. Replace placeholders, keeping shared PostgreSQL credentials, S3 credentials, and bucket names consistent across files.

   ```sh
   for example in env/*.env.example; do
     target="${example%.example}"
     [ -e "$target" ] || cp "$example" "$target"
   done
   [ -e frontend/.env.local ] || cp frontend/.env.example frontend/.env.local
   ```

2. Start PostgreSQL, SeaweedFS, Qdrant, LiteLLM, and MLflow. SeaweedFS creates the `storage` bucket from `S3_BUCKET`.

   ```sh
   docker compose up --wait
   ```

3. Open the [LiteLLM UI](http://localhost:4000/ui). Sign in as `admin` with `LITELLM_MASTER_KEY` and add a model that supports the Responses API and tool calls. Set `LLM_MODEL` in `env/agent.env` to its LiteLLM model name and `LITELLM_API_KEY` to a key with access to the model and MCP server. [LiteLLM quickstart](https://docs.litellm.ai/docs/proxy/docker_quick_start)

   Leave `LLM_REASONING_EFFORT` empty unless you want to set the reasoning effort and your model supports it.

4. Apply the backend and DBOS migrations, register the MLflow prompts under `dev`, and install the frontend dependencies.

   ```sh
   (cd services/backend && goose -env ../../env/backend.env up)
   (cd services/agent && uv run python -c "from dbos import DBOS; from app.settings import agent_settings; DBOS.migrate(agent_settings.system_database_url)")
   (cd services/agent && uv run -m scripts.seed_prompts)
   pnpm --dir frontend install --frozen-lockfile
   ```

5. Start the frontend, backend, MCP server, and agent.

   ```sh
   ./dev.sh
   ```

6. In LiteLLM, add the running MCP server with **Streamable HTTP** transport. Use an address reachable from the LiteLLM container, such as `http://host.docker.internal:8000/mcp` on Docker Desktop. If the server has a tool allowlist, include `search_entities`, `query_graph`, and `search_chunks`. Open the [chat](http://localhost:5173) and send a message. [LiteLLM MCP setup](https://docs.litellm.ai/docs/mcp)

To change a host port, set its `*_HOST_PORT` variable from `compose.yaml` in the root `.env` and update any matching host-side settings in `env/`.

## GraphRAG

Configure the same LiteLLM embedding model in `env/ingest.env` and `env/mcp.env`. Follow the [ingest guide](services/ingest/README.md) to index the [shared ontology](services/ingest/history_of_medicine_v2.ttl), download and index a small PDF sample, and verify highlights before indexing the full corpus. See the [MCP guide](services/mcp/README.md) for the available tools.

## Evaluation

The [agent guide](services/agent/README.md#graphrag-evaluation) shows how to register and run the 20-question GraphRAG evaluation after ingestion. The source questions and expected facts live in `services/agent/evals/graphrag.py`. Configure the MLflow Gateway endpoint `judge` before running the evaluation with the default settings.

Downloaded PDFs and their manifest stay under `services/ingest/data/`. Evaluation datasets and results live in MLflow. Keep local exports under `services/agent/evals/data/` so they stay out of version control.
