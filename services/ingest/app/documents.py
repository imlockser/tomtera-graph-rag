from math import isfinite
from pathlib import Path
from uuid import UUID, uuid5

from docling.datamodel.accelerator_options import AcceleratorOptions
from docling.datamodel.base_models import InputFormat
from docling.datamodel.pipeline_options import PdfPipelineOptions
from docling.document_converter import DocumentConverter, PdfFormatOption
from docling_core.transforms.chunker.doc_chunk import DocChunk
from docling_core.transforms.chunker.hybrid_chunker import HybridChunker
from docling_core.transforms.chunker.tokenizer.huggingface import HuggingFaceTokenizer
from docling_core.types.doc.document import DoclingDocument
from docling_core.types.doc.items.node import DocItem, NodeItem
from docling_core.types.doc.items.picture.picture import PictureItem
from transformers import AutoTokenizer

from .models import Chunk, Location, Provenance
from .settings import ingest_settings


def pdf_converter() -> DocumentConverter:
    options = PdfPipelineOptions(
        accelerator_options=AcceleratorOptions(device=ingest_settings.docling_device),
        do_ocr=False,
        do_table_structure=True,
        generate_picture_images=False,
        do_picture_description=False,
    )
    return DocumentConverter(
        format_options={InputFormat.PDF: PdfFormatOption(pipeline_options=options)}
    )


def pdf_chunker() -> HybridChunker:
    tokenizer = HuggingFaceTokenizer(
        tokenizer=AutoTokenizer.from_pretrained(ingest_settings.embedding_tokenizer),
        max_tokens=512,
    )
    return HybridChunker(
        tokenizer=tokenizer, merge_peers=True, repeat_table_header=True
    )


def chunk_locations(document: DoclingDocument, items: list[DocItem]) -> list[Location]:
    locations = []
    seen = set()
    for item in items:
        for prov in item.prov:
            page = document.pages[prov.page_no]
            box = prov.bbox.to_top_left_origin(page.size.height).normalized(page.size)
            coordinates = box.as_tuple()
            if prov.page_no < 1 or not all(map(isfinite, coordinates)):
                continue
            bounds = tuple(min(1.0, max(0.0, value)) for value in coordinates)
            left, top, right, bottom = bounds
            if (prov.page_no, bounds) in seen or left >= right or top >= bottom:
                continue
            seen.add((prov.page_no, bounds))
            locations.append(
                Location(page=prov.page_no, bbox=(left, top, right, bottom))
            )
    return sorted(
        locations,
        key=lambda location: (location.page, location.bbox[1], location.bbox[0]),
    )


def pdf_chunks(
    path: Path,
    document_id: UUID,
    title: str,
    converter: DocumentConverter,
    chunker: HybridChunker,
) -> tuple[list[Chunk], list[str]]:
    document = converter.convert(path).document
    pictures = [
        item for item, _ in document.iterate_items() if isinstance(item, PictureItem)
    ]
    removed: dict[str, NodeItem] = {picture.self_ref: picture for picture in pictures}
    for picture in pictures:
        for caption in picture.captions:
            item = caption.resolve(document)
            removed[item.self_ref] = item
    document.delete_items(node_items=list(removed.values()))

    chunks = []
    contextualized = []
    for index, chunk in enumerate(chunker.chunk(dl_doc=document)):
        assert isinstance(chunk, DocChunk)
        locations = chunk_locations(document, chunk.meta.doc_items)
        if not locations or not chunk.text.strip():
            continue
        chunks.append(
            Chunk(
                id=uuid5(document_id, str(index)),
                text=chunk.text,
                headings=chunk.meta.headings or [],
                provenance=Provenance(
                    document_id=document_id, document_title=title, locations=locations
                ),
            )
        )
        contextualized.append(chunker.contextualize(chunk))
    if not chunks:
        raise ValueError(f"No text with PDF provenance in {path}")
    return chunks, contextualized
