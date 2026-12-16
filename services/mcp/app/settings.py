from pathlib import Path
from typing import Annotated

from pydantic import Field, PositiveInt, SecretStr
from pydantic_settings import (
    BaseSettings,
    PydanticBaseSettingsSource,
    SettingsConfigDict,
)

ROOT_DIRECTORY = Path(__file__).resolve().parents[3]
ENV_DIRECTORY = ROOT_DIRECTORY / "env"


class MCPSettings(BaseSettings):
    model_config = SettingsConfigDict(
        env_file=ENV_DIRECTORY / "mcp.env", env_file_encoding="utf-8", extra="ignore"
    )

    litellm_base_url: str
    litellm_api_key: SecretStr
    embedding_model: str
    embedding_batch_size: PositiveInt

    qdrant_url: str
    qdrant_entities_collection: str = "entities"
    qdrant_chunks_collection: str = "chunks"
    entity_score_threshold: Annotated[float, Field(ge=-1, le=1)] = 0.45
    chunk_dense_score_threshold: Annotated[float, Field(ge=-1, le=1)] = 0.55
    ontology_path: Path = (
        ROOT_DIRECTORY / "services" / "ingest" / "history_of_medicine_v2.ttl"
    )

    @classmethod
    def settings_customise_sources(
        cls,
        settings_cls: type[BaseSettings],
        init_settings: PydanticBaseSettingsSource,
        env_settings: PydanticBaseSettingsSource,
        dotenv_settings: PydanticBaseSettingsSource,
        file_secret_settings: PydanticBaseSettingsSource,
    ) -> tuple[PydanticBaseSettingsSource, ...]:
        return init_settings, dotenv_settings


mcp_settings = MCPSettings.model_validate({})
