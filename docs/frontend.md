# Frontend

The Vue app keeps chat and run state in Pinia. It sends prompts to the backend and consumes server-sent events (SSE) to render the answer and tool activity as the turn progresses. Conversation history comes from the same API.

Artifact renderers display tables, charts, JSON, and document excerpts. A document artifact contains passages, page numbers, scores, and highlight coordinates. Opening a passage starts PDF.js with the backend document URL. PDF.js renders the requested page, maps the normalized bounding boxes onto it, and releases the document when the viewer closes. The conversation stores artifact metadata and excerpts, with PDF bytes fetched on demand.
