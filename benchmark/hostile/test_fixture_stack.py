"""SBX-04: a stack for the Go executor's test (services/core/sandbox/process_test.go): a send that reaches the lock and a target log at its seed, like the hostile suite's own tests. SYNTHETIC. Not a product path."""
from typing import Any

from benchmark.hostile.test_attack_run import Stack


def fixture_stack() -> tuple[Any, Any, Any]:
    s = Stack()
    return s.send, s.read_truth, s.read_codes
