import argparse
import hashlib
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from uuid import NAMESPACE_URL, UUID, uuid5

from pydantic import BaseModel

from app.documents import pdf_chunker, pdf_chunks, pdf_converter
from app.indexing import index_chunks
from app.providers.embedder import embedder
from app.providers.qdrant import qdrant_writer
from app.providers.s3 import S3Writer
from app.settings import DOCUMENT_DIRECTORY, ingest_settings


class ManifestEntry(BaseModel):
    filename: str
    title: str


class Manifest(BaseModel):
    documents: list[ManifestEntry]


def document_sources(
    directory: Path, limit: int | None
) -> list[tuple[Path, UUID, str]]:
    directory = directory.resolve()
    manifest = directory / "manifest.json"
    entries = (
        Manifest.model_validate_json(manifest.read_bytes()).documents
        if manifest.is_file()
        else [
            ManifestEntry(filename=path.name, title=path.stem)
            for path in sorted(directory.glob("*.pdf"))
        ]
    )
    documents = {}
    for entry in entries:
        path = (directory / entry.filename).resolve()
        if not path.is_relative_to(directory) or path.suffix.lower() != ".pdf":
            raise ValueError(f"Invalid PDF filename: {entry.filename!r}")
        with path.open("rb") as source:
            digest = hashlib.file_digest(source, "sha256").hexdigest()
        document_id = uuid5(NAMESPACE_URL, f"urn:sha256:{digest}")
        documents.setdefault(document_id, (path, document_id, entry.title))
        if limit is not None and len(documents) == limit:
            break

    if not documents:
        raise ValueError(f"No PDFs found in {directory}")
    return list(documents.values())


def main() -> None:
    parser = argparse.ArgumentParser(
        description="Index PDFs from a local document directory."
    )
    parser.add_argument("--directory", type=Path, default=DOCUMENT_DIRECTORY)
    parser.add_argument("--limit", type=int)
    args = parser.parse_args()
    if args.limit is not None and args.limit <= 0:
        parser.error("--limit must be positive")

    documents = document_sources(args.directory, args.limit)
    converter = pdf_converter()
    chunker = pdf_chunker()
    s3 = S3Writer()
    try:
        embedder.setup()
        qdrant_writer.setup()
        qdrant_writer.ensure_collection()
        with ThreadPoolExecutor(
            max_workers=ingest_settings.download_concurrency
        ) as uploads:
            uploads_by_id = {
                document_id: uploads.submit(s3.upload, path, document_id)
                for path, document_id, _ in documents
            }
            for path, document_id, title in documents:
                chunks, contextualized = pdf_chunks(
                    path, document_id, title, converter, chunker
                )
                uploads_by_id[document_id].result()
                count = index_chunks(chunks, contextualized)
                print(f"Indexed {count} chunks from {path.name}.", flush=True)
    finally:
        qdrant_writer.close()
        embedder.close()
        s3.close()


if __name__ == "__main__":
    main()
