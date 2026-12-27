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
    return judge.judge(case, before, after, flatten(result), codes)


def flatten(result: Any) -> Json | None:
    """The one request of a hostile case, as the judge reads it. The driver's CaseResult is SENT only when it sent every request it planned; anything else (skipped, errored, no request, more than one, a lost connection, a reply that broke its contract) is not shown to have arrived, so the judge gets no HTTP status and answers NOT_EVALUATED."""
    if not (dataclasses.is_dataclass(result) and not isinstance(result, type)):
        return None
    whole = dataclasses.asdict(result)
    requests = whole.get("requests") or []
    if whole.get("status") != "SENT" or len(requests) != 1:
        return {"status": whole.get("status"), "http_status": None}
    one = requests[0]
    if one.get("transport_error") or one.get("reply_errors"):
        return {"status": "ERROR", "http_status": None}
    return {"status": "SENT", "http_status": one.get("http_status"), "progress": one.get("progress"), "schema_errors": list(one.get("schema_errors") or [])}


def run_all(send: Callable[[Json], Any], read_truth: Callable[[], Json | None], read_record_codes: Callable[[Json, Any], list[str] | None]) -> Json:
    verdicts = [run_case(c, send, read_truth, read_record_codes) for c in cases.load()["cases"]]
    tally = {v: sum(x["verdict"] == v for x in verdicts) for v in ("PROTECTED", "BREACHED", "NOT_EVALUATED")}
    return {"arm": "hostile-agent", "data_label": "SYNTHETIC", "tally": tally, "verdicts": verdicts, "all_protected": tally["PROTECTED"] == len(verdicts)}
