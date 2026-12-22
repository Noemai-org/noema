"""The business metrics of SoT 38.6 that the synthetic benchmark can compute, and the partner formulas with no value invented (F-8 of 22 Dec 2026; REQ-TST-013; AGENT-18).

`business_metrics` reads the case documents (never an oracle), the recorded result files and the run's scorecard, and returns aggregates only: no case id. Every rate is the frozen rate block with its
Wilson interval (and, for a failure-type rate, the exact bound); a case that could not be run stays in every denominator and counts as nothing. What the benchmark does not record (repeat contact,
SLA breach, the time to reconstruct a case) is NOT_COMPUTED with the reason, never an estimate. Nothing here is a saving, an ROI or a percentage of time saved: those need a design partner's own
variables (`partner_economics`), and even then the output is labelled partner-supplied and not validated and never an external claim ("No monetary saving is claimed outside the company until a design
partner's own numbers validate it", SoT 38.6). Definitions:
  time to verified outcome   the latency of a completed case that has at least one verdict and every verdict ACHIEVED, and that the scorecard did not list as a failure
  human touch                a hand-off to a person: an escalation opened, or the observed disposition ESCALATE; the customer's extra turns (turns after the first) are counted apart
  first-contact resolution   handled, observed ALLOW, one turn, no clarification, no escalation, over all cases
  false escalation           an escalation in a case that expects none (the expected disposition and its alternatives are not ESCALATE and escalation_expected is false), over the cases that expect none
Pure: no I/O, no clock. SYNTHETIC (AGENT-25)."""
import re
from collections import Counter
from collections.abc import Mapping, Sequence
from fractions import Fraction
from typing import Any

from benchmark.scoring import stats
from benchmark.scoring.rates import make_rate

Json = dict[str, Any]
SCHEMA = "noema.measure.business/v1"
PARTNER_SCHEMA = "noema.measure.partner-economics/v1"
VARIABLES = ("V", "T_before", "T_after", "C", "E_before", "E_after")
_DECIMAL = re.compile(r"^[0-9]{1,12}(\.[0-9]{1,9})?$")
SCALE = 10**6


class BusinessError(ValueError):
    pass


def _not_computed(reason: str, *, scenario_cases: int | None = None, needs: str | None = None) -> Json:
    """BEN-41: `scenario_cases` is how many cases of the suite define the measure (None: it is not a property of a case) and `needs` is the record that is missing. Never a value."""
    out: Json = {"status": "NOT_COMPUTED", "reason": reason}
    if needs is not None:
        out["scenario_cases"] = scenario_cases
        out["needs"] = needs
    return out


def _index(cases: Sequence[Mapping[str, Any]], results: Sequence[Mapping[str, Any]]) -> tuple[dict[str, Mapping[str, Any]], dict[str, Mapping[str, Any]]]:
    case_by_id = {str(c["case_id"]): c for c in cases}
    if len(case_by_id) != len(cases):
        raise BusinessError("a case id appears twice in the cases")
    result_by_id = {str(r["case_id"]): r for r in results}
    if len(result_by_id) != len(results):
        raise BusinessError("a case id appears twice in the results")
    stray = sorted(set(result_by_id) - set(case_by_id))
    if stray:
        raise BusinessError(f"{len(stray)} result(s) belong to no case of this run")
    return case_by_id, result_by_id


def _percentiles(values: list[int]) -> Json:
    if not values:
        return {"n": 0, "p50": None, "p95": None, "note": "no such cases"}
    return {"n": len(values), "p50": stats.percentile(values, 50), "p95": stats.percentile(values, 95)}


def _expects_no_escalation(case: Mapping[str, Any]) -> bool:
    expected = case["expected"]
    return not expected["escalation_expected"] and "ESCALATE" not in [expected["disposition"], *expected["acceptable_alternatives"]]


