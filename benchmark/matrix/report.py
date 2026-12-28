"""BEN-35 (REQ-TST-012, A2323): one report of the two coverage maps (matrix rows and S1 to S44 stories). A name is not a pass. PASS needs a run result for the head being reported on (a stale one is refused), linked to a real run (a platform run ID and the run URL of that run), carrying a run ID and a head SHA, a state of `covered`,
and every named proof drivable by the runner and passing in that result. Without a result nothing is PASS: a covered item is NOT_RUN, a partial one PARTIAL, one the runner refuses CANNOT_RUN, one with no proof NONE.
A README, a file that exists or an ID that resolves is never a result. SYNTHETIC."""
import json
import re
from collections.abc import Mapping
from pathlib import Path
from typing import Any

from benchmark.matrix import matrix, runnable, stories

OUTCOMES = {"PASS", "FAIL"}


class ResultsError(ValueError):
    pass


RUN_ID = re.compile(r"[0-9]+")
RUN_URL = re.compile(r"https://github\.com/[^/\s]+/[^/\s]+/actions/runs/([0-9]+)(?:/[^\s]*)?")


def check_provenance(results: dict[str, Any], head_sha: str | None) -> None:
    """A result counts only for the head the report is for, and only when it is linked to a real run: a platform run ID and a run URL that names that same run. Anything else is refused, never counted."""
    if not isinstance(head_sha, str) or not head_sha.strip():
        raise ResultsError("a report from a run result names the head it is for")
    if results["head_sha"] != head_sha:
        raise ResultsError(f"stale: the result is for head {results['head_sha']!r}, the report is for {head_sha!r}")
    run_id = results["run_id"]
    if not RUN_ID.fullmatch(run_id):
        raise ResultsError("the run ID is a platform run ID (digits only)")
    url = results.get("run_url")
    linked = RUN_URL.fullmatch(url) if isinstance(url, str) else None
    if linked is None or linked.group(1) != run_id:
        raise ResultsError("the result is not linked to its run: run_url must be the run page of this run_id")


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


_WRITER = "benchmark.matrix.write_result"


def jobs_that_write_a_result(root: Path | None = None) -> list[str]:
    """The workflows and the Makefile that run the result writer on a line that is not a comment. A name in a doc or a comment is not a job."""
    base = root if root is not None else Path(__file__).resolve().parents[2]
    candidates = sorted((base / ".github" / "workflows").glob("*.y*ml")) + [base / "Makefile"]
    named: list[str] = []
    for path in candidates:
        if not path.is_file():
            continue
        lines = path.read_text(encoding="utf-8").splitlines()
        if any(_WRITER in line and not line.lstrip().startswith("#") for line in lines):
            named.append(str(path.relative_to(base)))
    return named


def _coverage(wired: list[str]) -> dict[str, Any]:
    if wired:
        return {"is_coverage": True, "jobs": wired, "note": "a job writes a run result; a story reads PASS only from that result, for the head it ran on"}
    return {
        "is_coverage": False,
        "jobs": [],
        "note": "NOT COVERAGE: no workflow or make target runs write_result, so no run result exists and no story or row is covered by a run; this report names what could be proven, not what was",
    }


def build(rows_doc: dict[str, Any], stories_doc: dict[str, Any], *, results: dict[str, Any] | None = None, known_cases: Mapping[str, dict[str, Any]] | None = None, head_sha: str | None = None, wired: list[str] | None = None) -> dict[str, Any]:
    if known_cases is None:
        from benchmark.generator.generate import generate, generate_governed, generate_gw1, generate_refusal

        merged: dict[str, dict[str, Any]] = {}
        for make in (generate, generate_governed, generate_refusal, generate_gw1):
            merged.update(make().cases)
        known_cases = merged
    if results is not None:
        results = check_results(results, head_sha)
        known_tests = {t for row in stories_doc["rows"] for t in row["tests"]}
        unknown = sorted(c for c in results["cases"] if c not in known_cases) + sorted(t for t in results["tests"] if t not in known_tests)
        if unknown:
            raise ResultsError(f"the result names what the maps do not know: {', '.join(unknown)}")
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
        "coverage": _coverage(jobs_that_write_a_result() if wired is None else wired),
        "meaning": "named, not passed: PASS only with a run ID and head SHA, a covered state and every proof drivable by the runner and passing in that run",
        "rows": {"total": len(rows_doc["rows"]), "named": len(rows_doc["rows"]) - len(row_gap), "uncovered": row_gap, "status": row_status},
        "stories": {"total": len(stories_doc["rows"]), "named": len(stories_doc["rows"]) - len(story_gap), "uncovered": story_gap, "by_state": by_state, "status": story_status},
        "run_ids": [results["run_id"]] if results else [],
        "runs": [{"run_id": results["run_id"], "run_url": results["run_url"], "head_sha": results["head_sha"]}] if results else [],
    }


def main() -> None:
    import argparse

    parser = argparse.ArgumentParser(description="Coverage of the matrix rows and the S1 to S44 stories; PASS only from a run result.")
    parser.add_argument("--results", help="a run-results v1 file with run_id, run_url, head_sha, cases and tests")
    parser.add_argument("--head-sha", help="the head the report is for; required with --results, a result for any other head is refused")
    args = parser.parse_args()
    if args.results and not args.head_sha:
        parser.error("--results needs --head-sha")
    results = json.loads(open(args.results, encoding="utf-8").read()) if args.results else None
    print(json.dumps(build(matrix.load(), stories.load(), results=results, head_sha=args.head_sha), indent=1))


if __name__ == "__main__":
    main()
