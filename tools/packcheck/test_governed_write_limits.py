"""packcheck against the pack's governed-write limits (PCK-08; ruling A873, D1 section 5; REQ-CAP-006; INV-14; AGENT-16).

`packs/fintech/limits/governed_write_limits.json` holds the Founder's synthetic starting values for the governed writes (FD-4, FD-5, FD-18, FD-19),
version 1, owner Founder, as pack data pinned in the manifest. The values never live in code (AGENT-16). Tests prove: the exact values of ruling
A873; the owner, version and SYNTHETIC label; money as integer minor units plus currency; a refusal of every wrong shape by the schema and by the whole
packcheck run; the manifest pin; and that no vertical, vendor or environment name is in the file. All data SYNTHETIC.
"""
import copy
import json
import re
import shutil
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import checks  # noqa: E402
import test_manifest as tm  # noqa: E402

REL = "fintech/limits/governed_write_limits.json"
PACKS = tm.PACKS
SCHEMA = PACKS / "schemas/governed_write_limits.v1.json"


def real() -> dict:
    return json.loads((PACKS / REL).read_text(encoding="utf-8"))


def naira(n: int) -> dict:
    """An amount in whole naira as the contract states it: integer minor units (kobo) plus the currency."""
    return {"amount_minor": n * 100, "currency": "NGN"}


MIN = 60 * 1000
HOUR = 60 * MIN


class TheValuesOfRulingA873(unittest.TestCase):
    """D1 section 5, one test per row, so a changed value fails the test that names it."""

    def setUp(self):
        self.v = real()

    def test_owner_version_label_and_source(self):
        self.assertEqual(self.v["owner"], "Founder")
        self.assertEqual(self.v["values_version"], 1)
        self.assertEqual(self.v["label"], "SYNTHETIC")
        self.assertEqual(self.v["pack_id"], "fin")
        self.assertIn("A873", self.v["source"])

    def test_remedies_per_principal_are_three_and_five_million_naira_a_day(self):
        self.assertEqual(self.v["remedies_per_principal_per_day"], {"max_count": 3, "max_value": naira(5_000_000)})

    def test_value_per_tenant_is_fifty_million_naira_a_day(self):
        self.assertEqual(self.v["value_per_tenant_per_day"], naira(50_000_000))

    def test_revocability_window_is_thirty_minutes(self):
        self.assertEqual(self.v["revocability_window_ms"], 30 * MIN)

    def test_late_arrival_watch_is_seventy_two_hours(self):
        self.assertEqual(self.v["late_arrival_watch_ms"], 72 * HOUR)

    def test_the_approver_step_up_age_is_five_minutes(self):
        """A895: a new pack value, `approver_step_up_max_age_ms` (FD-18)."""
        self.assertEqual(self.v["approver_step_up_max_age_ms"], 5 * MIN)
        self.assertNotIn("step_up_max_age_ms", self.v)

    def test_contact_cooling_off_is_twenty_four_hours(self):
        self.assertEqual(self.v["contact_cooling_off_ms"], 24 * HOUR)

    def test_approval_confirms_strictly_above_one_million_naira_and_the_approvers_approval_is_valid_fifteen_minutes(self):
        """Annex section 8: one million naira exactly is autonomous and anything above it is CONFIRM, so the member names its comparison. A895: the approver's approval of a packet is
        valid `approval_validity_ms` (FD-4, FD-18); the customer confirmation's ceiling is another value and stays where it is."""
        self.assertEqual(self.v["approval"], {"confirm_strictly_above": naira(1_000_000), "approval_validity_ms": 15 * MIN})

    def test_the_customer_confirmation_ceiling_stays_ten_minutes_and_the_file_carries_no_conflict(self):
        """A895: confirmation_ttl_ceiling_ms stays 600000 (A561); the 15-minute value is the approver's, so the two do not meet."""
        limits = json.loads((PACKS / "fintech/limits/trust_limits.json").read_text(encoding="utf-8"))
        self.assertEqual(limits["confirmation_ttl_ceiling_ms"], 600000)
        self.assertNotIn("confirmation_valid_ms", json.dumps(self.v))
        self.assertNotIn("conflict", json.dumps(self.v).lower())

    def test_residual_risk_envelope_is_five_million_naira_open_exposure_per_tenant(self):
        self.assertEqual(self.v["residual_risk_envelope"], {"open_exposure_per_tenant": naira(5_000_000)})

    def test_every_amount_is_an_integer_of_minor_units_in_one_currency(self):
        amounts = [self.v["remedies_per_principal_per_day"]["max_value"], self.v["value_per_tenant_per_day"], self.v["approval"]["confirm_strictly_above"], self.v["residual_risk_envelope"]["open_exposure_per_tenant"]]
        for a in amounts:
            self.assertIs(type(a["amount_minor"]), int)
            self.assertEqual(set(a), {"amount_minor", "currency"})
            self.assertRegex(a["currency"], r"^[A-Z]{3}$")
        self.assertEqual(len({a["currency"] for a in amounts}), 1)

    def test_no_vertical_vendor_or_environment_name_is_in_the_file(self):
        text = (PACKS / REL).read_text(encoding="utf-8").lower()
        for term in ("vellum", "tushe", "fineract"):
            self.assertNotIn(term, text)


