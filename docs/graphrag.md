# MCP and GraphRAG

The MCP server exposes the knowledge base through three tools. It loads the shared OWL ontology into RDFLib once at startup and uses Qdrant for retrieval. The agent chooses the tools and their order based on the question.

```mermaid
flowchart LR
    Agent["Agent"] <-->|MCP via LiteLLM| Tools["Retrieval tools"]
    Tools --> Entities["search_entities"]
    Tools --> Graph["query_graph"]
    Tools --> Chunks["search_chunks"]
    Entities -->|Dense entity lookup| Q[("Qdrant")]
    Graph -->|Read-only SPARQL| RDF["OWL in RDFLib"]
    Chunks -->|Dense and BM25 passage lookup| Q
```

- **`search_entities`** finds candidate OWL classes and individuals by meaning. It returns their IRIs and available predicates so the agent can build a graph query, including when a name has aliases or is ambiguous.
- **`query_graph`** returns facts and relationships through local, read-only SPARQL. SELECT returns CSV, ASK returns a boolean, and CONSTRUCT or DESCRIBE returns Turtle.
- **`search_chunks`** finds evidence in indexed PDFs. Qdrant combines dense and BM25 rankings with reciprocal rank fusion (RRF). MCP checks the dense cosine similarity of those candidates against `CHUNK_DENSE_SCORE_THRESHOLD` (default `0.55`). The displayed score is the RRF ranking score. Matching passages go to the model and their provenance goes into a document artifact.

A passage can reveal a name that the agent then checks in the graph. A graph result can also provide the exact people, events, or terminology to use in a follow-up passage search.
