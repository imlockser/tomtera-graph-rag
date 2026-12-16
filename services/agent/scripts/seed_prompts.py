import sys
from pathlib import Path

import mlflow
from mlflow.genai import load_prompt, register_prompt, set_prompt_alias

from app.settings import agent_settings

PROMPTS_DIR = Path(__file__).resolve().parents[1] / "prompts"
PROMPT_NAMES = ("general-rules", "system-template", "chart-rendering")


def main() -> int:
    alias = agent_settings.mlflow_prompt_alias
    if alias != "dev":
        print("Set MLFLOW_PROMPT_ALIAS=dev in env/agent.env before seeding.", file=sys.stderr)
        return 1

    templates = {
        name: (PROMPTS_DIR / f"{name}.txt").read_bytes().decode("utf-8")
        for name in PROMPT_NAMES
    }
    mlflow.set_tracking_uri(agent_settings.mlflow_tracking_uri)

    has_conflict = False
    for name, template in templates.items():
        uri = f"prompts:/{name}@{alias}"
        active = load_prompt(
            uri, allow_missing=True, link_to_model=False, cache_ttl_seconds=0
        )
        if active is not None:
            if active.template == template:
                print(f"{uri} is already set to version {active.version}.")
            else:
                print(
                    f"{uri} points to version {active.version} with a different template.",
                    file=sys.stderr,
                )
                has_conflict = True
            continue

        # Reuse the version if a previous run registered it before setting the alias.
        latest = load_prompt(
            name, allow_missing=True, link_to_model=False, cache_ttl_seconds=0
        )
        if latest is None or latest.template != template:
            latest = register_prompt(
                name=name,
                template=template,
                commit_message="chore: import existing prompt template",
            )
        set_prompt_alias(name=name, alias=alias, version=latest.version)
        print(f"{uri} now points to version {latest.version}.")

    return int(has_conflict)


if __name__ == "__main__":
    raise SystemExit(main())
