# Agent

The Python agent runs chat turns as DBOS workflows. At the start of a turn it discovers MCP tools through LiteLLM and combines them with local tools. It builds the system prompt from MLflow prompts and sends it with the conversation context to the model through LiteLLM.

In each round, the model can answer or request tools. The agent executes those calls and gives their text results back to the model for the next round. The round limit gives the model a final opportunity to answer with the information it has. The workflow emits text and tool events for the UI, and MLflow records traces of model and tool calls.

Tool metadata declares supported artifact inputs and outputs. The agent persists structured artifacts in S3 and emits a reference for the UI. For document results, the model receives passage text and page labels, while the artifact carries the data needed to open and highlight a PDF.
