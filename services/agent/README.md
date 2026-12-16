# Agent

Python Harness and DBOS worker. Start the infrastructure and configure LiteLLM as shown in the [local setup](../../README.md#run-locally).

```sh
uv run -m scripts.seed_prompts
uv run -m app.main
```

The first command registers the starting prompts in MLflow under `dev`. The second starts the worker.

## GraphRAG evaluation

Populate the GraphRAG collections using the [ingest guide](../ingest/README.md) and expose the GraphRAG tools through LiteLLM. From this directory, register the dataset and run the existing evaluation pipeline.

```sh
uv run -m evals.create_dataset --dataset tomtera-graphrag-v1
uv run -m evals.evaluate --dataset tomtera-graphrag-v1
```

The 20 English questions use the shared OWL and the indexed PMC corpus. MLflow checks the reference facts and the expected tool calls in order. The expected routes, sources, and entity IRIs are stored separately from the questions.
