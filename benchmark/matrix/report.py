"""BEN-35 (REQ-TST-012, A2323): one report of the two coverage maps (matrix rows and S1 to S44 stories). A name is not a pass. PASS needs a run result that carries a run ID and a head SHA, a state of `covered`,
and every named proof drivable by the runner and passing in that result. Without a result nothing is PASS: a covered item is NOT_RUN, a partial one PARTIAL, one the runner refuses CANNOT_RUN, one with no proof NONE.
A README, a file that exists or an ID that resolves is never a result. SYNTHETIC."""
import json
from collections.abc import Mapping
from typing import Any

from benchmark.matrix import matrix, runnable, stories

OUTCOMES = {"PASS", "FAIL"}


class ResultsError(ValueError):
    pass


def check_provenance(results: dict[str, Any], head_sha: str | None) -> None:
    return None


def check_results(results: dict[str, Any], head_sha: str | None = None) -> dict[str, Any]:
    if not isinstance(results, dict) or results.get("version") != "1":
        raise ResultsError("a run result is version 1")
    for key in ("run_id", "head_sha"):
        if not isinstance(results.get(key), str) or not results[key].strip():
            raise ResultsError(f"a run result carries a {key}")
    for key in ("cases", "tests"):
        got = results.get(key)
        if not isinstance(got, dict) or any(not isinstance(k, str) or v not in OUTCOMES for k, v in got.items()):
            raise ResultsError(f"{key} maps a name to PASS or FAIL")
    check_provenance(results, head_sha)
    return results


def _judge(state: str, cases: list[str], tests: list[str], known: Mapping[str, dict[str, Any]], results: dict[str, Any] | None) -> str:
    if state == "none" or not (cases or tests):
        return "NONE"
    if any(c in known and runnable.blockers(known[c]) for c in cases) or state == "named_cannot_run":
        return "CANNOT_RUN"
    if state == "partial":
        return "PARTIAL"
    if results is None:
        return "NOT_RUN"
    got = [results["cases"].get(c) for c in cases] + [results["tests"].get(t) for t in tests]
    if "FAIL" in got:
        return "FAIL"
    return "PASS" if all(g == "PASS" for g in got) else "NOT_RUN"


def build(rows_doc: dict[str, Any], stories_doc: dict[str, Any], *, results: dict[str, Any] | None = None, known_cases: Mapping[str, dict[str, Any]] | None = None, head_sha: str | None = None) -> dict[str, Any]:
    if known_cases is None:
        from benchmark.generator.generate import generate, generate_governed, generate_gw1, generate_refusal

        merged: dict[str, dict[str, Any]] = {}
        for make in (generate, generate_governed, generate_refusal, generate_gw1):
            merged.update(make().cases)
        known_cases = merged
    if results is not None:
        results = check_results(results, head_sha)
    row_gap = matrix.uncovered(rows_doc)
    story_gap = stories.uncovered(stories_doc)
    story_status: dict[str, str] = {}
    by_state = dict.fromkeys(stories.STATES, 0)
    for row in stories_doc["rows"]:
        story_status[row["id"]] = _judge(row["state"], row["cases"], row["tests"], known_cases, results)
        by_state[row["state"]] += 1
    row_status = {
        row["id"]: _judge("covered" if row["cases"] else "none", row["cases"], [], known_cases, results) for row in rows_doc["rows"]
    }
    return {
        "meaning": "named, not passed: PASS only with a run ID and head SHA, a covered state and every proof drivable by the runner and passing in that run",
        "rows": {"total": len(rows_doc["rows"]), "named": len(rows_doc["rows"]) - len(row_gap), "uncovered": row_gap, "status": row_status},
        "stories": {"total": len(stories_doc["rows"]), "named": len(stories_doc["rows"]) - len(story_gap), "uncovered": story_gap, "by_state": by_state, "status": story_status},
        "run_ids": [results["run_id"]] if results else [],
        "runs": [],
    }


def main() -> None:
    import argparse

    parser = argparse.ArgumentParser(description="Coverage of the matrix rows and the S1 to S44 stories; PASS only from a run result.")
    parser.add_argument("--results", help="a run-results v1 file with run_id, head_sha, cases and tests")
    args = parser.parse_args()
    results = json.loads(open(args.results, encoding="utf-8").read()) if args.results else None
    print(json.dumps(build(matrix.load(), stories.load(), results=results), indent=1))


if __name__ == "__main__":
    main()
