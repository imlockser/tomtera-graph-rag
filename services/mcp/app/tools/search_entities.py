from typing import Annotated, Any

from fastmcp.tools import ToolResult
from pydantic import PositiveInt, StringConstraints

from ..app import mcp
from ..providers.embedder import embedder
from ..providers.qdrant import qdrant_search


def predicate_labels(predicates: list[dict[str, Any]]) -> str:
    return (
        ", ".join(f"{item['label']} <{item['iri']}>" for item in predicates) or "None"
    )


@mcp.tool(output_schema=None)
async def search_entities(
    queries: list[
        Annotated[str, StringConstraints(strip_whitespace=True, min_length=1)]
    ],
    top_k: PositiveInt = 3,
) -> ToolResult:
    """Find candidate ontology classes and individuals by names or descriptions. Select the relevant IRI before querying the graph."""

    if not queries:
        return ToolResult(content="No queries provided.")

    responses = await qdrant_search.search_entities(
        await embedder.embed(queries), top_k
    )
    sections = []
    for query, points in zip(queries, responses, strict=True):
        lines = [f"Query: {query}"]
        if not points:
            lines.append("No matches found.")
        for point in points:
            entity = point.payload or {}
            lines.extend(
                [
                    f"- {entity['label']} ({entity['type']}, score: {point.score:.2f})",
                    f"  IRI: {entity['iri']}",
                    f"  Outgoing: {predicate_labels(entity['outgoing_predicates'])}",
                    f"  Incoming: {predicate_labels(entity['incoming_predicates'])}",
                ]
            )
        sections.append("\n".join(lines))
    return ToolResult(content="\n\n".join(sections))
