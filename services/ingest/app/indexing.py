from collections.abc import Iterator
from concurrent.futures import ThreadPoolExecutor
from itertools import batched

from qdrant_client import models

from .models import Chunk
from .providers.embedder import embedder
from .providers.qdrant import qdrant_writer
from .settings import ingest_settings


def embedding_batches[T](
    items: list[T],
    texts: list[str],
) -> Iterator[list[tuple[T, list[float]]]]:
    with ThreadPoolExecutor(max_workers=ingest_settings.embedding_concurrency) as pool:
        batches = batched(
            zip(items, texts, strict=True), ingest_settings.embedding_batch_size
        )
        for group in batched(batches, ingest_settings.embedding_concurrency):
            pending = [
                pool.submit(embedder.embed, [text for _, text in batch])
                for batch in group
            ]
            for batch, future in zip(group, pending, strict=True):
                yield list(
                    zip((item for item, _ in batch), future.result(), strict=True)
                )


def index_chunks(chunks: list[Chunk], contextualized: list[str]) -> int:
    bm25_options = {
        "k": ingest_settings.bm25_k,
        "b": ingest_settings.bm25_b,
        "avg_len": ingest_settings.bm25_avg_len,
    }

    for batch in embedding_batches(chunks, contextualized):
        qdrant_writer.upsert(
            [
                models.PointStruct(
                    id=str(chunk.id),
                    vector={
                        "dense": vector,
                        "bm25": models.Document(
                            text=chunk.text, model="qdrant/bm25", options=bm25_options
                        ),
                    },
                    payload=chunk.model_dump(mode="json", exclude={"id"}),
                )
                for chunk, vector in batch
            ]
        )

    return len(chunks)
