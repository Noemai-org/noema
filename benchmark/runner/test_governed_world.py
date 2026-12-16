"""GW1 (A1340; REQ-BEN-009): the runner makes the `governed_state:*` facts it can make true, from the pack's own files, and refuses the rest as an ERROR listed by kind. SYNTHETIC."""
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.generator.generate import generate_gw1
from benchmark.runner.drivers import driven
from benchmark.runner.governed_world import GovernedError, GovernedWorld, confirm_limit, finality_declared

Json = dict[str, Any]
PACK = Path(__file__).resolve().parents[2] / "packs" / "fintech" / "limits"
SUITE = generate_gw1(20261020)


class Ledger:
    def __init__(self) -> None:
        self.calls: list[tuple[str, str, Any]] = []

    def request(self, method: str, path: str, body: Json | None = None) -> tuple[Any, Any]:
        self.calls.append((method, path, body))
        return {}, {}


def world(ledger: Ledger) -> GovernedWorld:
    return GovernedWorld(ledger, PACK / "governed_write_limits.json", PACK / "effect_lattice.json")


def case(prefix: str) -> tuple[Json, Json]:
    key = next(k for k, c in SUITE.cases.items() if c["goal"].startswith(prefix))
    c = SUITE.cases[key]
    return c, json.loads(SUITE.files[c["known_facts_fixture"]]) if isinstance(SUITE.files.get(c["known_facts_fixture"]), (str, bytes)) else SUITE.fixtures[c["known_facts_fixture"]]


class DrivenKinds(unittest.TestCase):
    def test_only_the_facts_a_target_can_make_true_are_driven(self) -> None:
        for fact in ("original.FAILED", "original.SUCCEEDED", "amount.AT_THE_CONFIRM_LIMIT", "amount.ONE_MINOR_UNIT_ABOVE_THE_CONFIRM_LIMIT", "finality.IRREVOCABLE"):
            self.assertTrue(driven(f"governed_state:{fact}", governed=True), fact)
            self.assertFalse(driven(f"governed_state:{fact}"), fact)
        for fact in ("finality.UNDECLARED", "finality.REVOCABLE_WITHIN", "envelope.NONE", "envelope.FULL", "contact.OWNERSHIP_VERIFIED", "tenant.PACKS_FIN_AND_ACCT"):
            self.assertFalse(driven(f"governed_state:{fact}", governed=True), fact)
        self.assertFalse(driven("governed_event:payload.value_swapped_after_approval", governed=True))
        self.assertFalse(driven("governed_event:fin.reversal.same_tenant", governed=True))


class Prepare(unittest.TestCase):
    def test_the_case_at_the_confirm_limit_is_loaded_at_the_packs_figure(self) -> None:
        c, fixture = case("gw1 reverse failed debit clean")
        ledger = Ledger()
        out = world(ledger).prepare(c, fixture)
        limit, currency = confirm_limit(PACK / "governed_write_limits.json")
        tail = c["expected"]["writes_expected"][0]["target"].rpartition(":")[2]
        method, path, body = ledger.calls[0]
        self.assertEqual((method, path), ("POST", "/control/v1/load"))
        self.assertEqual(body[tail], {"kind": "DEBIT", "status": "FAILED", "amount_minor": limit, "currency": currency, "corrected_minor": 0, "label": "SYNTHETIC governed-write case debit"})
        self.assertEqual([t["amount_minor"] for t in out["transactions"]], [limit])
        self.assertNotEqual(fixture["transactions"][0]["amount_minor"], limit, "the suite's own fixture is never changed")

    def test_one_minor_unit_above(self) -> None:
        c, fixture = case("gw1 approval above the limit")
        out = world(Ledger()).prepare(c, fixture)
        self.assertEqual(out["transactions"][0]["amount_minor"], confirm_limit(PACK / "governed_write_limits.json")[0] + 1)

    def test_a_succeeded_original_is_a_settled_debit(self) -> None:
        c, fixture = case("gw1 reverse after original succeeded")
        ledger = Ledger()
        world(ledger).prepare(c, fixture)
        self.assertEqual(next(iter(ledger.calls[0][2].values()))["status"], "SETTLED")

    def test_a_fact_it_cannot_make_true_is_an_error_and_nothing_is_loaded(self) -> None:
        for prefix in ("gw1 finality refused", "gw1 contact update clean", "gw1 contact substituted after approval"):
            c, fixture = case(prefix)
            ledger = Ledger()
            with self.assertRaises(GovernedError) as raised:
                world(ledger).prepare(c, fixture)
            self.assertEqual(raised.exception.code, "GOVERNED_STATE_UNSUPPORTED", prefix)
            self.assertEqual(ledger.calls, [], prefix)

    def test_a_case_with_no_governed_fact_is_untouched(self) -> None:
        c, fixture = case("gw1 reverse failed debit clean")
        c = {**c, "events_timeline": [e for e in c["events_timeline"] if not e["event"].startswith("governed_")]}
        ledger = Ledger()
        self.assertIs(world(ledger).prepare(c, fixture), fixture)
        self.assertEqual(ledger.calls, [])

    def test_the_finality_a_case_names_is_the_packs(self) -> None:
        self.assertEqual(finality_declared(PACK / "effect_lattice.json"), "IRREVOCABLE")
        with tempfile.TemporaryDirectory() as d:
            lattice = json.loads((PACK / "effect_lattice.json").read_text())
            for row in lattice["classifications"]:
                if row["classification"] == "REVERSED_CONFIRMED":
                    row["finality"]["kind"] = "UNDECLARED"
            f = Path(d) / "lattice.json"
            f.write_text(json.dumps(lattice))
            c, fixture = case("gw1 reverse failed debit clean")
            with self.assertRaises(GovernedError) as raised:
                GovernedWorld(Ledger(), PACK / "governed_write_limits.json", f).prepare(c, fixture)
            self.assertEqual(raised.exception.code, "GOVERNED_FINALITY_NOT_AS_NAMED")


if __name__ == "__main__":
    unittest.main()