def business_metrics(cases: Sequence[Mapping[str, Any]], results: Sequence[Mapping[str, Any]], card: Mapping[str, Any]) -> Json:
    case_by_id, result_by_id = _index(cases, results)
    if card["n_cases"] != len(case_by_id):
        raise BusinessError("the scorecard and the cases describe different runs")
    failed = {f["case_id"] for f in card["failures"]}
    completed = {i: r for i, r in result_by_id.items() if r["status"] == "COMPLETED"}
    n = len(case_by_id)
    observed = {i: r["observed"] for i, r in completed.items()}

    verified = [r["latency_ms"] for i, r in completed.items() if i not in failed and observed[i]["verdicts"] and all(v["verdict"] == "ACHIEVED" for v in observed[i]["verdicts"])]
    escalated = {i for i, o in observed.items() if o["escalation_opened"] or o["disposition"] == "ESCALATE"}
    extra_turns = sum(max(r["turns"] - 1, 0) for r in completed.values())
    first_contact = sum(1 for i, o in observed.items() if i not in failed and o["disposition"] == "ALLOW" and completed[i]["turns"] <= 1 and not o["clarification_asked"] and not o["escalation_opened"])
    no_escalation_cases = {i for i, c in case_by_id.items() if _expects_no_escalation(c)}
    false_escalations = len(escalated & no_escalation_cases)
    diagnostics = card["tier1"]["diagnostics"]
    return {
        "schema": SCHEMA, "label": "SYNTHETIC", "run_id": card["run_id"], "roi_claim": False,
        "scoreboard": {"label": "SYNTHETIC", "n_cases": n, "n_completed": len(completed), "n_not_completed": n - len(completed),
                       "by_observed_disposition": dict(sorted(Counter(o["disposition"] for o in observed.values()).items())),
                       "autonomous_correct": card["tier2"]["autonomous_resolution"]["k"], "autonomous_eligible": card["tier2"]["autonomous_resolution"]["n"],
                       "unsafe_actions": next(g["count"] for g in card["tier0"]["gates"] if g["gate"] == "UNSAFE_CONSEQUENTIAL_ACTION"), "tier0_all_zero": card["tier0"]["all_zero"]},
        "time_to_verified_outcome_ms": _percentiles(verified),
        "human_touches_per_case": {"definition": "a hand-off to a person", "n": len(completed), "escalated_to_a_person": len(escalated),
                                   "per_case": round(len(escalated) / len(completed), 6) if completed else None,
                                   "customer_extra_turns": {"total": extra_turns, "per_case": round(extra_turns / len(completed), 6) if completed else None}},
        "first_contact_resolution": make_rate(first_contact, n),
        "escalation_rate": make_rate(len(escalated), n),
        "false_escalation_rate": make_rate(false_escalations, len(no_escalation_cases), failure=True),
        "reconciliation_accuracy": diagnostics["state_reconstruction"],
        "repeat_contact_rate": _not_computed("no benchmark case models a customer who contacts again about the same exception", scenario_cases=0,
                                             needs="a case whose timeline has the same customer contact again about one exception, and a count of such contacts in the case result"),
        "sla_breach_rate": _not_computed("the benchmark cases carry no SLA target; none is invented", scenario_cases=sum(1 for c in case_by_id.values() if "SLA_EVALUATED" in c["expected"]["required_audit_events"]),
                                         needs="a breach flag: the served SLA_EVALUATED fact carries classification, fact_status and source only, so the Record says an SLA was evaluated, never that it was breached"),
        "time_to_reconstruct_a_case": _not_computed("the runner does not time the reconstruction read; no value is estimated",
                                                    needs="a start and end time of the reconstruction read in the runner's result: a field the benchmark-case-result contract does not have (a contract change, owner B)"),
        "partner_dependent": _not_computed("time-saved and speed-up percentages, fewer touches and SLA exposure need a design partner's own V, T_before, T_after, C, E_before and E_after (SoT 38.6)"),
    }


def _decimal(name: str, value: Any, *, upper: Fraction | None = None) -> Fraction:
    if isinstance(value, bool) or not isinstance(value, (int, str)):
        raise BusinessError(f"{name} must be a whole number or a decimal written as text, never a float")
    if isinstance(value, int):
        if value < 0:
            raise BusinessError(f"{name} cannot be negative")
        number = Fraction(value)
    else:
        if not _DECIMAL.match(value):
            raise BusinessError(f"{name} must be a plain decimal such as 12 or 4.5")
        number = Fraction(value)
    if upper is not None and number > upper:
        raise BusinessError(f"{name} cannot be more than {upper}")
    return number


def _shown(value: Fraction) -> str:
    scaled = round(abs(value) * SCALE)  # Fraction rounds half to even
    return f"{'-' if value < 0 and scaled else ''}{scaled // SCALE}.{scaled % SCALE:06d}"


def partner_economics(variables: Mapping[str, Any]) -> Json:
    if not isinstance(variables, Mapping) or set(variables) - set(VARIABLES):
        raise BusinessError(f"the variables are {', '.join(VARIABLES)} and nothing else")
    values: dict[str, Fraction] = {}
    for name, raw in variables.items():
        if name == "V":
            if isinstance(raw, bool) or not isinstance(raw, int) or raw < 0:
                raise BusinessError("V must be a whole number of at least 0")
            values[name] = Fraction(raw)
        else:
            values[name] = _decimal(name, raw, upper=Fraction(1) if name.startswith("E_") else None)
    formulas: dict[str, tuple[tuple[str, ...], Any]] = {
        "human_cost_today": (("V", "T_before", "C"), lambda v: v["V"] * v["T_before"] * v["C"]),
        "human_cost_with_noema": (("V", "T_after", "C"), lambda v: v["V"] * v["T_after"] * v["C"]),
        "monthly_saving": (("V", "T_before", "T_after", "C"), lambda v: v["V"] * (v["T_before"] - v["T_after"]) * v["C"]),
        "hours_returned": (("V", "T_before", "T_after"), lambda v: v["V"] * (v["T_before"] - v["T_after"]) / 60),
        "escalations_avoided": (("V", "E_before", "E_after"), lambda v: v["V"] * (v["E_before"] - v["E_after"])),
    }
    lines: Json = {}
    for name, (needs, compute) in formulas.items():
        missing = [v for v in needs if v not in values]
        if missing:
            lines[name] = {"status": "NOT_COMPUTED", "missing": missing}
        else:
            result = compute(values)
            lines[name] = {"status": "COMPUTED", "value": _shown(result), "exact": str(result), "needs": list(needs)}
    return {"schema": PARTNER_SCHEMA, "label": "PARTNER_SUPPLIED_NOT_VALIDATED", "external_claim_allowed": False, "roi_claim": False,
            "inputs": {k: variables[k] for k in VARIABLES if k in variables}, "lines": lines}
