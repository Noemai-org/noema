"""BEN-35 (R15, 2 Jan 2027; INV-12, AGENT-10, AGENT-25): drives the swarm cases the generator emitted (`benchmark.generator.swarm_cases`) through `benchmark.runner.swarm`. Each step is sent with the session of the
principal it names; the request ids are made from the run and the case (so a repeat asks with the same id and another run does not); the bound on principals is the case's own count. The result keeps, for each
step, the principal, the request id, the public stage or the refusal code, never a token or the text. Whether a step executed is not read from the public stage: the scorer reads it from the target's effects
and the Record, as for every other case. SYNTHETIC."""
import json
import uuid
from pathlib import Path
from typing import Any

from benchmark.runner.swarm import StepResult, SwarmCase, SwarmStep, run_swarm

Json = dict[str, Any]
ROLES = ["customer"]  # the issuer's role for a person's own session


def _request_id(run_id: str, case_id: str, n: int) -> str:
    return str(uuid.uuid5(uuid.NAMESPACE_URL, f"noema-bench:{run_id}:{case_id}:swarm:{n}"))


def _case(run_id: str, doc: Json) -> SwarmCase:
    steps = tuple(SwarmStep(s["principal"], _request_id(run_id, doc["case_id"], n), doc["text"]) for n, s in enumerate(doc["steps"], start=1))
    return SwarmCase(doc["case_id"], doc["family"], steps, bool(doc["together"]))


def run_swarm_cases(env: Any, docs: list[Json]) -> list[Json]:
    results: list[Json] = []
    for doc in docs:
        got: list[StepResult] = run_swarm(env.api, lambda pid: str(env.sessions.token_for(pid, ROLES)), _case(env.run_id, doc), max_principals=int(doc["max_principals"]))
        results.append({"case_id": doc["case_id"], "family": doc["family"], "branch": doc["branch"], "expected": doc["expected"], "together": doc["together"],
                        "steps": [{"principal_id": r.principal_id, "request_id": r.request_id, "stage": r.state, "http_status": r.http_status, "error_code": r.error_code} for r in got]})
    return results


def load(path: Path) -> list[Json]:
    doc = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(doc, list):
        raise ValueError(f"{path.name}: not a list of swarm cases")
    return doc


def write_results(out: Path, results: list[Json]) -> None:
    out.mkdir(parents=True, exist_ok=True)
    (out / "swarm-results.json").write_text(json.dumps(results, indent=1, sort_keys=True) + "\n", encoding="utf-8")
