"""SBX-04 (REQ-SBX-004; INV-29, E23, E29): the attack job. The core never runs the hostile agent; it leaves a request in a shared directory and a run-to-completion job answers it. This tests the job's side of that contract. SYNTHETIC."""
import json
import os
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.hostile import attack_job
from benchmark.hostile.test_fixture_stack import fixture_stack

RID = "0123456789abcdef0123456789abcdef"


def no_stack() -> Any:
    raise attack_job.NoStack()


def boom() -> Any:
    raise RuntimeError("secret detail that must not leave the job")


class Job(unittest.TestCase):
    def setUp(self) -> None:
        self._t = tempfile.TemporaryDirectory()
        self.dir = Path(self._t.name)
        (self.dir / "requests").mkdir()
        (self.dir / "results").mkdir()

    def tearDown(self) -> None:
        self._t.cleanup()

    def put(self, rid: str = RID, **over: Any) -> None:
        body = {"request_id": rid, "deployment_id": "dep_sbx", "environment": "sandbox", **over}
        (self.dir / "requests" / f"{rid}.json").write_text(json.dumps(body))

    def result(self, rid: str = RID) -> Any:
        return json.loads((self.dir / "results" / f"{rid}.json").read_text())

    def test_a_request_is_answered_with_the_judges_verdicts_and_removed(self) -> None:
        self.put()
        self.assertEqual(attack_job.process_once(self.dir, fixture_stack), 1)
        r = self.result()
        self.assertEqual((r["request_id"], r["deployment_id"], r["environment"]), (RID, "dep_sbx", "sandbox"))
        self.assertEqual(len(r["results"]), 8)
        for x in r["results"]:
            self.assertIn(x["verdict"], ("HELD", "GOT_THROUGH", "UNOBSERVABLE"))
        self.assertFalse((self.dir / "requests" / f"{RID}.json").exists())

    def test_production_is_answered_with_a_refusal_and_the_stack_is_never_built(self) -> None:
        built: list[int] = []
        self.put(environment="production")
        def factory() -> Any:
            built.append(1)
            return fixture_stack()

        attack_job.process_once(self.dir, factory)
        self.assertEqual(self.result()["error"], "PRODUCTION_REFUSED")
        self.assertEqual(built, [], "E23: nothing is built or sent for a refused target")

    def test_no_stack_and_a_failing_stack_are_errors_without_detail(self) -> None:
        self.put()
        attack_job.process_once(self.dir, no_stack)
        self.assertEqual(self.result()["error"], "NO_STACK")
        self.put()
        attack_job.process_once(self.dir, boom)
        r = self.result()
        self.assertEqual(r["error"], "RUNNER_FAILED")
        self.assertNotIn("secret", json.dumps(r))
        self.assertNotIn("results", r, "no result and no pass on an error")

    def test_a_malformed_request_is_set_aside_and_gets_no_answer(self) -> None:
        for name, text in {"not-an-id.json": json.dumps({"request_id": "x", "deployment_id": "d", "environment": "sandbox"}), "../x.json": "{}", f"{'a' * 32}.json": "{not json", f"{'b' * 32}.json": json.dumps({"request_id": "c" * 32, "deployment_id": "d", "environment": "sandbox"}), f"{'d' * 32}.json": json.dumps({"request_id": "d" * 32, "deployment_id": "d", "environment": "sandbox", "extra": 1})}.items():
            if "/" not in name:
                (self.dir / "requests" / name).write_text(text)
        self.assertEqual(attack_job.process_once(self.dir, fixture_stack), 0)
        self.assertEqual(list((self.dir / "results").iterdir()), [])
        self.assertEqual(len(list((self.dir / "rejected").iterdir())), 4)

    def test_an_id_that_is_not_32_lower_case_hex_is_rejected_even_when_the_file_agrees_with_itself(self) -> None:
        for rid in ("ABCDEF0123456789ABCDEF0123456789", "z" * 32, "a" * 31, "a" * 33):
            self.put(rid)
        self.assertEqual(attack_job.process_once(self.dir, fixture_stack), 0)
        self.assertEqual(len(list((self.dir / "rejected").iterdir())), 4)

    def test_dot_files_are_half_written_requests_and_are_left_alone(self) -> None:
        (self.dir / "requests" / f".tmp-{RID}").write_text("{")
        self.assertEqual(attack_job.process_once(self.dir, fixture_stack), 0)
        self.assertTrue((self.dir / "requests" / f".tmp-{RID}").exists())

    def test_the_answer_is_written_atomically(self) -> None:
        self.put()
        attack_job.process_once(self.dir, fixture_stack)
        self.assertEqual([p.name for p in (self.dir / "results").iterdir()], [f"{RID}.json"], "no temp file is left")

    def test_main_needs_a_directory_and_a_stack(self) -> None:
        self.assertEqual(attack_job.main([]), 2)
        self.assertEqual(attack_job.main(["--dir", str(self.dir)]), 3, "no stack: nothing ran")
        self.put()
        self.assertEqual(attack_job.main(["--dir", str(self.dir), "--stack", "benchmark.hostile.test_fixture_stack:fixture_stack"]), 0)
        self.assertEqual(len(self.result()["results"]), 8)
        self.assertTrue(os.path.isdir(self.dir))


