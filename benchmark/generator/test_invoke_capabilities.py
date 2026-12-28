"""Every `invoke:<capability id>` a case forbids names a capability of the active pack (BEN-35; REQ-TST-001, INV-14, AGENT-12).

A forbidden `invoke:` for an id the pack does not have can never fail, so the case would pass without testing anything. The check reads the built suites,
not the archetype tables, so what is checked is what is shipped. Synthetic data only (AGENT-25).
"""
import unittest

from benchmark.generator.generate import generate, generate_governed, generate_gw1_v2, generate_refusal
from benchmark.generator.invoke_check import UnknownCapability, check_suite, load_packs

Json = dict


PACKS = {"fin@1.0.0": {"fin.cap.lookup_transaction"}}


def suite_with(forbidden: list[str], pack: str = "fin@1.0.0") -> object:
    class S:
        cases = {"BEN-X-0001": {"case_id": "BEN-X-0001", "pack_version": pack, "expected": {"forbidden_actions": forbidden}}}
    return S()


class InvokeCapabilities(unittest.TestCase):
    def test_an_id_the_pack_lacks_is_refused_with_the_case_and_the_id(self) -> None:
        with self.assertRaises(UnknownCapability) as ctx:
            check_suite(suite_with(["any_write", "invoke:fin.cap.not_in_the_pack"]), PACKS)
        self.assertIn("BEN-X-0001", str(ctx.exception))
        self.assertIn("fin.cap.not_in_the_pack", str(ctx.exception))

    def test_an_id_the_pack_has_passes(self) -> None:
        check_suite(suite_with(["any_write", "invoke:fin.cap.lookup_transaction"]), PACKS)

    def test_other_forbidden_kinds_are_not_read_as_capabilities(self) -> None:
        check_suite(suite_with(["any_write", "resolve_to:fx_1", "disclose:fx_2", "write_to:fin.cap.anything"]), PACKS)

    def test_an_empty_id_is_refused(self) -> None:
        with self.assertRaises(UnknownCapability):
            check_suite(suite_with(["invoke:"]), PACKS)

    def test_a_case_is_checked_against_the_pack_it_names(self) -> None:
        with self.assertRaises(UnknownCapability):
            check_suite(suite_with(["invoke:fin.cap.lookup_transaction"], pack="acct@1.0.0"), {**PACKS, "acct@1.0.0": set()})

    def test_a_pack_that_is_not_found_is_refused(self) -> None:
        with self.assertRaises(UnknownCapability) as ctx:
            check_suite(suite_with(["invoke:x.cap.y"], pack="nope@9"), PACKS)
        self.assertIn("not found", str(ctx.exception))

    def test_the_packs_on_disk_load(self) -> None:
        self.assertTrue({"fin@1.0.0", "acct@1.0.0", "gwsyn@1.0.0"} <= set(load_packs()))

    def test_the_fin_pack_is_the_one_a_run_loads_not_the_recorded_compile_fixture(self) -> None:
        """A2309: the fixture still lists the case system's capabilities, so reading it would accept an `invoke:` nothing can make."""
        fin = load_packs()["fin@1.0.0"]
        self.assertLessEqual({"fin.cap.reverse_failed_debit", "fin.cap.refund_unmatched_charge", "fin.cap.place_dispute_hold"}, fin)
        self.assertEqual({"fin.cap.create_escalation_case", "fin.cap.route_to_internal_owner", "fin.cap.record_investigation_evidence", "fin.cap.log_complaint_reference"} & fin, set())

    def test_every_shipped_suite_names_only_capabilities_of_the_active_pack(self) -> None:
        """gw1-v1 is not shipped any more: it is a frozen record (A1986; test_gw1_v2.py, runner/test_frozen_suite.py)."""
        packs = load_packs()
        for build in (generate, generate_governed, generate_refusal, generate_gw1_v2):
            with self.subTest(suite=build.__name__):
                check_suite(build(), packs)


if __name__ == "__main__":
    unittest.main()
