# Ingest

The ingest service indexes the shared history-of-medicine ontology and a local PMC Open Access PDF corpus. It uses RDFLib, Docling, LiteLLM, Qdrant, and S3. Run the scripts from this directory.

## Setup

Install Python 3.14 and `uv`, then run `uv sync --locked`. Copy `../../env/ingest.env.example` to `../../env/ingest.env` and configure it for the running local infrastructure.

- LiteLLM must expose the same embedding model to ingest and MCP. Set `EMBEDDING_DIMENSIONS` to its actual vector size and `EMBEDDING_TOKENIZER` to the matching Hugging Face tokenizer. The defaults in the template match BGE-M3.
- Start Qdrant and SeaweedFS using the root Compose setup. Ingest and MCP must use the same collection names and the backend must use the same S3 bucket. Ingest uses the S3 values from `agent.env` unless they are set in `ingest.env` or the process environment.
- On Apple Silicon use native arm64 Python and run ingestion on macOS with `DOCLING_DEVICE=mps`. Confirm that `uv run python -c 'import torch; print(torch.backends.mps.is_available())'` prints `True`. The first run downloads Docling models and the embedding tokenizer. Set `DOCLING_DEVICE=cpu` to run on a host without MPS. OCR is disabled for this text-layer corpus.

## Run

Download and index a few documents first so you can verify the highlights against the original PDF.

```sh
uv run -m scripts.download_documents --limit 3
uv run -m scripts.index_entities
uv run -m scripts.index_documents --limit 3
```

For the full corpus, run the downloader and PDF indexer without `--limit`. The downloader targets about 80 licensed documents from PMC ESearch and the PMC Open Access cloud dataset. It stores source metadata and checksums in `manifest.json` and skips PDFs without usable embedded text in the first five pages. Use `--concurrency` or export `DOWNLOAD_CONCURRENCY` to change download parallelism. Export `NCBI_EMAIL` to include a contact address in ESearch requests. Both PDF commands accept `--directory` to use a different local corpus. A manually supplied PDF with no extractable text fails indexing. Entity indexing reads [history_of_medicine_v2.ttl](history_of_medicine_v2.ttl) in this directory by default. If you override `ONTOLOGY_PATH`, point ingest and MCP to the same file.

Re-running the downloader reuses valid local files. Re-running indexing upserts the same entity and chunk IDs for identical inputs, and uploads each PDF under its stable version-specific S3 key. A changed PDF receives a new document ID. Indexing keeps earlier document versions and does not prune deleted source files. A failed batch can be retried by running the same command again.
