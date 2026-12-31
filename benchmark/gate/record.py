"""GOV-12 preparation: the evidence part of the G3 gate record, built from checklist rows. It is a reading of evidence, not the gate record: the gate record is filled at the G3
review, from evidence on screen, and signed there (plan §3.1; `docs/poc/execution/gates/G3.md` says never pre-fill).

A row is PASS only when its evidence carries a linked check-run, an Actions run URL of the form `https://github.com/<owner>/<repo>/actions/runs/<number>`. A PASS without one is
written as OPEN with the reason. The held-on time, the review, the outcome, the regression cases and every signature are written NOT FILLED; this module has no input for them and
decides none of them. SYNTHETIC in tests."""
import re
from typing import Any

Json = dict[str, Any]
STATES = ("PASS", "OPEN", "NOT_EVALUATED")
NOT_FILLED = "NOT FILLED: Founder/reviewer to complete"
SECTIONS_FOR_HUMANS = ("Held on", "Deciders' review", "Outcome", "Regression cases added", "Signatures")
RUN_LINK = re.compile(r"https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/actions/runs/[0-9]+")
ROW = re.compile(r"^\|\s*(\d+)\s*\|(.*)\|\s*([A-Z_]+)\s*\|(.*)\|\s*$")


def parse_checklist(text: str) -> list[Json]:
    rows: list[Json] = []
    for line in text.splitlines():
        match = ROW.match(line)
        if match is None:
            continue
        number, condition, state, evidence = match.groups()
        if state not in STATES:
            raise ValueError(f"row {number}: unknown state {state!r}")
        rows.append({"n": int(number), "condition": condition.strip(), "state": state, "evidence": evidence.strip()})
    if not rows:
        raise ValueError("no checklist rows found")
    return rows


def _checked(row: Json) -> Json:
    if row["state"] == "PASS" and RUN_LINK.search(row["evidence"]) is None:
        return {**row, "state": "OPEN", "evidence": f"{row['evidence']} (PASS was claimed without a linked check-run, so it is OPEN)"}
    return row


def build(rows: list[Json]) -> str:
    checked = [_checked(r) for r in rows]
    tally = ", ".join(f"{state} {sum(1 for r in checked if r['state'] == state)}" for state in STATES)
    lines = [
        "# Gate record: G3 Hardened (evidence reading, SYNTHETIC; not the gate record)",
        "",
        "This is a reading of evidence prepared before the review. It is not the gate record: the gate record is filled at the G3 review and signed there.",
        "",
        f"Summary after the check-run rule: {tally}.",
        "",
        "| # | Condition | State | Evidence and what is missing |",
        "|---|---|---|---|",
        *[f"| {r['n']} | {r['condition']} | {r['state']} | {r['evidence']} |" for r in checked],
        "",
        *[f"- {section}: {NOT_FILLED}" for section in SECTIONS_FOR_HUMANS],
        "",
    ]
    return "\n".join(lines)
