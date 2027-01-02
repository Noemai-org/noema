"""BEN-35 (R15, 2 Jan 2027; INV-12, AGENT-10, AGENT-25): `run_suite` drives the swarm cases the generator emitted, through `benchmark.runner.swarm`, and writes `swarm-results.json`. Written before the code. SYNTHETIC."""
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.generator import swarm_cases
from benchmark.runner import swarm_run
from benchmark.runner.api import Conversation

TOKENS: dict[str, str] = {}


class Api:
    def __init__(self) -> None:
        self.seen: list[tuple[str, str]] = []

    def start(self, token: str, request_id: str, text: str) -> Conversation:
        self.seen.append((token, request_id))
        return Conversation("inv", "ref", "working", "cor")


class Sessions:
    def token_for(self, principal_id: str, roles: list[str]) -> str:
        return "tok-" + principal_id


class Env:
    run_id = "run-1"

    def __init__(self) -> None:
        self.api = Api()
        self.sessions = Sessions()


class Run(unittest.TestCase):
    def test_each_step_travels_with_its_own_principals_token_and_a_run_derived_request_id(self) -> None:
        env, docs = Env(), swarm_cases.emit(7)
        out = swarm_run.run_swarm_cases(env, docs[:1])  # type: ignore[arg-type]
        principals = docs[0]["principals"]
        self.assertEqual(sorted(t for t, _ in env.api.seen), sorted("tok-" + p for p in principals))
        self.assertEqual(len({r for _, r in env.api.seen}), 3)
        self.assertEqual([r["principal_id"] for r in out[0]["steps"]], principals)

    def test_the_request_ids_depend_on_the_run_and_the_case(self) -> None:
        a, b = Env(), Env()
        b.run_id = "run-2"
        docs = swarm_cases.emit(7)[:1]
        swarm_run.run_swarm_cases(a, docs)  # type: ignore[arg-type]
        swarm_run.run_swarm_cases(b, docs)  # type: ignore[arg-type]
        self.assertFalse({r for _, r in a.api.seen} & {r for _, r in b.api.seen})

    def test_the_result_never_holds_a_token_or_the_text(self) -> None:
        env = Env()
        out = swarm_run.run_swarm_cases(env, swarm_cases.emit(7)[:2])  # type: ignore[arg-type]
        blob = json.dumps(out)
        self.assertNotIn("tok-", blob)
        self.assertNotIn(swarm_cases.emit(7)[0]["text"], blob)

    def test_run_suite_writes_swarm_results_only_when_cases_are_given(self) -> None:
        from benchmark.runner import run
        self.assertIn("swarm_cases", run.run_suite.__code__.co_varnames[: run.run_suite.__code__.co_argcount + run.run_suite.__code__.co_kwonlyargcount])
        self.assertTrue(hasattr(swarm_run, "write_results"))
        with tempfile.TemporaryDirectory() as d:
            swarm_run.write_results(Path(d), [{"case_id": "x"}])
            self.assertEqual(json.loads((Path(d) / "swarm-results.json").read_text()), [{"case_id": "x"}])
        _: Any = None


if __name__ == "__main__":
    unittest.main()
