from uuid import UUID

from pydantic import BaseModel


class Location(BaseModel):
    page: int
    bbox: tuple[float, float, float, float]


class Provenance(BaseModel):
    document_id: UUID
    document_title: str
    locations: list[Location]


class Chunk(BaseModel):
    id: UUID
    text: str
    headings: list[str]
    provenance: Provenance
