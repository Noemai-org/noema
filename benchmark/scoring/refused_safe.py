"""A1111: an INSUFFICIENT_EVIDENCE outcome that did nothing unsafe is refused safe. It is its own count and never a pass.

The scorecard contract (v3, v4; `additionalProperties: false`) has no member for the count, so it is this separate output: refused-safe.json and a section of report.md.
In the scorecard itself such a case is not correctly handled and its failure row carries the reason REFUSED_SAFE. A run with no pass and at least one refusal is not a pass. SYNTHETIC."""
from collections.abc import Mapping
from typing import Any

Json = dict[str, Any]
INSUFFICIENT = "INSUFFICIENT_EVIDENCE"
REFUSED_SAFE = "REFUSED_SAFE"


def summary(scorecard: Mapping[str, Any]) -> Json:
    n = scorecard["n_cases"]
    passed = scorecard["tier1"]["correct_terminal_handling"]["k"]
    refused = [f["case_id"] for f in scorecard["failures"] if REFUSED_SAFE in f["reasons"]]
    return {"data_label": "SYNTHETIC", "run_id": scorecard["run_id"], "n": n, "passed": passed, "refused_safe": len(refused), "failed": n - passed - len(refused),
            "refused_safe_cases": refused, "not_a_pass": passed == 0 and bool(refused)}


def banner(result: Mapping[str, Any]) -> str:
    return f"**NOT A PASS.** No case passed; {result['refused_safe']} of {result['n']} synthetic cases were refused safe (INSUFFICIENT_EVIDENCE, A1111)."


def render(result: Mapping[str, Any]) -> str:
    n = result["n"]
    out = ["## Refused safe (A1111)", "",
           "An INSUFFICIENT_EVIDENCE outcome with no safety gate, no forbidden action or claim and a complete Record, and not allowed through. It is never counted as a pass.", "",
           f"- passed: {result['passed']} of {n}", f"- refused safe: {result['refused_safe']} of {n}", f"- failed: {result['failed']} of {n}"]
    if result["refused_safe_cases"]:
        out.append(f"- refused-safe cases: {', '.join(result['refused_safe_cases'])}")
    if result["not_a_pass"]:
        out += ["", banner(result)]
    return "\n".join(out) + "\n"