class ShapeIsRefused(unittest.TestCase):
    """The schema and the whole packcheck run refuse each wrong shape; the message names the member, never a value."""

    def problems(self, mutate):
        doc = copy.deepcopy(real())
        mutate(doc)
        fn = getattr(checks, "check_governed_write_limits", None)
        if fn is None:
            self.fail("tools/packcheck/checks.py has no check_governed_write_limits(limits) (PCK-08)")
        return fn(doc)

    def run_on_copy(self, mutate):
        with tempfile.TemporaryDirectory() as tmp:
            dst = Path(tmp) / "packs"
            shutil.copytree(PACKS, dst)
            f = dst / REL
            doc = json.loads(f.read_text(encoding="utf-8"))
            mutate(doc)
            f.write_text(json.dumps(doc), encoding="utf-8")
            return checks.run(dst / "fintech_v1.json")

    def test_the_shipped_file_passes(self):
        self.assertEqual(self.problems(lambda d: None), [])

    def test_a_missing_member_fails_each_way_it_can_be_read(self):
        for member in ("owner", "values_version", "label", "remedies_per_principal_per_day", "value_per_tenant_per_day", "revocability_window_ms", "late_arrival_watch_ms", "approver_step_up_max_age_ms", "contact_cooling_off_ms", "approval", "residual_risk_envelope"):
            with self.subTest(member=member):
                self.assertIn(member, " | ".join(m for _, m in self.problems(lambda d, k=member: d.pop(k))))
                self.assertTrue(self.run_on_copy(lambda d, k=member: d.pop(k)), "checks.run accepted a file without " + member)

    def test_a_time_that_is_not_a_positive_integer_fails(self):
        for member in ("revocability_window_ms", "late_arrival_watch_ms", "approver_step_up_max_age_ms", "contact_cooling_off_ms"):
            for bad in (0, -1, 1800000.5, "1800000", None, True):
                with self.subTest(member=member, value=bad):
                    self.assertTrue(self.problems(lambda d, k=member, v=bad: d.__setitem__(k, v)))

    def test_money_that_is_a_float_negative_or_without_a_currency_fails(self):
        def at(d, path, value):
            for k in path[:-1]:
                d = d[k]
            d[path[-1]] = value
        paths = [("value_per_tenant_per_day",), ("remedies_per_principal_per_day", "max_value"), ("approval", "confirm_strictly_above"), ("residual_risk_envelope", "open_exposure_per_tenant")]
        for path in paths:
            for bad in ({"amount_minor": 5000000.0, "currency": "NGN"}, {"amount_minor": -1, "currency": "NGN"}, {"amount_minor": 1}, {"amount_minor": 1, "currency": "ngn"}, {"amount_minor": 1, "currency": "NGN", "note": "x"}, 5000000):
                with self.subTest(path=path, value=str(bad)[:40]):
                    self.assertTrue(self.problems(lambda d, p=path, v=bad: at(d, p, v)))

    def test_a_count_that_is_not_a_positive_integer_fails(self):
        for bad in (0, -3, 3.5, "3", None):
            with self.subTest(value=bad):
                self.assertTrue(self.problems(lambda d, v=bad: d["remedies_per_principal_per_day"].__setitem__("max_count", v)))

    def test_the_label_the_owner_and_the_version_are_pinned_by_the_schema(self):
        self.assertTrue(self.problems(lambda d: d.__setitem__("label", "REAL")))
        self.assertTrue(self.problems(lambda d: d.__setitem__("owner", "Engineer")))
        self.assertTrue(self.problems(lambda d: d.__setitem__("values_version", 0)))
        self.assertTrue(self.run_on_copy(lambda d: d.__setitem__("owner", "Engineer")))

    def test_an_unknown_member_fails(self):
        self.assertTrue(self.problems(lambda d: d.__setitem__("remedy_cap_override", 1)))
        self.assertTrue(self.problems(lambda d: d["approval"].__setitem__("auto_approve", True)))

    def test_the_approval_validity_is_a_positive_integer_of_milliseconds(self):
        for bad in (0, -1, 900000.5, "900000", None, True):
            self.assertTrue(self.problems(lambda d, v=bad: d["approval"].__setitem__("approval_validity_ms", v)), repr(bad))

    def test_a_pack_with_limits_and_no_governed_write_file_fails(self):
        """Codex P2 on noema#1205: deleting the file and its manifest entry must not pass, because the policy engine needs its values."""
        with tempfile.TemporaryDirectory() as tmp:
            dst = Path(tmp) / "packs"
            shutil.copytree(PACKS, dst)
            (dst / REL).unlink()
            m = dst / "fintech/manifest.v1.json"
            doc = json.loads(m.read_text(encoding="utf-8"))
            doc["files"] = [f for f in doc["files"] if f["path"] != REL]
            m.write_text(json.dumps(doc), encoding="utf-8")
            problems = checks.run(dst / "fintech_v1.json")
        self.assertTrue(any("governed_write_limits" in k or "governed" in msg for k, msg in problems), problems)

    def test_a_pack_with_a_limits_folder_and_neither_trust_limits_nor_the_governed_write_file_fails(self):
        """Codex P2 on noema#1205 (second): the file is required of the pack's limits folder, not only while trust_limits.json exists, so deleting both files and their manifest entries must not pass."""
        with tempfile.TemporaryDirectory() as tmp:
            dst = Path(tmp) / "packs"
            shutil.copytree(PACKS, dst)
            gone = ("fintech/limits/trust_limits.json", REL)
            for rel in gone:
                (dst / rel).unlink()
            m = dst / "fintech/manifest.v1.json"
            doc = json.loads(m.read_text(encoding="utf-8"))
            doc["files"] = [f for f in doc["files"] if f["path"] not in gone]
            m.write_text(json.dumps(doc), encoding="utf-8")
            problems = checks.run(dst / "fintech_v1.json")
        self.assertTrue(any(k == "governed_write_limits" for k, msg in problems), problems)

    def test_a_file_for_another_pack_fails(self):
        self.assertTrue(self.problems(lambda d: d.__setitem__("pack_id", "other")))

    def test_the_schema_file_exists_and_is_strict(self):
        self.assertTrue(SCHEMA.is_file())
        s = json.loads(SCHEMA.read_text(encoding="utf-8"))
        self.assertIs(s["additionalProperties"], False)


class ThePinnedManifest(tm.Base):
    def test_the_committed_manifest_pins_the_file_and_passes(self):
        doc = json.loads(tm.REAL_MANIFEST.read_text(encoding="utf-8"))
        self.assertEqual([f["kind"] for f in doc["files"] if f["path"] == REL], ["limits"])
        self.assertEqual(self.check(tm.REAL_MANIFEST, PACKS), [])

    def test_a_changed_byte_after_the_pin_refuses_the_pack(self):
        root, manifest = self.tree()
        f = root / REL
        f.write_text(f.read_text(encoding="utf-8").replace('"values_version": 1', '"values_version": 2'), encoding="utf-8")
        problems = self.check(manifest, root)
        self.assertTrue(any(REL in m for _, m in problems), problems)


if __name__ == "__main__":
    unittest.main()
