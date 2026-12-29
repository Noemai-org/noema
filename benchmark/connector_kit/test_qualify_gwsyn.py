"""BEN-36 (DEC-2026-12-28-gwsyn-adapter-binding; REQ-CAP-002, REQ-EXE-010, INV-05, AGENT-08, AGENT-16): the gwsyn qualification measures the native connector on the synthetic target, writes an UNSIGNED
record and posts nothing; a capability is named to a record by its adapter_binding alone, and one connector's record never qualifies another's capability. SYNTHETIC."""
import copy
import json
import os
import tempfile
import unittest
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from benchmark.connector_kit import native_live, qualify_gwsyn
from benchmark.connector_kit.qualify_gw1 import PACKS, writes as pack_writes

NOW = datetime(2026, 12, 28, tzinfo=timezone.utc)
PACK = json.loads(qualify_gwsyn.PACK.read_text(encoding="utf-8"))


def record(connector_id: str, command: str, tier: str = "A") -> dict[str, object]:
    return {"schema_version": "1.0", "connector_id": connector_id, "command": command, "tier": tier}


def altered(change: object) -> Path:
    doc = copy.deepcopy(PACK)
    change(doc)  # type: ignore[operator]
    d = Path(tempfile.mkdtemp())
    (d / "p.json").write_text(json.dumps(doc), encoding="utf-8")
    return d / "p.json"


class Resolution(unittest.TestCase):
    def test_the_three_writes_resolve_to_the_gwsyn_connector_with_their_minimum_tier(self) -> None:
        got = {(w["connector_ref"], w["command"], w["min_tier"]) for w in qualify_gwsyn.gwsyn_writes()}
        self.assertEqual(got, {("gwsyn", "gwsyn.cap.reverse_failed_entry", "A"), ("gwsyn", "gwsyn.cap.place_hold", "B"), ("gwsyn", "gwsyn.cap.update_channel", "B")})

    def test_a_write_with_no_adapter_binding_is_refused(self) -> None:
        def drop(doc: dict[str, Any]) -> None:
            next(c for c in doc["capabilities"] if c["capability_id"] == "gwsyn.cap.place_hold").pop("adapter_binding", None)
        with self.assertRaises(qualify_gwsyn.Unbound):
            qualify_gwsyn.gwsyn_writes(altered(drop))

    def test_a_binding_to_another_connector_is_refused(self) -> None:
        def wrong(doc: dict[str, Any]) -> None:
            next(c for c in doc["capabilities"] if c["capability_id"] == "gwsyn.cap.update_channel")["adapter_binding"]["connector_ref"] = "fin_core_ledger"
        with self.assertRaises(qualify_gwsyn.Unbound):
            qualify_gwsyn.gwsyn_writes(altered(wrong))

    def test_a_binding_to_a_command_the_connector_does_not_have_is_refused(self) -> None:
        def wrong(doc: dict[str, Any]) -> None:
            next(c for c in doc["capabilities"] if c["capability_id"] == "gwsyn.cap.update_channel")["adapter_binding"]["command"] = "gwsyn.cap.nothing"
        with self.assertRaises(qualify_gwsyn.Unbound):
            qualify_gwsyn.gwsyn_writes(altered(wrong))

    def test_a_record_qualifies_only_the_capability_whose_binding_names_it(self) -> None:
        by = {w["capability"]: w for w in qualify_gwsyn.gwsyn_writes()}
        hold, reverse = by["gwsyn.cap.place_hold"], by["gwsyn.cap.reverse_failed_entry"]
        self.assertTrue(qualify_gwsyn.qualifies(hold, record("gwsyn", "gwsyn.cap.place_hold", "B")))
        self.assertFalse(qualify_gwsyn.qualifies(hold, record("gwsyn", "gwsyn.cap.reverse_failed_entry", "A")))
        self.assertFalse(qualify_gwsyn.qualifies(reverse, record("gwsyn", "gwsyn.cap.reverse_failed_entry", "B")), "below the minimum tier")

    def test_a_finance_record_never_qualifies_a_gwsyn_capability_and_the_reverse(self) -> None:
        for w in qualify_gwsyn.gwsyn_writes():
            for f in pack_writes(PACKS):
                self.assertFalse(qualify_gwsyn.qualifies(w, record(f["connector_ref"], f["command"], "A")), f"{f['command']} qualified {w['capability']}")
                self.assertFalse(qualify_gwsyn.qualifies(f, record(w["connector_ref"], w["command"], "A")), f"{w['command']} qualified {f['capability']}")
            # a fin-named command under the gwsyn connector, and a gwsyn command under the fin connector, are no match either
            self.assertFalse(qualify_gwsyn.qualifies(w, record("fin_core_ledger", w["command"], "A")))


class Document(unittest.TestCase):
    def result(self, **extra: object) -> dict[str, object]:
        return {"capability": "gwsyn.cap.place_hold", "connector_ref": "gwsyn", "command": "gwsyn.cap.place_hold", "min_tier": "B", "record": {**record("gwsyn", "gwsyn.cap.place_hold", "B"), **extra}, "observations": {}, "reasons": []}

    def test_the_document_is_unsigned_and_posts_nothing(self) -> None:
        doc = qualify_gwsyn.document([self.result()])
        self.assertEqual((doc["signed"], doc["posted"]), (False, []))
        self.assertNotIn("sig", json.dumps(doc["results"]))

    def test_a_record_that_carries_a_signature_is_refused(self) -> None:
        with self.assertRaises(qualify_gwsyn.Unbound):
            qualify_gwsyn.document([self.result(sig="x")])

    def test_the_driver_has_no_way_to_post(self) -> None:
        source = Path(qualify_gwsyn.__file__).read_text(encoding="utf-8")
        for word in ("post_record", "provision", "urllib", "ssl", "tls_context", "--ops-url", "--post-only"):
            self.assertNotIn(word, source)
        with self.assertRaises(SystemExit) as stop:
            qualify_gwsyn.main(["--out", os.devnull, "--ops-url", "https://ops.invalid"])
        self.assertEqual(stop.exception.code, 2)


@unittest.skipIf(native_live.missing_tools(), "needs go and PostgreSQL server binaries")
class Measured(unittest.TestCase):
    def test_the_measurement_writes_one_unsigned_record_per_write_and_the_tier_is_what_was_observed(self) -> None:
        results = qualify_gwsyn.run(NOW)
        self.assertEqual(sorted(r["capability"] for r in results), sorted(w["capability"] for w in qualify_gwsyn.gwsyn_writes()))
        for r in results:
            with self.subTest(r["capability"]):
                self.assertNotIn("sig", r["record"])
                self.assertEqual((r["record"]["connector_id"], r["record"]["command"]), ("gwsyn", r["capability"]))
                self.assertIn(r["record"]["tier"], ("A", "B", "C"))
                self.assertEqual((r["observations"]["dedup"], r["observations"]["read_your_writes"]), ("held", "held"))


if __name__ == "__main__":
    unittest.main()
