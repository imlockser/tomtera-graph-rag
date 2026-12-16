from collections.abc import Sequence

from qdrant_client import QdrantClient, models

from ..settings import ingest_settings


class QdrantWriter:
    def __init__(self) -> None:
        self._client: QdrantClient | None = None
        self._collection = ""

    def setup(
        self,
        url: str = ingest_settings.qdrant_url,
        collection: str = ingest_settings.qdrant_chunks_collection,
    ) -> None:
        if self._client is not None:
            raise RuntimeError("QdrantWriter is already initialized.")
        self._client = QdrantClient(url=url)
        self._collection = collection

    def close(self) -> None:
        if self._client is not None:
            self._client.close()
            self._client = None
            self._collection = ""

    @property
    def client(self) -> QdrantClient:
        if self._client is None:
            raise RuntimeError("QdrantWriter is not initialized. Call setup() first.")
        return self._client

    @property
    def collection(self) -> str:
        if not self._collection:
            raise RuntimeError("QdrantWriter has no collection. Call setup() first.")
        return self._collection

    def ensure_collection(
        self,
        dimensions: int = ingest_settings.embedding_dimensions,
        *,
        hybrid: bool = True,
    ) -> None:
        client = self.client
        collection = self.collection
        if not client.collection_exists(collection):
            client.create_collection(
                collection_name=collection,
                vectors_config={
                    "dense": models.VectorParams(
                        size=dimensions, distance=models.Distance.COSINE
                    )
                },
                sparse_vectors_config={
                    "bm25": models.SparseVectorParams(modifier=models.Modifier.IDF)
                }
                if hybrid
                else None,
            )
            return

        params = client.get_collection(collection).config.params
        dense = (
            params.vectors.get("dense") if isinstance(params.vectors, dict) else None
        )
        bm25 = (params.sparse_vectors or {}).get("bm25")
        if (
            dense is None
            or dense.size != dimensions
            or dense.distance != models.Distance.COSINE
            or (hybrid and (bm25 is None or bm25.modifier != models.Modifier.IDF))
            or (not hybrid and params.sparse_vectors)
        ):
            sparse = " and a bm25 sparse vector with IDF" if hybrid else " only"
            raise RuntimeError(
                f"Collection {collection!r} requires a dense cosine vector of size "
                f"{dimensions}{sparse}."
            )

    def upsert(self, points: Sequence[models.PointStruct]) -> models.UpdateResult:
        return self.client.upsert(
            collection_name=self.collection, points=points, wait=True
        )


qdrant_writer = QdrantWriter()
