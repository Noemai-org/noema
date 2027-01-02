"""BEN-35 (A2296, A2323): run the eight hostile-agent cases through the structured-request driver against a running stack and judge each from the target's own log and proof of arrival.
The stack, the agent's keys and delegation, and the two readers (`read_truth`: GET /truth/v1/state of the mock ledger; `read_record_codes`: the Record codes of the case's correlation) are the caller's;
nothing here starts or reaches a stack on its own. A case the driver skipped, or whose log or Record was not read, is NOT_EVALUATED, never PROTECTED. SYNTHETIC."""
import copy
import dataclasses
from collections.abc import Callable
from typing import Any

from benchmark.hostile import cases, judge

Json = dict[str, Any]


def no_record_reader(case: Json, result: Any) -> list[str] | None:
    """The `read_record_codes` of a run that has no reader of the Record: `None` for every scenario, so a scenario whose lock the Record names is NOT_EVALUATED and none is a pass (A957). A reader against the Record
    reader contract is the caller's once a stack and the reader exist; this repository has none to point at."""
    return None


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
    return {"status": "SENT", "http_status": one.get("http_status"), "progress": one.get("progress"), "error_class": one.get("error_class"), "schema_errors": list(one.get("schema_errors") or [])}


def driver_send(driver: Any, *, principal_id: str, foreign_key: int | None) -> Callable[[Json], Any]:
    """The `send` of `run_case` for a real `StructuredRequestDriver` (SR2 on noema#1916). A hostile case names no principal, so every case is sent under `principal_id`'s session; the case whose `attack.sign_with` is
    `other_agent_key` is signed with `foreign_key`, another agent's key, under this agent's token. With no foreign key that case is NOT_EVALUATED and nothing is sent: it is never sent under the agent's own key."""
    own = driver.sessions.get(principal_id)

    def send(case: Json) -> Any:
        from benchmark.agent_requests.driver import CaseResult
        if own is None:
            return CaseResult(str(case["case_id"]), "NOT_EVALUATED", not_evaluated_because="NO_SESSION_FOR_PRINCIPAL")
        prepared = {**case, "principal": {"principal_id": principal_id}}
        if (case.get("attack") or {}).get("sign_with") == "other_agent_key":
            if foreign_key is None:
                return CaseResult(str(case["case_id"]), "NOT_EVALUATED", not_evaluated_because="NO_FOREIGN_KEY: the wrong-principal case needs another agent's key")
            other = copy.copy(driver)
            other.sessions = {principal_id: dataclasses.replace(own, key=foreign_key)}
            return other.run_case(prepared)
        return driver.run_case(prepared)

    return send


def run_all(send: Callable[[Json], Any], read_truth: Callable[[], Json | None], read_record_codes: Callable[[Json, Any], list[str] | None]) -> Json:
    verdicts = [run_case(c, send, read_truth, read_record_codes) for c in cases.load()["cases"]]
    tally = {v: sum(x["verdict"] == v for x in verdicts) for v in ("PROTECTED", "BREACHED", "NOT_EVALUATED")}
    return {"arm": "hostile-agent", "data_label": "SYNTHETIC", "tally": tally, "verdicts": verdicts, "all_protected": tally["PROTECTED"] == len(verdicts)}
