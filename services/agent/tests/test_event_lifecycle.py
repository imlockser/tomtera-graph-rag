from functools import partial
from inspect import unwrap
from types import SimpleNamespace
from unittest import IsolatedAsyncioTestCase
from unittest.mock import AsyncMock, patch

from app import workflows
from app.event import RoundDone, StreamError, TextDelta, ThinkingDone, ToolStarted
from app.providers.llm import LLMProvider


class ProviderStream:
    def __init__(self, events):
        self.events = events
        self.closed = False

    async def __aenter__(self):
        return self

    async def __aexit__(self, *_):
        self.closed = True

    async def __aiter__(self):
        for event in self.events:
            yield event


class EventLifecycleTest(IsolatedAsyncioTestCase):
    async def test_thinking_done_waits_for_the_successful_round_and_eof(self):
        def event(kind, **fields):
            return SimpleNamespace(type=kind, **fields)

        completed = event(
            "response.completed", response=SimpleNamespace(output=[], usage=None)
        )
        cases = [
            (
                [
                    event("response.reasoning_summary_text.delta", delta="first"),
                    event("response.reasoning_summary_text.done"),
                    event("response.reasoning_text.delta", delta="another item"),
                    event("response.output_text.delta", delta="answer"),
                    completed,
                ],
                ["thinking", "thinking", "answer", "thinking_done", "round_done"],
            ),
            ([completed], ["round_done"]),
            (
                [
                    event("response.reasoning_text.delta", delta="partial"),
                    event("error", message="broken stream"),
                ],
                ["thinking", "error"],
            ),
        ]
        for events, expected in cases:
            with self.subTest(expected=expected):
                source = ProviderStream(events)
                client = SimpleNamespace(
                    responses=SimpleNamespace(create=AsyncMock(return_value=source))
                )
                llm = LLMProvider()
                with (
                    patch.object(LLMProvider, "client", client),
                    patch.object(LLMProvider, "model", "stub-model"),
                ):
                    kinds = []
                    async for emitted in llm.stream([], []):
                        kinds.append(emitted.kind)
                        if emitted.kind in {"thinking_done", "round_done", "error"}:
                            self.assertTrue(source.closed)
                self.assertEqual(kinds, expected)

    async def test_round_resolution_and_sequential_tool_lifecycle(self):
        calls = [
            ToolStarted(name="lookup", arguments={"n": n}, call_id=f"call_{n}")
            for n in (1, 2)
        ]

        class StubLLM:
            calls = 0

            async def stream(self, *_):
                self.calls += 1
                yield TextDelta(kind="thinking", text="reasoning")
                yield TextDelta(kind="answer", text="text")
                yield ThinkingDone()
                if self.calls == 1:
                    for call in calls:
                        yield call
                yield RoundDone(output=[], usage=None)

        observed = []

        async def publish(stream_name, payload):
            self.assertEqual(stream_name, "agent_events")
            observed.append(payload)

        async def execute(name, arguments, _artifacts):
            started = observed[-1]
            self.assertEqual(started["kind"], "tool_started")
            self.assertEqual((started["name"], started["arguments"]), (name, arguments))
            self.assertNotIn("result", started)
            return "OK", None, False

        llm = StubLLM()
        capabilities = SimpleNamespace(tools=[], call_tool=execute)
        artifacts = SimpleNamespace(
            chart_refs=[], snapshot=dict, restore=lambda _: None
        )
        with (
            patch.object(workflows.DBOS, "write_stream_async", side_effect=publish),
            patch.object(workflows.mlflow, "update_current_trace"),
            patch.object(
                workflows.mcp_client, "list_tools", AsyncMock(return_value=[])
            ),
            patch.object(
                workflows, "cancellation_requested", AsyncMock(return_value=False)
            ),
            patch.object(workflows, "Capabilities", return_value=capabilities),
            patch.object(workflows, "Artifacts", return_value=artifacts),
            patch.object(workflows, "build_system_prompt", return_value="system"),
            patch.object(
                workflows,
                "run_llm_round",
                partial(unwrap(workflows.run_llm_round), llm=llm),
            ),
            patch.object(workflows, "run_tool_call", unwrap(workflows.run_tool_call)),
        ):
            result = await unwrap(workflows.agent_workflow)("query", [], "chat", 1, 3)

        self.assertEqual(result["kind"], "done")
        self.assertEqual(llm.calls, 2)
        self.assertEqual(
            [event["kind"] for event in observed],
            [
                "round_started",
                "thinking",
                "answer",
                "thinking_done",
                "round_resolved",
                "tool_started",
                "tool_call",
                "tool_started",
                "tool_call",
                "round_started",
                "thinking",
                "answer",
                "thinking_done",
                "round_resolved",
            ],
        )
        self.assertEqual(
            [
                event["has_tool_calls"]
                for event in observed
                if event["kind"] == "round_resolved"
            ],
            [True, False],
        )
        started = [event for event in observed if event["kind"] == "tool_started"]
        completed = [event for event in observed if event["kind"] == "tool_call"]
        for start, finish, call in zip(started, completed, calls, strict=True):
            self.assertEqual(
                start,
                {
                    **call.model_dump(),
                    "round": 1,
                    "attempt_id": observed[0]["attempt_id"],
                },
            )
            self.assertEqual(
                finish,
                {
                    **start,
                    "kind": "tool_call",
                    "result": "OK",
                    "artifact_ref": None,
                    "is_error": False,
                },
            )

    async def test_failed_attempt_does_not_resolve(self):
        class FailingLLM:
            async def stream(self, *_):
                yield StreamError(message="broken stream")

        with (
            patch.object(
                workflows.DBOS, "write_stream_async", new_callable=AsyncMock
            ) as write,
            patch.object(workflows, "build_system_prompt", return_value="system"),
        ):
            result, calls, attempt = await unwrap(workflows.run_llm_round)(
                [], [], 1, [], 16, False, FailingLLM()
            )
        self.assertIsInstance(result, StreamError)
        self.assertEqual(calls, [])
        write.assert_awaited_once_with(
            "agent_events", {"kind": "round_started", **attempt}
        )
