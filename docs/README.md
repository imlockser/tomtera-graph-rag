# Architecture

Tomtera connects a browser chat to a model that can look up facts in a history-of-medicine knowledge base. Ingestion prepares that knowledge base independently of chat requests.

```mermaid
flowchart LR
    Web["Vue chat"] -->|HTTP requests| API["Go API"]
    API -->|SSE events and PDF streams| Web
    API -->|Enqueue runs and read events| DB[("PostgreSQL / DBOS")]
    Agent["Python agent"] <-->|Workflow state and events| DB
    Agent -->|Model requests and MCP calls| Proxy["LiteLLM"]
    Proxy --> Model["LLM"]
    Proxy --> MCP["MCP server"]
    Agent -->|Prompts and traces| MLflow
    MCP -->|Read| Qdrant[("Qdrant")]
    Ingest -->|Index| Qdrant
    Ingest -->|Original PDFs| S3[("S3 / SeaweedFS")]
    Agent -->|Artifacts| S3
    API -->|Read artifacts and PDFs| S3
```

Docker Compose runs PostgreSQL, SeaweedFS, Qdrant, LiteLLM, and MLflow. The chat, API, agent, and MCP server run on the host. See the [local setup](../README.md#run-locally).

- [Frontend](frontend.md) for chat, live activity, and artifact rendering.
- [Backend](backend.md) for conversations, workflow dispatch, and streaming.
- [Agent](agent.md) for the model loop, tools, and artifacts.
- [MCP and GraphRAG](graphrag.md) for ontology and passage retrieval.
- [Ingestion](ingest.md) for building the searchable collections.
- [Evaluation](evaluation.md) for the MLflow dataset and how to read results.
