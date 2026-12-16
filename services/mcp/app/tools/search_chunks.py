from collections import defaultdict
from typing import Annotated
from uuid import UUID

from fastmcp.tools import ToolResult
from pydantic import BaseModel, PositiveInt, StringConstraints

from ..app import mcp
from ..providers.embedder import embedder
from ..providers.qdrant import qdrant_search
from .types import ArtifactOutput, ToolMeta


class Location(BaseModel):
    page: PositiveInt
    bbox: tuple[float, float, float, float]


class Provenance(BaseModel):
    document_id: UUID
    document_title: str
    locations: list[Location]


class ChunkMatch(BaseModel):
    text: str
    score: float
    provenance: Provenance


@mcp.tool(meta=ToolMeta(artifact_output=ArtifactOutput(kind="document")).to_dict())
async def search_chunks(
    query: Annotated[str, StringConstraints(strip_whitespace=True, min_length=1)],
    top_k: PositiveInt = 10,
) -> ToolResult:
    """Find passages in source PDFs and return the most relevant chunks grouped by document."""

    [vector] = await embedder.embed(query)
    points = await qdrant_search.search_chunks(query, vector, top_k)
    documents: dict[UUID, list[ChunkMatch]] = defaultdict(list)
    for point in sorted(points, key=lambda match: match.score, reverse=True):
        chunk = ChunkMatch.model_validate(
            {**(point.payload or {}), "score": point.score}
        )
        documents[chunk.provenance.document_id].append(chunk)

    sections = []
    for chunks in documents.values():
        lines = [f"# {chunks[0].provenance.document_title}"]
        for chunk in chunks:
            pages = sorted({location.page for location in chunk.provenance.locations})
            page_label = (
                ("Page " if len(pages) == 1 else "Pages ") + ", ".join(map(str, pages))
                if pages
                else "Page unavailable"
            )
            lines.append(f"[{page_label} | Score: {chunk.score:.2f}]\n{chunk.text}")
        sections.append("\n\n".join(lines))

    return ToolResult(
        content="\n\n".join(sections) or "No matches found.",
        structured_content={
            "chunks": [
                chunk.model_dump(mode="json")
                for chunks in documents.values()
                for chunk in chunks
            ]
        },
    )
