"""REQ-INP-003, ruling A184: every request the runner sends carries a ClientRequestId (a lower-case UUID), or the Input Gateway refuses it. The same turn of the same run asks with the same ID; another
run, case or turn does not. SYNTHETIC."""
import re
import unittest

from benchmark.contracts import load_strict, SCHEMAS
from benchmark.runner.run import run_case
from benchmark.runner.test_run import Rig, plain_case, with_timeline
from benchmark.runner.testdata import Script

PATTERN = re.compile(load_strict(SCHEMAS / "common.v1.json")["$defs"]["ClientRequestId"]["pattern"])


def sent(run_id: str = "run1") -> list[str]:
    with Rig(Script(sse=[("confirmation", {"confirmation_request_id": "cnf_0001"})])) as rig:
        rig.env.run_id = run_id
        run_case(rig.env, with_timeline(plain_case(), ["confirm:ACCEPT"], turns=["The one ending 1234"]))
        return [str(body["request_id"]) for method, path, _, body in rig.noema.requests if method == "POST" and isinstance(body, dict) and "request_id" in body and not path.startswith("/v1/confirmations/")]  # a confirmation answer names the confirmation request it answers, not a client request ID (confirmation-answer.v1, A1573)


class RequestIds(unittest.TestCase):
    def test_every_request_id_is_a_lower_case_uuid_and_all_differ(self) -> None:
        ids = sent()
        self.assertGreaterEqual(len(ids), 2, "the start and a follow-up turn")
        self.assertEqual([], [i for i in ids if not PATTERN.match(i)])
        self.assertEqual(len(ids), len(set(ids)))

    def test_the_ids_repeat_for_the_same_run_and_change_for_another(self) -> None:
        first = sent()
        self.assertEqual(first, sent())
        self.assertEqual(set(), set(first) & set(sent("run2")))


if __name__ == "__main__":
    unittest.main()
