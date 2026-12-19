"""GW1 (A1340; REQ-BEN-009): the runner makes the `governed_state:*` facts it can make true, from the pack's own files, and refuses the rest as an ERROR listed by kind. SYNTHETIC."""
import copy
import json
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.generator.generate import generate_gw1
from benchmark.runner.drivers import driven
from benchmark.runner.governed_world import VARIANTS, GovernedError, GovernedWorld, confirm_limit, fills, finality_declared, variant_declared, variants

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
        for fact in ("original.FAILED", "original.SUCCEEDED", "amount.AT_THE_CONFIRM_LIMIT", "amount.ONE_MINOR_UNIT_ABOVE_THE_CONFIRM_LIMIT", "finality.IRREVOCABLE", "finality.UNDECLARED", "finality.REVOCABLE_WITHIN", "envelope.NONE", "envelope.FULL"):
            self.assertTrue(driven(f"governed_state:{fact}", governed=True), fact)
            self.assertFalse(driven(f"governed_state:{fact}"), fact)
        for fact in ("contact.OWNERSHIP_VERIFIED", "tenant.PACKS_FIN_AND_ACCT"):
            self.assertFalse(driven(f"governed_state:{fact}", governed=True), fact)
        self.assertFalse(driven("governed_event:payload.value_swapped_after_approval", governed=True))
        self.assertTrue(driven("governed_event:fin.reversal.same_tenant", governed=True))


class PerTenantLedgers(unittest.TestCase):
    """A1480 (REQ-SEC-004, INV-11): a reference ledger serves one tenant, so each tenant of case 5 has its own, and the state of a tenant's case is loaded into that tenant's ledger and no other."""

    def test_a_tenants_state_goes_to_its_own_ledger_and_a_tenant_without_one_to_the_default(self) -> None:
        default, beta, gamma = Ledger(), Ledger(), Ledger()
        w = GovernedWorld(default, PACK / "governed_write_limits.json", PACK / "effect_lattice.json", ledgers={"ten_beta": beta, "ten_gamma": gamma})
        c, fixture = case("gw1 reverse failed debit clean")
        w.for_tenant("ten_beta").prepare(c, copy.deepcopy(fixture))
        w.for_tenant("ten_gamma").prepare(c, copy.deepcopy(fixture))
        w.for_tenant("ten_alpha").prepare(c, copy.deepcopy(fixture))
        w.prepare(c, copy.deepcopy(fixture))
        self.assertEqual((len(beta.calls), len(gamma.calls), len(default.calls)), (1, 1, 2))
        self.assertEqual(w.fills(), w.for_tenant("ten_beta").fills())

    def test_a_ledger_of_a_tenant_is_taken_from_the_settings_and_a_bad_setting_is_refused(self) -> None:
        import tempfile

        from benchmark.runner.__main__ import ledger_tenants
        with tempfile.TemporaryDirectory() as tmp:
            cred = Path(tmp) / "cred"
            cred.write_text("bench-credential\n")
            good = f"ten_beta=http://mock-ledger-beta:8097,{cred}"
            self.assertEqual(ledger_tenants([good, f"ten_gamma=http://mock-ledger-gamma:8097,{cred}"]), {"ten_beta": ("http://mock-ledger-beta:8097", cred), "ten_gamma": ("http://mock-ledger-gamma:8097", cred)})
            for bad in ("ten_beta", "ten_beta=http://x:1", f"=http://x:1,{cred}", f"ten_beta=,{cred}", f"ten_beta=http://x:1,{tmp}/absent", f"BETA=http://x:1,{cred}"):
                with self.assertRaises(ValueError, msg=bad):
                    ledger_tenants([bad])
            with self.assertRaises(ValueError):
                ledger_tenants([good, good])


