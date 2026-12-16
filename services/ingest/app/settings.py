from pathlib import Path
from typing import Annotated, Literal

from pydantic import Field, PositiveFloat, PositiveInt, SecretStr
from pydantic_settings import BaseSettings, SettingsConfigDict

ROOT_DIRECTORY = Path(__file__).resolve().parents[3]
ENV_DIRECTORY = ROOT_DIRECTORY / "env"
DOCUMENT_DIRECTORY = ROOT_DIRECTORY / "services" / "ingest" / "data" / "documents"


class IngestSettings(BaseSettings):
    model_config = SettingsConfigDict(
        env_file=ENV_DIRECTORY / "ingest.env", env_file_encoding="utf-8", extra="ignore"
    )

    litellm_base_url: str
    litellm_api_key: SecretStr
    embedding_model: str
    embedding_dimensions: PositiveInt
    embedding_batch_size: PositiveInt = 32
    embedding_concurrency: PositiveInt = 4
    embedding_tokenizer: str = "BAAI/bge-m3"

    qdrant_url: str
    qdrant_entities_collection: str = "entities"
    qdrant_chunks_collection: str = "chunks"

    bm25_k: PositiveFloat = 1.2
    bm25_b: Annotated[float, Field(ge=0, le=1)] = 0.75
    bm25_avg_len: PositiveFloat = 256

    ontology_path: Path = (
        ROOT_DIRECTORY / "services" / "ingest" / "history_of_medicine_v2.ttl"
    )
    docling_device: Literal["mps", "cpu"] = "mps"
    download_concurrency: PositiveInt = 8


class S3Settings(BaseSettings):
    model_config = SettingsConfigDict(
        env_file=(ENV_DIRECTORY / "agent.env", ENV_DIRECTORY / "ingest.env"),
        env_file_encoding="utf-8",
        extra="ignore",
    )

    aws_access_key_id: str
    aws_secret_access_key: SecretStr
    aws_region: str = "us-east-1"
    s3_bucket: str
    s3_endpoint_url: str


ingest_settings = IngestSettings.model_validate({})
