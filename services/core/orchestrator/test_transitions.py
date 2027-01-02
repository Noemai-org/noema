"""transitions.yaml against PERD §28.2 (REQ-STM-001): every arrow of the PERD has a row, and every row is an arrow of the PERD.

The PERD text is the vendored extract perd-28-2-state-machine.md, re-pointed by tools/vendor/repoint_docs.py. Run:
python3 -I -m unittest discover -s services/core/orchestrator -p 'test_*.py'
"""
import re
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROW = re.compile(r'^  - \{from: ([A-Z_]+), to: ([A-Z_]+), on: "([^"]+)"\}$')
STATE = re.compile(r"\b[A-Z][A-Z_]{2,}\b")
# Capitalised words of an exit line that name an event or a routing target, never a state: not arrows (PERD v1.21, EXPLAINING_BLOCKED).
NOT_STATES = {"DECISION_MADE", "OPS"}
# A2137 (TRU-RELEASE-2c, Interim until the PERD says so): a SHADOW case ends in SHADOWED, a terminal state of its own, entered only from EVALUATING. The PERD text above has not got it yet, so the one state and the
# one arrow are named here, exactly, and nothing else may differ from the PERD: any other state or arrow that is not in the PERD still fails.
RULED_STATES = {"SHADOWED"}
RULED_ARROWS = {("EVALUATING", "SHADOWED")}


# A1882 (docs/decisions/DEC-2026-12-24-rulings-a1850-a1876.md, with A1852 and A1869): no state reaches ESCALATED except ESCALATING. PERD v1.42 §28.2 says so, but it is a proposed version and the
# vendored extract follows the last version in force, so the ruling governs until then (A448) and is applied here, arrow by arrow. When the extract is re-pointed to a PERD that carries the change,
# test_every_ruled_arrow_is_still_in_the_vendored_text fails, and this set is deleted.
RULED_TO_ESCALATING = {"REJECTED_AT_GATE", "AWAITING_CLARIFICATION", "BLOCKED_UNKNOWN", "EXPLAINING"}


def in_force(arrows):
    """The PERD's arrows with A1882 applied."""
    return {(f, "ESCALATING" if t == "ESCALATED" and f in RULED_TO_ESCALATING else t) for f, t in arrows}


def yaml_rows():
    rows = []
    for line in (HERE / "transitions.yaml").read_text().splitlines():
        if line.startswith("  - "):
            m = ROW.match(line)
            assert m, f"unreadable row: {line}"
            rows.append(m.groups())
    return rows


def perd_arrows():
    """(from, to) pairs read from every state's 'Exit and allowed next states' line.

    The targets are the capitalised words of the line's first sentence (parentheses and tags removed: they carry causes), up to the first '. ' or end of
    line. Later sentences state prohibitions ("It never returns to EXPLAINING"), which are not arrows. A word that is not a state of the PERD must be in
    NOT_STATES (an event or a routing target); any other unknown word fails, so a mistyped target cannot be silently dropped.
    """
    text = (HERE / "perd-28-2-state-machine.md").read_text()
    lines = text.splitlines()
    states = [m.group(1) for m in (re.match(r"^\*\*([A-Z_]+)\*\*", l) for l in lines) if m and m.group(1) != "FROZEN"]  # FROZEN is a flag, not a state
    arrows, current = set(), None
    for line in lines:
        head = re.match(r"^\*\*([A-Z_]+)\*\*", line)
        if head and head.group(1) != "FROZEN":
            current = head.group(1)
        elif current and line.startswith("- Exit and allowed next states:"):
            body = line.split(":", 1)[1]
            body = re.sub(r"\([^)]*\)|\[[^\]]*\]", " ", body)
            body = re.split(r"\.(?:\s|$)", body.strip(), maxsplit=1)[0]
            for word in STATE.findall(body):
                if word in states:
                    arrows.add((current, word))
                elif word not in NOT_STATES:
                    raise AssertionError(f"{current}: '{word}' in the exit line is neither a state nor in NOT_STATES")
    return states, arrows


class Transitions(unittest.TestCase):
    def test_every_perd_arrow_has_a_row_and_every_row_is_a_perd_arrow(self):
        _, arrows = perd_arrows()
        arrows = in_force(arrows)
        rows = {(f, t) for f, t, _ in yaml_rows()}
        self.assertEqual(sorted(arrows - rows), [], "PERD arrows with no row")
        self.assertEqual(sorted(rows - arrows), sorted(RULED_ARROWS), "rows that are not PERD arrows, which are exactly the ruled ones (A2137)")

    def test_every_ruled_arrow_is_still_in_the_vendored_text(self):
        _, arrows = perd_arrows()
        self.assertEqual(sorted(f for f, t in arrows if t == "ESCALATED"), sorted(RULED_TO_ESCALATING | {"ESCALATING"}))

    def test_only_escalating_reaches_escalated(self):
        self.assertEqual([f for f, t, _ in yaml_rows() if t == "ESCALATED"], ["ESCALATING"])

    def test_the_perd_has_the_expected_number_of_arrows(self):
        _, arrows = perd_arrows()
        self.assertEqual(len(arrows), 43)  # distinct (from, to) pairs; AWAITING_CONFIRMATION to EVALUATING has two causes (ACCEPT, EXPIRED), so 44 rows

    def test_every_state_of_the_perd_is_declared_and_every_declared_state_is_used(self):
        states, _ = perd_arrows()
        declared = re.search(r"^states: \[(.*)\]$", (HERE / "transitions.yaml").read_text(), re.M).group(1).split(", ")
        self.assertEqual(sorted(declared), sorted(set(states) | RULED_STATES))
        used = {x for f, t, _ in yaml_rows() for x in (f, t)}
        self.assertLessEqual(used, set(declared))

    def test_every_row_has_a_cause_and_no_row_repeats(self):
        rows = yaml_rows()
        self.assertTrue(all(cause.strip() for _, _, cause in rows))
        self.assertEqual(len(rows), len(set(rows)))

    def test_nothing_leaves_expired_and_only_listed_states_are_terminal(self):
        rows = yaml_rows()
        self.assertEqual([r for r in rows if r[0] == "EXPIRED"], [])
        leaving = {f for f, _, _ in rows}
        self.assertEqual(sorted(set(re.search(r"^states: \[(.*)\]$", (HERE / "transitions.yaml").read_text(), re.M).group(1).split(", ")) - leaving),
                         ["COMPLETED", "EXPIRED", "REJECTED", "SHADOWED"])  # EXPLAINING_BLOCKED is no longer terminal (E4); SHADOWED is the end of a SHADOW case (A2137)


if __name__ == "__main__":
    unittest.main()