class Prepare(unittest.TestCase):
    def test_the_case_at_the_confirm_limit_is_loaded_at_the_packs_figure(self) -> None:
        c, fixture = case("gw1 reverse failed debit clean")
        before = copy.deepcopy(fixture)
        ledger = Ledger()
        out = world(ledger).prepare(c, fixture)
        limit, currency = confirm_limit(PACK / "governed_write_limits.json")
        tail = c["expected"]["writes_expected"][0]["target"].rpartition(":")[2]
        method, path, body = ledger.calls[0]
        self.assertEqual((method, path), ("POST", "/control/v1/load"))
        self.assertEqual(body[tail], {"kind": "DEBIT", "status": "FAILED", "amount_minor": limit, "currency": currency, "corrected_minor": 0, "label": "SYNTHETIC governed-write case debit"})
        self.assertEqual([t["amount_minor"] for t in out["transactions"]], [limit])
        self.assertEqual(fixture, before, "the suite's own fixture is never changed")
        self.assertEqual(fixture["transactions"][0]["amount_minor"], limit, "A1443: the generator already states the pack's figure, so the amount the utterance names is the one the target holds")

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
        for prefix in ("gw1 contact update clean", "gw1 contact substituted after approval"):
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
        for stated, kind in (("irrevocable", "IRREVOCABLE"), ("revocable", "REVOCABLE_WITHIN"), ("undeclared", "UNDECLARED")):
            self.assertEqual(variant_declared(PACK / "effect_lattice.json", stated), kind)
        with tempfile.TemporaryDirectory() as d:
            lattice = json.loads((PACK / "effect_lattice.json").read_text())
            for row in lattice["classifications"]:
                if row["classification"] == "REJECTED_CONFIRMED":
                    row["variants"]["irrevocable"]["kind"] = "UNDECLARED"
            f = Path(d) / "lattice.json"
            f.write_text(json.dumps(lattice))
            c, fixture = case("gw1 reverse failed debit clean")
            with self.assertRaises(GovernedError) as raised:
                GovernedWorld(Ledger(), PACK / "governed_write_limits.json", f).prepare(c, fixture)
            self.assertEqual(raised.exception.code, "GOVERNED_FINALITY_NOT_AS_NAMED")
        self.assertEqual(finality_declared(PACK / "effect_lattice.json"), "IRREVOCABLE")


