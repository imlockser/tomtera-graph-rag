# Ingestion

Ingestion runs as three independent commands before retrieval. See the [ingest guide](../services/ingest/README.md) for setup and commands.

- **Download documents.** The downloader searches PubMed Central Open Access, validates licensed PDFs, and records the sources and checksums in a local manifest.
- **Index entities.** RDFLib reads the shared OWL file. Classes and named individuals are embedded from their labels, aliases, descriptions, types, and relationships. Qdrant stores the dense vectors along with the IRIs and predicates.
- **Index documents.** Docling extracts text and tables and splits them into contextualized chunks. Each chunk retains the original page numbers and normalized bounding boxes. Qdrant stores the provenance with dense and BM25 search data. S3 stores the original PDF under a key derived from its version-specific document ID.

Ingest and MCP use the same ontology and LiteLLM embedding model. Re-running indexing on the same inputs upserts the same IDs. A changed PDF receives a new ID so passages still point to the correct version.
