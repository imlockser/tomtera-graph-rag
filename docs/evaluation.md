# Evaluation

The agent's MLflow evaluation uses 20 English questions, five per retrieval route. The routes cover passage search, graph lookup, passage search followed by graph lookup, and graph lookup followed by passage search.

The reference facts come from the shared ontology and indexed PDFs. Each case records expected facts, sources, entities, and tools as applicable. MLflow scores the answer and checks the expected tool-call order against the trace. When a score drops, inspecting the trace shows whether retrieval ran, which sources were returned, and how the agent used them.

See the [agent guide](../services/agent/README.md#graphrag-evaluation) for dataset registration and evaluation commands.
