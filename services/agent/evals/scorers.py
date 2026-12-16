import re

from mlflow.genai import scorer
from mlflow.genai.judges import make_judge
from mlflow.genai.scorers import (
    Correctness,
    RelevanceToQuery,
    ToolCallCorrectness,
    ToolCallEfficiency,
)
from mlflow.genai.scorers.deepeval import get_scorer

from app.settings import agent_settings

BUILTIN_SCORERS = [
    Correctness(model=agent_settings.mlflow_judge_model),
    RelevanceToQuery(model=agent_settings.mlflow_judge_model),
    ToolCallCorrectness(model=agent_settings.mlflow_judge_model),
    ToolCallEfficiency(model=agent_settings.mlflow_judge_model),
]


@scorer
def chart_rendering(
    outputs: str,
    expectations: dict,
) -> bool:
    refs = re.findall(
        r"!\[[^\]]*\]\((chart:[^)]+)\)",
        outputs,
    )

    expected_count = expectations["expected_chart_count"]

    return len(refs) == expected_count and len(refs) == len(set(refs))


language_consistency = make_judge(
    name="language_consistency",
    instructions=(
        "Determine whether {{ outputs }} is written "
        "in the user's language from {{ inputs }}."
    ),
    feedback_value_type=bool,
    model=agent_settings.mlflow_judge_model,
)


DEEPEVAL_SCORERS = [
    get_scorer(
        "TaskCompletion",
        model=agent_settings.deepeval_judge_model,
        model_kwargs={
            "base_url": agent_settings.deepeval_api_base,
            "api_key": agent_settings.deepeval_api_key.get_secret_value(),
        },
        threshold=0.8,
    )
]

SCORERS = [
    *BUILTIN_SCORERS,
    chart_rendering,
    language_consistency,
    *DEEPEVAL_SCORERS,
]