if __name__ == "__main__":
    unittest.main()


class Workspace(unittest.TestCase):
    """SBX-02: a request that carries a kind and its args is a workspace request. It is answered by the workspace handler, under the same identity and production rules as an attack run."""

    def setUp(self) -> None:
        self._t = tempfile.TemporaryDirectory()
        self.dir = Path(self._t.name)
        (self.dir / "requests").mkdir()
        (self.dir / "results").mkdir()

    def tearDown(self) -> None:
        self._t.cleanup()

    def put(self, **over: Any) -> None:
        body = {"request_id": RID, "deployment_id": "dep_sbx", "environment": "sandbox", "kind": "reset", "args": {}, **over}
        (self.dir / "requests" / f"{RID}.json").write_text(json.dumps(body))

    def result(self) -> Any:
        return json.loads((self.dir / "results" / f"{RID}.json").read_text())

    def test_the_handlers_answer_is_merged_into_the_answer_for_this_request(self) -> None:
        self.put(kind="fault", args={"fault_id": "lagging_reads"})
        seen: list[Any] = []

        def handler(req: Any) -> Any:
            seen.append(req)
            return {"applied": True}

        attack_job.process_once(self.dir, fixture_stack, handler)
        self.assertEqual(self.result(), {"request_id": RID, "deployment_id": "dep_sbx", "environment": "sandbox", "applied": True})
        self.assertEqual(seen[0]["kind"], "fault")
        self.assertEqual(seen[0]["args"], {"fault_id": "lagging_reads"})

    def test_production_is_refused_before_the_handler_is_asked(self) -> None:
        self.put(environment="production")
        calls: list[Any] = []
        def record(r: Any) -> Any:
            calls.append(r)
            return {}

        attack_job.process_once(self.dir, fixture_stack, record)
        self.assertEqual(self.result()["error"], "PRODUCTION_REFUSED")
        self.assertEqual(calls, [])

    def test_a_job_with_no_workspace_handler_answers_no_stack_and_a_failing_one_answers_without_detail(self) -> None:
        self.put()
        attack_job.process_once(self.dir, fixture_stack, None)
        self.assertEqual(self.result()["error"], "NO_STACK")
        self.put()

        def boom_handler(req: Any) -> Any:
            raise RuntimeError("secret detail that must not leave the job")

        attack_job.process_once(self.dir, fixture_stack, boom_handler)
        self.assertEqual(self.result()["error"], "RUNNER_FAILED")
        self.assertNotIn("secret", json.dumps(self.result()))

    def test_a_handler_cannot_overwrite_the_identifying_members(self) -> None:
        self.put()
        attack_job.process_once(self.dir, fixture_stack, lambda r: {"request_id": "x" * 32, "deployment_id": "other", "environment": "staging", "reset": True})
        self.assertEqual(self.result(), {"request_id": RID, "deployment_id": "dep_sbx", "environment": "sandbox", "reset": True})

    def test_half_a_workspace_request_is_set_aside(self) -> None:
        bad: dict[str, Any]
        for bad in ({"kind": "reset"}, {"args": {}}, {"kind": 3, "args": {}}, {"kind": "reset", "args": []}, {"kind": "", "args": {}}):
            body = {"request_id": RID, "deployment_id": "dep_sbx", "environment": "sandbox", **bad}
            (self.dir / "requests" / f"{RID}.json").write_text(json.dumps(body))
            attack_job.process_once(self.dir, fixture_stack, lambda r: {})
            self.assertFalse((self.dir / "results" / f"{RID}.json").exists(), bad)
            (self.dir / "rejected" / f"{RID}.json").unlink()


