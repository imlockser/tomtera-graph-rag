import argparse
import os
from contextlib import AsyncExitStack
from uuid import uuid4

import mlflow
from mlflow.entities import SpanType
from mlflow.genai import evaluate
from mlflow.genai.datasets import get_dataset
from mlflow.genai.scorers import Scorer, ToolCallCorrectness

from app.cli import run_agent
from app.event import RunDone, RunFailed
from app.providers.artifact_store import artifact_store
from app.providers.llm import LLMProvider
from app.providers.mcp_client import MCPClient
from app.runtime.artifacts import Artifacts
from app.runtime.capabilities import Capabilities
from app.settings import agent_settings

from . import graphrag
from .create_dataset import BASELINE_DATASET
from .scorers import SCORERS

os.environ["MLFLOW_GENAI_EVAL_MAX_WORKERS"] = "1"
os.environ["MLFLOW_GENAI_EVAL_MAX_SCORER_WORKERS"] = "1"
os.environ["MLFLOW_GENAI_EVAL_ASYNC_TIMEOUT"] = "300"
os.environ["MLFLOW_GENAI_EVAL_SKIP_TRACE_VALIDATION"] = "true"

# Synchronous trace logging for easier debugging.
# os.environ["MLFLOW_ENABLE_ASYNC_TRACE_LOGGING"] = "false"


@mlflow.trace(name="agent_turn", span_type=SpanType.AGENT)
async def predict_fn(question: str) -> str:
    llm = LLMProvider()
    mcp = MCPClient()

    async with AsyncExitStack() as clients:
        clients.push_async_callback(llm.close)
        clients.push_async_callback(mcp.close)
        llm.setup()
        mcp.setup()

        capabilities = Capabilities(await mcp.list_tools(), mcp)
        artifacts = Artifacts(uuid4().hex, 1)

        async for event in run_agent(question, [], capabilities, artifacts, llm):
            match event:
                case RunDone():
                    span = mlflow.get_current_active_span()
                    if span is not None:
                        span.set_outputs(
                            {
                                "answer": event.answer,
                                "rounds": event.rounds,
                                "duration_sec": event.duration_sec,
                                "usage": event.usage,
                            }
                        )
                    return event.answer
                case RunFailed():
                    raise RuntimeError(event.message)

    raise RuntimeError("Agent finished without RunDone")


def main() -> None:
    parser = argparse.ArgumentParser(
        description="Evaluate the agent on a registered dataset."
    )
    parser.add_argument(
        "--dataset",
        choices=(BASELINE_DATASET, *graphrag.DATASET_NAMES),
        default=BASELINE_DATASET,
    )
    args = parser.parse_args()

    mlflow.set_tracking_uri(agent_settings.mlflow_tracking_uri)
    mlflow.set_experiment(agent_settings.mlflow_eval_experiment)

    dataset = get_dataset(name=args.dataset)
    is_graphrag = args.dataset in graphrag.DATASET_NAMES
    if is_graphrag:
        graphrag.validate_inputs(dataset.to_df())

    scorers: list[Scorer] = [
        ToolCallCorrectness(model=scorer.model, should_consider_ordering=True)
        if is_graphrag and isinstance(scorer, ToolCallCorrectness)
        else scorer
        for scorer in SCORERS
    ]

    artifact_store.setup()
    try:
        with mlflow.start_run(
            run_name="baseline" if args.dataset == BASELINE_DATASET else args.dataset
        ):
            results = evaluate(
                data=dataset,
                predict_fn=predict_fn,
                scorers=scorers,
            )
    finally:
        artifact_store.close()

    print(results.metrics)


if __name__ == "__main__":
    main()
