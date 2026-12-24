"""GW1 (A1332): the qualification driver reads the writes, their identity and their minimum tier from the packs, and never decides a tier. SYNTHETIC."""
import json
import tempfile
import unittest
from pathlib import Path

from benchmark.connector_kit.qualify_gw1 import PACKS, below, post_only, writes


class Driver(unittest.TestCase):
    def test_the_writes_are_the_packs_four_with_their_own_identity_and_minimum(self) -> None:
        got = {(w["connector_ref"], w["command"], w["min_tier"]) for w in writes(PACKS)}
        self.assertEqual({("fin_core_ledger", "reverse_failed_debit", "A"), ("fin_core_ledger", "refund_unmatched_charge", "A"), ("fin_core_ledger", "place_dispute_hold", "B"),
                          ("acct_profile_system", "update_contact_channel", "B")}, got)

    def test_a_tier_below_the_minimum_is_named_and_one_at_or_above_is_not(self) -> None:
        self.assertEqual([True, True, False, False, False, False], [below("C", "B"), below("B", "A"), below("A", "A"), below("B", "B"), below("A", "B"), below("C", "C")])


def result(capability: str, tier: str, minimum: str) -> dict[str, object]:
    return {"capability": capability, "min_tier": minimum, "record": {"tier": tier, "connector_id": "c", "command": "x"}}


class PostOnly(unittest.TestCase):
    def run_post(self, results: list[dict[str, object]], answer: str = "PROVISIONED") -> tuple[int, list[object], dict[str, object]]:
        with tempfile.TemporaryDirectory() as d:
            src, out = Path(d) / "q.json", Path(d) / "p.json"
            src.write_text(json.dumps({"results": results, "posted": [], "below_minimum": []}))
            calls: list[object] = []

            def post(url: str, tenant: str, record: object, context: object) -> str:
                calls.append(record)
                return answer

            code = post_only(src, out, "https://ops:8443", "ten_alpha", None, post)
            return code, calls, json.loads(out.read_text())

    def test_every_record_is_posted_as_the_kit_wrote_it_and_all_provisioned_is_success(self) -> None:
        code, calls, out = self.run_post([result("a", "A", "A"), result("b", "B", "B")])
        self.assertEqual((0, 2), (code, len(calls)))
        self.assertEqual(["PROVISIONED"] * 2, [p["answer"] for p in out["posted"]])  # type: ignore[attr-defined]

    def test_a_tier_below_the_minimum_posts_nothing_and_stops(self) -> None:
        code, calls, out = self.run_post([result("a", "A", "A"), result("b", "C", "B")])
        self.assertEqual((3, 0, ["b"]), (code, len(calls), out["below_minimum"]))

    def test_every_tenant_of_a_list_gets_every_record(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            src, out = Path(d) / "q.json", Path(d) / "p.json"
            src.write_text(json.dumps({"results": [result("a", "A", "A")], "posted": [], "below_minimum": []}))
            seen: list[str] = []

            def post(url: str, tenant: str, record: object, context: object) -> str:
                seen.append(tenant)
                return "PROVISIONED"

            self.assertEqual(0, post_only(src, out, "https://ops:8443", "ten_alpha ten_beta ten_gamma", None, post))
            self.assertEqual(["ten_alpha", "ten_beta", "ten_gamma"], seen)

    def test_an_answer_that_is_not_provisioned_is_a_stop(self) -> None:
        self.assertEqual(3, self.run_post([result("a", "A", "A")], "REFUSED")[0])

    def test_no_result_posts_nothing(self) -> None:
        code, calls, _ = self.run_post([])
        self.assertEqual((3, 0), (code, len(calls)))


if __name__ == "__main__":
    unittest.main()