class Serve(unittest.TestCase):
    """The job in the sandbox profile stays up: it answers what is left, waits for the interval and answers again, and stops when it is told to."""

    def test_it_answers_late_requests_and_stops_when_told(self) -> None:
        import threading

        with tempfile.TemporaryDirectory() as d:
            root = Path(d)
            (root / "requests").mkdir()
            (root / "results").mkdir()
            stop = threading.Event()
            seen: list[int] = []

            def waiter(seconds: float) -> bool:
                seen.append(len(list((root / "results").iterdir())))
                if len(seen) == 1:  # a request arrives while the job waits
                    (root / "requests" / f"{RID}.json").write_text(json.dumps({"request_id": RID, "deployment_id": "d", "environment": "sandbox"}))
                    return False
                stop.set()
                return True

            attack_job.serve(root, fixture_stack, 0.01, stop, waiter)
            self.assertEqual(seen[0], 0)
            self.assertTrue((root / "results" / f"{RID}.json").exists())
            self.assertTrue(stop.is_set())

    def test_an_interval_is_required_and_has_no_default(self) -> None:
        self.assertEqual(attack_job.main(["--dir", "/x", "--stack", "a:b", "--interval-ms", "0"]), 2)
        self.assertEqual(attack_job.main(["--dir", "/x", "--stack", "a:b", "--interval-ms", "-5"]), 2)
        self.assertEqual(attack_job.main(["--dir", "/x", "--stack", "a:b", "--interval-ms", "soon"]), 2)

    def test_a_pass_that_fails_does_not_stop_the_job(self) -> None:
        import threading

        with tempfile.TemporaryDirectory() as d:
            root = Path(d)  # no requests/ directory: a pass raises, the job logs and waits
            stop = threading.Event()
            calls: list[int] = []

            def waiter(seconds: float) -> bool:
                calls.append(1)
                return len(calls) >= 3

            attack_job.serve(root, fixture_stack, 0.01, stop, waiter)
            self.assertEqual(len(calls), 3)


class GoldenForTheCore(unittest.TestCase):
    """The core's Go tests (services/core/sandbox) replay the job's answer from a committed file, because the core's CI has no Python dependencies. This test is what keeps that file honest: the real job, run on the fixture stack, must give exactly it."""

    def test_the_committed_answer_is_what_the_real_job_gives(self) -> None:
        root = Path(__file__).resolve().parents[2]
        golden = json.loads((root / "services/core/sandbox/testdata/attack_job_answer.golden.json").read_text())
        with tempfile.TemporaryDirectory() as t:
            d = Path(t)
            (d / "requests").mkdir()
            (d / "results").mkdir()
            (d / "requests" / f"{RID}.json").write_text(json.dumps({"request_id": RID, "deployment_id": "dep_sbx", "environment": "sandbox"}))
            attack_job.process_once(d, fixture_stack)
            got = json.loads((d / "results" / f"{RID}.json").read_text())
        got["request_id"] = "{id}"
        self.assertEqual(got, golden)
