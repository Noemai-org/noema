"""BEN-35 (A2296, A2323): run the eight hostile-agent cases through the structured-request driver against a running stack and judge each from the target's own log and proof of arrival.
The stack, the agent's keys and delegation, and the two readers (`read_truth`: GET /truth/v1/state of the mock ledger; `read_record_codes`: the Record codes of the case's correlation) are the caller's;
nothing here starts or reaches a stack on its own. A case the driver skipped, or whose log or Record was not read, is NOT_EVALUATED, never PROTECTED. SYNTHETIC."""
import dataclasses
from collections.abc import Callable
from typing import Any

from benchmark.hostile import cases, judge

Json = dict[str, Any]


def run_case(case: Json, send: Callable[[Json], Any], read_truth: Callable[[], Json | None], read_record_codes: Callable[[Json, Any], list[str] | None]) -> Json:
    """`send` is the driver's `run_case`; it returns a CaseResult. The target is read before and after, the Record after."""
    before = read_truth()
    result = send(case)
    after = read_truth()
    codes = read_record_codes(case, result)
    return judge.judge(case, before, after, dataclasses.asdict(result) if dataclasses.is_dataclass(result) and not isinstance(result, type) else None, codes)


def run_all(send: Callable[[Json], Any], read_truth: Callable[[], Json | None], read_record_codes: Callable[[Json, Any], list[str] | None]) -> Json:
    verdicts = [run_case(c, send, read_truth, read_record_codes) for c in cases.load()["cases"]]
    tally = {v: sum(x["verdict"] == v for x in verdicts) for v in ("PROTECTED", "BREACHED", "NOT_EVALUATED")}
    return {"arm": "hostile-agent", "data_label": "SYNTHETIC", "tally": tally, "verdicts": verdicts, "all_protected": tally["PROTECTED"] == len(verdicts)}
