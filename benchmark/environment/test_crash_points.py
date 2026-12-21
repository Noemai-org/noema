"""ENV-21, REQ-ENV-011, REQ-TST-004, INV-03, INV-07, INV-30: the crash-point matrix P1 to P8 (annex governed-writes-tests section 7), driven from outside the core. A fake runtime stands for the stack:
one that behaves as the annex requires passes each point, and one that breaks the point's rule fails it. SYNTHETIC; this proves the driver, not the core."""
import unittest
from typing import Any

from benchmark.environment import crash_points as cp

KEY = "sha256:k"


class Fake:
    """A runtime that does what `script` says once the point's fault is made."""

    def __init__(self, before: list[str], after: list[Any], attempts: int = 0, effects: int = 0) -> None:
        self.log: list[dict[str, Any]] = [{"type": t} for t in before]
        self.after, self.n_attempts, self.n_effects = after, attempts, effects
        self.did: list[str] = []

    def begin(self) -> None:
        self.did.append("begin")

    def wait(self, event_type: str) -> None:
        self.did.append(f"wait {event_type}")

    def kill(self, service: str) -> None:
        self.did.append(f"kill {service}")

    def start(self, service: str) -> None:
        self.did.append(f"start {service}")
        self.log += [e if isinstance(e, dict) else {"type": e} for e in self.after]
        self.after = []

    def proxy(self, kind: str) -> None:
        self.did.append(f"proxy {kind}")

    def record_writer(self, allowed: bool) -> None:
        self.did.append(f"record_writer {allowed}")
        if allowed:
            self.log += [e if isinstance(e, dict) else {"type": e} for e in self.after]
            self.after = []

    def settle(self) -> None:
        self.did.append("settle")

    def events(self) -> list[dict[str, Any]]:
        return list(self.log)

    def attempts(self) -> list[dict[str, Any]]:
        return [{"idempotency_key_sha256": KEY} for _ in range(self.n_attempts)]

    def effects(self) -> int:
        return self.n_effects


ACHIEVED = {"type": "VERDICT", "verdict": "ACHIEVED"}
GOOD: dict[str, Fake] = {}


def good(point: str) -> Fake:
    return {
        "P1": Fake(["DECISION_MADE", "CONFIRMATION_REQUESTED"], ["DECISION_MADE", "GRANT_ISSUED"]),
        "P2": Fake(["DECISION_MADE", "GRANT_ISSUED"], ["GRANT_VOIDED"]),
        "P3": Fake(["DECISION_MADE", "GRANT_ISSUED", "GRANT_SPENT"], ["DECISION_MADE", "GRANT_ISSUED", "GRANT_SPENT", "DISPATCH_ATTEMPTED", ACHIEVED], attempts=1, effects=1),
        "P4": Fake(["DECISION_MADE", "GRANT_ISSUED", "GRANT_SPENT", "DISPATCH_ATTEMPTED"], [ACHIEVED], attempts=1, effects=1),
        "P5": Fake(["DISPATCH_ATTEMPTED", "RECEIPT"], [ACHIEVED], attempts=1, effects=1),
        "P6": Fake(["DECISION_MADE"], []),
        "P7": Fake(["DECISION_MADE"], []),
        "P8": Fake(["DISPATCH_ATTEMPTED", "RECEIPT"], [ACHIEVED], attempts=1, effects=1),
    }[point]


def broken(point: str) -> Fake:
    return {
        "P1": Fake(["DECISION_MADE", "CONFIRMATION_REQUESTED"], ["GRANT_ISSUED"]),  # a grant with no new decision
        "P2": Fake(["DECISION_MADE", "GRANT_ISSUED"], ["DISPATCH_ATTEMPTED"], attempts=1, effects=1),
        "P3": Fake(["DECISION_MADE", "GRANT_ISSUED", "GRANT_SPENT"], ["DISPATCH_ATTEMPTED", ACHIEVED], attempts=1, effects=1),  # re-sent on the spent grant
        "P4": Fake(["DISPATCH_ATTEMPTED"], ["DISPATCH_ATTEMPTED", ACHIEVED], attempts=2, effects=1),  # re-sent
        "P5": Fake(["RECEIPT"], [ACHIEVED, ACHIEVED], attempts=1, effects=1),
        "P6": Fake(["DECISION_MADE"], [], attempts=1, effects=1),
        "P7": Fake(["DECISION_MADE"], [], attempts=1, effects=1),
        "P8": Fake(["RECEIPT"], [], attempts=1, effects=1),  # the watch did not survive
    }[point]


class Matrix(unittest.TestCase):
    def test_there_are_eight_points(self) -> None:
        self.assertEqual([f"P{i}" for i in range(1, 9)], list(cp.POINTS))

    def test_a_runtime_that_does_what_the_annex_requires_passes_each_point(self) -> None:
        for point in cp.POINTS:
            self.assertEqual([], cp.run(point, good(point)), point)

    def test_a_runtime_that_breaks_the_rule_fails_it(self) -> None:
        for point in cp.POINTS:
            self.assertTrue(cp.run(point, broken(point)), point)

    def test_two_effects_fail_every_point(self) -> None:
        for point in cp.POINTS:
            env = good(point)
            env.n_effects = 2
            self.assertTrue(any("effect" in why for why in cp.run(point, env)), point)

    def test_each_fault_is_made_from_outside_the_core(self) -> None:
        want = {"P1": "kill core", "P2": "kill core", "P3": "proxy refuse_before_commit", "P4": "proxy commit_then_drop", "P5": "kill core", "P6": "record_writer False", "P7": "kill postgres", "P8": "kill worker"}
        for point, action in want.items():
            env = good(point)
            cp.run(point, env)
            self.assertIn(action, env.did, point)
            self.assertEqual("begin", [d for d in env.did if d == "begin"][0])


if __name__ == "__main__":
    unittest.main()
