import json
from pathlib import Path
from typing import Any

from fastmcp.client.client import CallToolResult
from jsonschema import Draft7Validator
from jsonschema.exceptions import best_match
from mcp.types import TextContent
from openai.types.responses import FunctionTool
from pydantic import BaseModel, ConfigDict, Field, ValidationError

_VEGA_LITE_VERSION = "6.5.0"
_SCHEMA = json.loads(
    Path(__file__)
    .with_name(f"vega-lite-{_VEGA_LITE_VERSION}.json")
    .read_text(encoding="utf-8")
)
Draft7Validator.check_schema(_SCHEMA)
_VALIDATOR = Draft7Validator(_SCHEMA)

# Config slots that accept url or href in Vega-Lite 6.5.0.
_MARK_CONFIGS = (
    "arc", "area", "bar", "circle", "geoshape", "image", "line", "mark",
    "point", "rect", "rule", "square", "text", "tick", "trail",
)


class PlotTableArgs(BaseModel):
    model_config = ConfigDict(extra="forbid", hide_input_in_errors=True)

    artifact_ref: str = Field(pattern=r"^r[1-9][0-9]*_a[1-9][0-9]*$")
    spec: dict[str, Any]


def _check_resource_properties(value: Any, path: str) -> None:
    if isinstance(value, dict):
        for key in ("url", "href"):
            if key in value:
                raise ValueError(f"{path}.{key}: resource URLs are not allowed.")


def _check_mark_resources(value: Any, path: str) -> None:
    _check_resource_properties(value, path)
    if isinstance(value, dict):
        for overlay in ("line", "point"):
            _check_resource_properties(value.get(overlay), f"{path}.{overlay}")


def _check_spec_sources(spec: dict[str, Any], path: str = "spec") -> None:
    for key in ("data", "datasets"):
        if key in spec:
            raise ValueError(f"{path}.{key}: use artifact_ref as the only data source.")
    if "$schema" in spec:
        raise ValueError(f"{path}.$schema: the tool fixes the Vega-Lite version.")

    transforms = spec.get("transform")
    if isinstance(transforms, list):
        for index, transform in enumerate(transforms):
            if isinstance(transform, dict) and "lookup" in transform:
                source = transform.get("from")
                if isinstance(source, dict) and "data" in source:
                    raise ValueError(
                        f"{path}.transform[{index}].from.data: "
                        "lookup cannot use a second data source."
                    )

    _check_resource_properties(spec.get("encoding"), f"{path}.encoding")
    _check_mark_resources(spec.get("mark"), f"{path}.mark")

    config = spec.get("config")
    if isinstance(config, dict):
        for name in _MARK_CONFIGS:
            _check_mark_resources(config.get(name), f"{path}.config.{name}")
        styles = config.get("style")
        if isinstance(styles, dict):
            for name, style in styles.items():
                _check_mark_resources(style, f"{path}.config.style[{name[:60]!r}]")

    usermeta = spec.get("usermeta")
    if isinstance(usermeta, dict) and "embedOptions" in usermeta:
        raise ValueError(
            f"{path}.usermeta.embedOptions: renderer options are not allowed."
        )

    child = spec.get("spec")
    if isinstance(child, dict):
        _check_spec_sources(child, f"{path}.spec")
    for key in ("layer", "concat", "hconcat", "vconcat"):
        children = spec.get(key)
        if isinstance(children, list):
            for index, child in enumerate(children):
                if isinstance(child, dict):
                    _check_spec_sources(child, f"{path}.{key}[{index}]")


def _tool_error(message: str) -> CallToolResult:
    return CallToolResult(
        content=[TextContent(type="text", text=message)],
        structured_content=None,
        meta=None,
        is_error=True,
    )


PLOT_TABLE = FunctionTool(
    type="function",
    name="plot_table",
    description=(
        f"Prepare a chart using a native Vega-Lite {_VEGA_LITE_VERSION} specification. "
        "Use the exact reference of an artifact labeled Artifact type: table "
        "and its listed columns. Generate spec as a JSON object using Vega-Lite syntax. "
        "Supports marks, encodings, transforms, layering, faceting, repeat, "
        "concatenation, and interactive parameters. "
        "Use fold or layer to visualize multiple measures in a single chart. "
        "Use repeat or concatenation for multiple coordinated plots. "
        "Do not include $schema, data sources, embedded datasets, or external resources. "
        "The source table is provided separately through artifact_ref. "
        "The result is a saved chart specification."
    ),
    parameters=PlotTableArgs.model_json_schema(),
    strict=False,
)


async def plot_table(arguments: dict[str, Any]) -> CallToolResult:
    try:
        args = PlotTableArgs.model_validate(arguments)
    except ValidationError as error:
        issue = error.errors(
            include_url=False, include_context=False, include_input=False
        )[0]
        path = ".".join(map(str, issue["loc"])) or "arguments"
        return _tool_error(
            f"Invalid plot_table arguments at {path[:160]}: {issue['msg']}"
        )

    try:
        _check_spec_sources(args.spec)
    except ValueError as error:
        return _tool_error(f"Invalid Vega-Lite spec: {str(error)[:300]}")

    validation_spec = {**args.spec, "data": {"values": []}}
    if schema_error := best_match(_VALIDATOR.iter_errors(validation_spec)):
        message = schema_error.message[:180]
        if schema_error.validator in ("anyOf", "oneOf"):
            message = "Does not match a valid Vega-Lite definition."
        return _tool_error(
            f"Invalid Vega-Lite spec at spec{schema_error.json_path[1:161]}: {message}"
        )

    return CallToolResult(
        content=[TextContent(type="text", text="Chart specification prepared.")],
        structured_content=args.model_dump(mode="json"),
        meta=None,
    )
