import argparse
from datetime import UTC, datetime, timedelta

import mlflow
from mlflow.exceptions import MlflowException
from mlflow.genai.datasets import create_dataset, get_dataset

from app.settings import agent_settings

from . import graphrag

BASELINE_DATASET = "emily-baseline"

today = datetime.now(UTC).date()

records = [
    # General questions
    {
        "inputs": {
            "question": "Як тебе звати?",
        },
        "expectations": {
            "expected_response": "Мене звати Емілі.",
            "expected_tool_calls": [],
            "expected_chart_count": 0,
        },
    },
    {
        "inputs": {
            "question": "Aké je hlavné mesto Slovenska?",
        },
        "expectations": {
            "expected_response": "Bratislava.",
            "expected_tool_calls": [],
            "expected_chart_count": 0,
        },
    },
    # Datetime handling
    {
        "inputs": {
            "question": "What is today's date in UTC?",
        },
        "expectations": {
            "expected_response": today.isoformat(),
            "expected_tool_calls": [],
            "expected_chart_count": 0,
        },
    },
    {
        "inputs": {
            "question": "What date will it be in three days in UTC?",
        },
        "expectations": {
            "expected_response": (today + timedelta(days=3)).isoformat(),
            "expected_tool_calls": [],
            "expected_chart_count": 0,
        },
    },
    # Data retrieval and analysis
    {
        "inputs": {
            "question": "How much solar energy was generated today in total?",
        },
        "expectations": {
            "expected_response": "34.4 kWh",
            "expected_tool_calls": [
                {"name": "mcp-get_hourly_solar_generation"},
                {"name": "query_table"},
            ],
            "expected_chart_count": 0,
        },
    },
    {
        "inputs": {
            "question": "Aká je priemerná teplota za dnešný deň?",
        },
        "expectations": {
            "expected_response": "Približne 19,72 °C.",
            "expected_tool_calls": [
                {"name": "mcp-get_hourly_solar_generation"},
                {"name": "query_table"},
            ],
            "expected_chart_count": 0,
        },
    },
    # Chart generation
    {
        "inputs": {
            "question": "Plot today's hourly solar generation as a line chart.",
        },
        "expectations": {
            "expected_tool_calls": [
                {"name": "mcp-get_hourly_solar_generation"},
                {"name": "plot_table"},
            ],
            "expected_chart_count": 1,
        },
    },
    {
        "inputs": {
            "question": "Побудуй лінійний графік погодинної температури за сьогодні.",
        },
        "expectations": {
            "expected_tool_calls": [
                {"name": "mcp-get_hourly_solar_generation"},
                {"name": "plot_table"},
            ],
            "expected_chart_count": 1,
        },
    },
    # Complex multi-tool execution
    {
        "inputs": {
            "question": (
                "Show only the hours when solar generation exceeded "
                "3 kWh and plot them as a bar chart."
            ),
        },
        "expectations": {
            "expected_facts": [
                "09:00 UTC: 3.8 kWh",
                "11:00 UTC: 4.5 kWh",
                "12:00 UTC: 4.8 kWh",
                "13:00 UTC: 3.6 kWh",
                "15:00 UTC: 3.2 kWh",
            ],
            "expected_tool_calls": [
                {"name": "mcp-get_hourly_solar_generation"},
                {"name": "query_table"},
                {"name": "plot_table"},
            ],
            "expected_chart_count": 1,
        },
    },
    {
        "inputs": {
            "question": (
                "Find the peak solar generation and its time. "
                "Create two separate line charts for hourly "
                "solar generation and temperature."
            ),
        },
        "expectations": {
            "expected_response": ("Peak solar generation was 4.8 kWh at 12:00 UTC."),
            "expected_tool_calls": [
                {"name": "mcp-get_hourly_solar_generation"},
                {"name": "query_table"},
                {"name": "plot_table"},
                {"name": "plot_table"},
            ],
            "expected_chart_count": 2,
        },
    },
]


def main() -> None:
    parser = argparse.ArgumentParser(
        description="Register a dataset for agent evaluation."
    )
    parser.add_argument(
        "--dataset",
        choices=(BASELINE_DATASET, *graphrag.DATASET_NAMES),
        default=BASELINE_DATASET,
    )
    args = parser.parse_args()
    is_graphrag = args.dataset in graphrag.DATASET_NAMES
    selected_records = graphrag.RECORDS if is_graphrag else records

    mlflow.set_tracking_uri(agent_settings.mlflow_tracking_uri)
    experiment = mlflow.set_experiment(agent_settings.mlflow_eval_experiment)
    try:
        dataset = get_dataset(name=args.dataset)
    except MlflowException as error:
        if error.error_code != "RESOURCE_DOES_NOT_EXIST":
            raise
        dataset = create_dataset(
            name=args.dataset, experiment_id=experiment.experiment_id
        )
    else:
        if is_graphrag:
            graphrag.validate_inputs(dataset.to_df())

    dataset.merge_records(selected_records)
    print(f"Registered {len(selected_records)} records in {dataset.name}.")


if __name__ == "__main__":
    main()