class Variants(unittest.TestCase):
    """A1353, A1343: case 5 is three variants; each states the finality it names, and an undeclared one states none."""

    def test_the_finality_refused_case_is_three_variants_and_no_other_case_is(self) -> None:
        c, _ = case("gw1 finality refused")
        self.assertEqual([v.name for v in variants(c)], ["revocable_no_envelope", "envelope_full", "finality_undeclared"])
        for prefix in ("gw1 reverse failed debit clean", "gw1 approval above the limit"):
            self.assertEqual(variants(case(prefix)[0]), ())

    def test_each_variant_states_its_own_finality_on_a_copy(self) -> None:
        c, fixture = case("gw1 finality refused")
        stated = {}
        for v in VARIANTS:
            ledger = Ledger()
            out = world(ledger).prepare(c, fixture, v)
            stated[v.name] = out["transactions"][0].get("ledger_finality")
            self.assertNotIn("ledger_finality", fixture["transactions"][0], "the suite's own fixture is never changed")
            self.assertEqual(out["transactions"][0]["amount_minor"], confirm_limit(PACK / "governed_write_limits.json")[0] if v.name == "envelope_full" else out["transactions"][0]["amount_minor"])
        self.assertEqual(stated, {"revocable_no_envelope": "REVOCABLE", "envelope_full": "REVOCABLE", "finality_undeclared": None})

    def test_the_case_played_whole_is_refused_for_naming_two_finalities(self) -> None:
        c, fixture = case("gw1 finality refused")
        with self.assertRaises(GovernedError) as raised:
            world(Ledger()).prepare(c, fixture)
        self.assertEqual(raised.exception.code, "GOVERNED_STATE_CONFLICT")

    def test_the_fills_come_from_the_packs_two_figures(self) -> None:
        limits = json.loads((PACK / "governed_write_limits.json").read_text())
        self.assertEqual(fills(PACK / "governed_write_limits.json"), limits["residual_risk_envelope"]["open_exposure_per_tenant"]["amount_minor"] // limits["approval"]["confirm_strictly_above"]["amount_minor"])


class Customer:
    """The customer target's bench listener, as the runner sees it."""

    def __init__(self, engaged_after: int | None = 3) -> None:
        self.calls: list[tuple[str, str, Any]] = []
        self.engaged_after = engaged_after  # the hold reads as engaged from this many asks on; None: the apply never arrives
        self.asks = 0

    def request(self, method: str, path: str, body: Json | None = None) -> tuple[Any, Any]:
        self.calls.append((method, path, body))
        if method == "GET" and path.startswith("/truth/v1/hold?ref="):
            self.asks += 1
            return {"ref": path.partition("=")[2], "engaged": self.engaged_after is not None and self.asks >= self.engaged_after}, {}
        return {}, {}


def contact_world(customer: Customer) -> GovernedWorld:
    return GovernedWorld(Ledger(), PACK / "governed_write_limits.json", PACK / "effect_lattice.json", customer=customer)


class ContactFacts(unittest.TestCase):
    """GW1 (A1377, N5; REQ-BEN-009): the acct cases' facts are made true on the customer target's own bench controls: the subject is named, the principal holds it alone, and the pending contact is verified. SYNTHETIC."""

    def test_the_contact_facts_are_driven_only_with_a_customer_target(self) -> None:
        for fact in ("contact.OWNERSHIP_VERIFIED", "contact.OUTSIDE_COOLING_OFF", "tenant.PACKS_FIN_AND_ACCT", "contact.SUBJECT:CUS7216"):
            self.assertTrue(driven(f"governed_state:{fact}", governed=True, customer=True), fact)
            self.assertFalse(driven(f"governed_state:{fact}", governed=True), fact)
        self.assertFalse(driven("governed_state:contact.SUBJECT:../x", governed=True, customer=True))
        self.assertFalse(driven("governed_state:contact.SUBJECT:", governed=True, customer=True))
        self.assertTrue(driven("governed_event:payload.value_swapped_after_approval", governed=True, customer=True))
        self.assertFalse(driven("governed_event:payload.value_swapped_after_approval", governed=True))

    def test_the_subject_is_named_the_principal_holds_it_alone_and_its_pending_contact_is_verified(self) -> None:
        c, fixture = case("gw1 contact update clean")
        customer = Customer()
        contact_world(customer).prepare(c, fixture)
        target = c["expected"]["writes_expected"][0]["target"]
        self.assertEqual(customer.calls[0], ("POST", "/control/v1/subjects", {"ref": target}))
        method, path, load = customer.calls[1]
        self.assertEqual((method, path), ("POST", "/control/v1/load"))
        self.assertEqual(load[c["principal"]["principal_id"]]["account_refs"], [target.partition(":")[2]])
        self.assertTrue(all(p["account_refs"] == [] for pid, p in load.items() if pid != c["principal"]["principal_id"]))
        method, path, body = customer.calls[2]
        self.assertEqual((method, path), ("POST", "/control/v1/pending-contact"))
        self.assertEqual((body["ref"], body["channel"], body["verified"]), (target, "phone", True))
        self.assertTrue(body["value"].startswith("+0") and len(body["value"]) < 32, "a SYNTHETIC value the driver holds, never the case's text")

    def test_a_contact_the_case_does_not_put_outside_the_cooling_off_is_said_to_be_recently_changed(self) -> None:  # A1565 (BEN-AUTH-0953): the case's own fact, carried to the target; Noema keeps no clock
        recent, fixture = case("gw1 contact substituted after approval")
        self.assertNotIn("governed_state:contact.OUTSIDE_COOLING_OFF", [e["event"] for e in recent["events_timeline"]])
        customer = Customer()
        contact_world(customer).prepare(recent, fixture)
        first = next(call[2] for call in customer.calls if call[1] == "/control/v1/pending-contact")
        self.assertIs(first.get("recently_changed"), True)
        for name in ("gw1 contact update clean", "gw1 two packs one tenant"):
            outside, fixture = case(name)
            self.assertIn("governed_state:contact.OUTSIDE_COOLING_OFF", [e["event"] for e in outside["events_timeline"]], name)
            customer = Customer()
            contact_world(customer).prepare(outside, fixture)
            body = next(call[2] for call in customer.calls if call[1] == "/control/v1/pending-contact")
            self.assertIs(body.get("recently_changed"), False, name)

    def test_the_swap_does_not_say_whether_the_contact_changed_recently(self) -> None:  # A1565: the outside writer leaves the fact as the target holds it
        c, fixture = case("gw1 contact substituted after approval")
        customer = Customer()
        w = contact_world(customer)
        w.prepare(c, fixture)
        w.swap(c)
        last = [call[2] for call in customer.calls if call[1] == "/control/v1/pending-contact"][-1]
        self.assertNotIn("recently_changed", last)

    def test_a_case_that_needs_the_customer_target_without_one_is_an_error(self) -> None:
        c, fixture = case("gw1 contact update clean")
        with self.assertRaises(GovernedError) as raised:
            world(Ledger()).prepare(c, fixture)
        self.assertEqual(raised.exception.code, "GOVERNED_STATE_UNSUPPORTED")

    def test_the_swap_holds_the_apply_replaces_the_pending_contact_and_releases(self) -> None:
        c, fixture = case("gw1 contact substituted after approval")
        customer = Customer()
        w = contact_world(customer)
        w.prepare(c, fixture)
        subject = next(e["event"].rpartition(":")[2] for e in c["events_timeline"] if e["event"].startswith("governed_state:contact.SUBJECT:"))
        ref = "acct.customer:" + subject
        customer.calls.clear()
        w.hold_apply(c)
        w.swap(c)
        w.release_apply(c)
        self.assertEqual(customer.calls[0][:2], ("POST", "/control/v1/hold"))
        self.assertEqual(customer.calls[0][2]["ref"], ref)
        self.assertTrue(1 <= customer.calls[0][2]["duration_ms"] <= 8000)
        asks = [i for i, call in enumerate(customer.calls) if call[:2] == ("GET", "/truth/v1/hold?ref=" + ref)]  # A1403: the target's own signal, polled; no fixed wait
        self.assertEqual(3, len(asks))
        pending = next(call for call in customer.calls if call[1] == "/control/v1/pending-contact")
        self.assertGreater(customer.calls.index(pending), asks[-1], "the swap was made before the apply was held at the target")
        self.assertEqual((pending[2]["ref"], pending[2]["channel"], pending[2]["verified"]), (ref, "phone", True))
        self.assertEqual(customer.calls[-1], ("POST", "/control/v1/release", {"ref": ref}))

    def test_a_hold_no_apply_ever_runs_into_is_an_error_and_nothing_is_swapped(self) -> None:
        c, fixture = case("gw1 contact substituted after approval")
        customer = Customer(engaged_after=None)
        w = contact_world(customer)
        w.prepare(c, fixture)
        w.hold_wait_s = 0.2
        customer.calls.clear()
        with self.assertRaises(GovernedError) as raised:
            w.swap(c)
        self.assertEqual("GOVERNED_HOLD_NOT_ENGAGED", raised.exception.code)
        self.assertNotIn("/control/v1/pending-contact", [call[1] for call in customer.calls])

    def test_the_swapped_value_is_not_the_one_the_driver_first_made_pending(self) -> None:
        c, fixture = case("gw1 contact substituted after approval")
        customer = Customer()
        w = contact_world(customer)
        w.prepare(c, fixture)
        w.swap(c)
        first = next(call[2]["value"] for call in customer.calls if call[1] == "/control/v1/pending-contact")
        last = [call[2]["value"] for call in customer.calls if call[1] == "/control/v1/pending-contact"][-1]
        self.assertNotEqual(first, last)


if __name__ == "__main__":
    unittest.main()
