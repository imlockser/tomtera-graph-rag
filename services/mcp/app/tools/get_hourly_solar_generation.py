import json
from datetime import UTC, datetime
from typing import cast

import pandas as pd
from fastmcp.tools import ToolResult

from ..app import mcp
from .types import ArtifactOutput, ToolMeta


@mcp.tool(meta=ToolMeta(artifact_output=ArtifactOutput(kind="table")).to_dict())
def get_hourly_solar_generation() -> ToolResult:
    """Return hourly solar generation and weather for the current UTC day."""

    day = datetime.now(UTC).date()

    observations = [
        (0.0, 15.2, "clear"),
        (0.0, 14.8, "clear"),
        (0.0, 14.4, "clear"),
        (0.0, 14.1, "partly_cloudy"),
        (0.1, 14.6, "partly_cloudy"),
        (0.4, 15.7, "clear"),
        (1.0, 17.0, "clear"),
        (1.8, 18.5, "clear"),
        (2.5, 19.6, "partly_cloudy"),
        (3.8, 20.7, "clear"),
        (2.1, 21.2, "overcast"),
        (4.5, 22.4, "clear"),
        (4.8, 23.5, "clear"),
        (3.6, 24.1, "partly_cloudy"),
        (1.9, 24.4, "overcast"),
        (3.2, 24.6, "clear"),
        (2.4, 24.0, "clear"),
        (1.4, 23.1, "partly_cloudy"),
        (0.7, 22.3, "clear"),
        (0.2, 21.5, "clear"),
        (0.0, 20.7, "clear"),
        (0.0, 19.8, "clear"),
        (0.0, 18.9, "partly_cloudy"),
        (0.0, 18.1, "partly_cloudy"),
    ]
    frame = pd.DataFrame(
        observations, columns=["energy_kwh", "temperature_c", "weather"]
    )
    frame.insert(
        0,
        "timestamp",
        pd.date_range(day, periods=len(frame), freq="h", tz="UTC"),
    )
    # Pandas returns a string when no output buffer is supplied.
    table_json = cast(
        str, frame.to_json(orient="table", index=False, date_format="iso")
    )

    return ToolResult(
        structured_content=json.loads(table_json),
        content=f"Hourly data for {day:%B} {day.day}, {day.year} (UTC).",
    )
