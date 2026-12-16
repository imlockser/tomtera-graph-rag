from qdrant_client import AsyncQdrantClient, models

from ..settings import mcp_settings


class QdrantSearch:
    def __init__(self) -> None:
        self._client: AsyncQdrantClient | None = None

    def setup(self, url: str = mcp_settings.qdrant_url) -> None:
        self._client = AsyncQdrantClient(url=url)

    async def close(self) -> None:
        if self._client is not None:
            await self._client.close()
            self._client = None

    @property
    def client(self) -> AsyncQdrantClient:
        if self._client is None:
            raise RuntimeError("QdrantSearch is not initialized. Call setup() first.")
        return self._client

    async def search_entities(
        self, vectors: list[list[float]], top_k: int
    ) -> list[list[models.ScoredPoint]]:
        responses = await self.client.query_batch_points(
            collection_name=mcp_settings.qdrant_entities_collection,
            requests=[
                models.QueryRequest(
                    query=vector,
                    using="dense",
                    limit=top_k,
                    score_threshold=mcp_settings.entity_score_threshold,
                    with_payload=True,
                )
                for vector in vectors
            ],
        )

        return [response.points for response in responses]

    async def search_chunks(
        self, query: str, vector: list[float], top_k: int
    ) -> list[models.ScoredPoint]:
        collection = mcp_settings.qdrant_chunks_collection
        result = await self.client.query_points(
            collection_name=collection,
            prefetch=[
                models.Prefetch(query=vector, using="dense", limit=top_k),
                models.Prefetch(
                    query=models.Document(text=query, model="qdrant/bm25"),
                    using="bm25",
                    limit=top_k,
                ),
            ],
            query=models.FusionQuery(fusion=models.Fusion.RRF),
            limit=top_k,
            with_payload=["text", "provenance"],
        )
        if not result.points:
            return []

        # RRF orders candidates by rank; use cosine to reject weak matches.
        accepted = await self.client.query_points(
            collection_name=collection,
            query=vector,
            using="dense",
            query_filter=models.Filter(
                must=[
                    models.HasIdCondition(has_id=[point.id for point in result.points])
                ]
            ),
            limit=len(result.points),
            score_threshold=mcp_settings.chunk_dense_score_threshold,
            with_payload=False,
        )
        accepted_ids = {point.id for point in accepted.points}
        return [point for point in result.points if point.id in accepted_ids]


qdrant_search = QdrantSearch()
