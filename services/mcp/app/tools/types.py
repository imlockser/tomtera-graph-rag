from typing import Any, Literal

from pydantic import BaseModel, ConfigDict, Field

type ArtifactKind = Literal["table", "chart", "document", "unknown"]


class ArtifactInput(BaseModel):
    model_config = ConfigDict(extra="forbid")

    kind: Literal["table"]


class ArtifactOutput(BaseModel):
    model_config = ConfigDict(extra="forbid")

    kind: ArtifactKind
    path: str | None = None


class ToolMeta(BaseModel):
    artifact_inputs: dict[str, ArtifactInput] = Field(default_factory=dict)
    artifact_output: ArtifactOutput | None = None

    def to_dict(self) -> dict[str, Any]:
        return self.model_dump(mode="json", exclude_defaults=True)
