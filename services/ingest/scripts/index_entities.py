from uuid import NAMESPACE_URL, uuid5

from qdrant_client import models

from app.indexing import embedding_batches
from app.ontology import read_entities
from app.providers.embedder import embedder
from app.providers.qdrant import qdrant_writer
from app.settings import ingest_settings


def main() -> None:
    entries = read_entities(ingest_settings.ontology_path)
    if not entries:
        raise ValueError(
            f"No OWL classes or named individuals in {ingest_settings.ontology_path}"
        )

    embedder.setup()
    try:
        qdrant_writer.setup(collection=ingest_settings.qdrant_entities_collection)
        qdrant_writer.ensure_collection(hybrid=False)
        for batch in embedding_batches(
            [entity for entity, _ in entries], [text for _, text in entries]
        ):
            qdrant_writer.upsert(
                [
                    models.PointStruct(
                        id=str(uuid5(NAMESPACE_URL, entity["iri"])),
                        vector={"dense": vector},
                        payload=dict(entity),
                    )
                    for entity, vector in batch
                ]
            )
    finally:
        qdrant_writer.close()
        embedder.close()
    print(f"Indexed {len(entries)} entities.")


if __name__ == "__main__":
    main()
