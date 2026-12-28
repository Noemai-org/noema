"""packcheck against the pack's approval-packet labels (A919; REQ-TRU-015, REQ-UI-001; INV-14; AGENT-13).

`packs/fintech/labels/packet_labels.json` gives every code the approver's packet view shows (capability, reason, slot status, connector tier, risk signal, actor
kind) and the two next-step texts a plain-language label, from the pack and not from code. packcheck refuses a packet field without a label: a code of a
closed vocabulary (the pack's capabilities and reason catalogue; the SlotState and ActorKind lists of enums.v2; the tiers A, B and C) with no label, a label for
a code that is not one, an empty or over-long label, one with a run of five digits (AGENT-13) and one that reads as a code. A pack with a limits folder and no
labels file is refused. All data SYNTHETIC. The file is not pinned by the manifest yet: no loader consumes it (the templates and lexicons are the precedent).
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

REL = "fintech/labels/packet_labels.json"
PACKS = tm.PACKS
SCHEMA = PACKS / "schemas/packet_labels.v2.json"
ENUMS = tm.ROOT / "contracts/schemas/enums.v2.json" if hasattr(tm, "ROOT") else Path(__file__).resolve().parents[2] / "contracts/schemas/enums.v2.json"
FAMILIES = ("capability", "reason", "slot_status", "connector_tier", "risk_signal", "actor_kind")


def real() -> dict:
    return json.loads((PACKS / REL).read_text(encoding="utf-8"))


def pack() -> dict:
    return json.loads((PACKS / "fintech_v1.json").read_text(encoding="utf-8"))


def enum_values(name: str) -> list[str]:
    return json.loads(ENUMS.read_text(encoding="utf-8"))["$defs"][name]["enum"]


class EveryCodeIsLabelled(unittest.TestCase):
    def setUp(self):
        self.v = real()

    def test_the_header_names_the_pack_the_locale_and_the_synthetic_label(self):
        self.assertEqual((self.v["schema_version"], self.v["pack_id"], self.v["label"], self.v["locale"]), ("3.0", "fin", "SYNTHETIC", "en-NG"))

    def test_every_capability_of_the_pack_has_a_label_and_no_other_code_does(self):
        self.assertEqual(sorted(self.v["capability"]), sorted(c["capability_id"] for c in pack()["capabilities"]))

    def test_every_reason_code_of_the_pack_catalogue_has_a_label_and_no_other_code_does(self):
        self.assertEqual(sorted(self.v["reason"]), sorted(r["code"] for r in pack()["reason_catalogue"]))

    def test_every_slot_status_of_enums_v2_has_a_label(self):
        self.assertEqual(sorted(self.v["slot_status"]), sorted(enum_values("SlotState")))

    def test_every_actor_kind_of_enums_v2_has_a_label(self):
        self.assertEqual(sorted(self.v["actor_kind"]), sorted(enum_values("ActorKind")))

    def test_the_three_connector_tiers_have_a_label(self):
        self.assertEqual(sorted(self.v["connector_tier"]), ["A", "B", "C"])

    def test_the_pack_declares_at_least_one_risk_signal_and_each_name_is_a_name(self):
        self.assertTrue(self.v["risk_signal"])
        for code in self.v["risk_signal"]:
            self.assertRegex(code, r"^[a-z][a-z0-9_]{1,40}$")

    def test_both_next_step_texts_are_given(self):
        self.assertEqual(sorted(self.v["next_step"]), ["on_approve", "on_decline"])

    def test_every_label_is_plain_language(self):
        """1 to 80 characters (next-step texts to 300), no run of five digits, no code-shaped word, and not the code itself."""
        for family in FAMILIES:
            for code, label in self.v[family].items():
                with self.subTest(family=family, code=code):
                    self.assertTrue(1 <= len(label) <= 80)
                    self.assertNotRegex(label, r"[0-9]{5}")
                    self.assertNotRegex(label, r"[A-Za-z0-9]+[_.][A-Za-z0-9]+")
                    self.assertNotEqual(label.strip().lower(), code.lower())
        for key, text in self.v["next_step"].items():
            self.assertTrue(1 <= len(text) <= 300, key)
            self.assertNotRegex(text, r"[0-9]{5}")

    def test_no_vendor_or_environment_name_is_in_the_file(self):
        text = (PACKS / REL).read_text(encoding="utf-8").lower()
        for term in ("vellum", "tushe", "fineract"):
            self.assertNotIn(term, text)

    def test_the_schema_exists_and_is_strict(self):
        doc = json.loads(SCHEMA.read_text(encoding="utf-8"))
        self.assertIs(doc["additionalProperties"], False)


class AnUnlabelledFieldIsRefused(unittest.TestCase):
    def problems(self, mutate):
        doc = copy.deepcopy(real())
        mutate(doc)
        fn = getattr(checks, "check_packet_labels", None)
        if fn is None:
            self.fail("tools/packcheck/checks.py has no check_packet_labels(labels, pack) (A919)")
        return fn(doc, pack())

    def test_the_shipped_file_passes(self):
        self.assertEqual(self.problems(lambda d: None), [])

    def test_each_governed_capability_has_its_three_texts_and_no_other_has_any(self):
        """A1336 (REQ-TRU-017): a governed-write capability without packet texts fails, texts for a capability that is not governed fail, and a text that reads as a code fails."""
        caps = [c["capability_id"] for c in json.loads((PACKS / "fintech_v1.json").read_text(encoding="utf-8"))["capabilities"] if "governed_write" in c]
        self.assertEqual(sorted(real()["governed"]), sorted(caps))
        self.assertTrue(any("governed: no packet texts" in p[1] for p in self.problems(lambda d: d["governed"].pop(caps[0]))))
        self.assertTrue(self.problems(lambda d: d["governed"].__setitem__("fin.cap.lookup_account", d["governed"][caps[0]])))
        self.assertTrue(any("reads as a code" in p[1] for p in self.problems(lambda d: d["governed"][caps[0]].__setitem__("on_approve", "CHECK_RESULT"))))
        self.assertTrue(any("reason catalogue" in p[1] for p in self.problems(lambda d: d["governed"][caps[0]].__setitem__("reason_code", "fin.reason.made_up"))))

    def test_a_next_step_text_that_reads_as_a_code_fails(self):
        """Codex P2 on noema#1293 (A919): the two next-step texts are held to the same plain-language rule as a label."""
        for key in ("on_approve", "on_decline"):
            for text in ("fin.cap.lookup_transaction", "ON_APPROVE", "send_once_then_verify"):
                with self.subTest(key=key, text=text):
                    found = self.problems(lambda d, k=key, t=text: d["next_step"].__setitem__(k, t))
                    self.assertTrue(found)
                    self.assertTrue(any("next_step" in p[1] and key in p[1] for p in found), found)
                    self.assertFalse(any(text in p[1] for p in found), "the message names the member, never the text")

    def test_a_code_without_a_label_fails_in_every_family(self):
        for family in FAMILIES:
            if family == "risk_signal":
                continue
            with self.subTest(family):
                code = sorted(real()[family])[0]
                found = self.problems(lambda d, f=family, c=code: d[f].pop(c))
                self.assertTrue(found and all(k == "packet_labels" for k, _ in found), found)
                self.assertTrue(any(code in msg for _, msg in found), found)

    def test_a_label_for_a_code_that_is_not_one_fails(self):
        for family in ("capability", "reason", "slot_status", "connector_tier", "actor_kind"):
            with self.subTest(family):
                self.assertTrue(self.problems(lambda d, f=family: d[f].__setitem__("not_a_code", "Something")))

    def test_an_empty_over_long_or_digit_run_label_fails(self):
        code = sorted(real()["slot_status"])[0]
        for bad in ("", "   ", "x" * 81, "Account 12345 held", 5, None):
            with self.subTest(repr(bad)):
                self.assertTrue(self.problems(lambda d, b=bad: d["slot_status"].__setitem__(code, b)))

    def test_a_label_that_is_the_code_or_reads_as_a_code_fails(self):
        code = sorted(real()["slot_status"])[0]
        for bad in (code, code.lower(), "slot_reserved", "fin.cap.thing"):
            with self.subTest(bad):
                self.assertTrue(self.problems(lambda d, b=bad: d["slot_status"].__setitem__(code, b)))

    def test_a_missing_family_or_next_step_text_or_an_unknown_member_fails(self):
        for family in (*FAMILIES, "next_step"):
            with self.subTest(family):
                self.assertTrue(self.problems(lambda d, f=family: d.pop(f)))
        self.assertTrue(self.problems(lambda d: d["next_step"].pop("on_decline")))
        self.assertTrue(self.problems(lambda d: d.__setitem__("confidence", "high")))

    def test_a_risk_signal_name_off_the_pattern_or_with_no_label_fails(self):
        self.assertTrue(self.problems(lambda d: d["risk_signal"].__setitem__("Bad Name", "A thing")))
        self.assertTrue(self.problems(lambda d: d["risk_signal"].__setitem__("new_signal", "")))
        self.assertTrue(self.problems(lambda d: d["risk_signal"].clear()))

    def test_the_wrong_pack_or_locale_fails(self):
        self.assertTrue(self.problems(lambda d: d.__setitem__("pack_id", "other")))
        self.assertTrue(self.problems(lambda d: d.__setitem__("locale", "en_NG")))


SCHEMA_V3 = PACKS / "schemas/packet_labels.v3.json"
CONFIRMED = {"on_approve": "The work starts", "on_decline": "Nothing is done", "reason_code": "fin.reason.complaint_needs_confirmation", "connector_tier": "B"}


class TheTextsOfAConfirmedWrite(unittest.TestCase):
    """TRU-07 (A1967, A1597; REQ-TRU-009, REQ-TRU-015; INV-14): version 3 admits the optional `confirmed`, the texts of a write that is not governed and that a rule asks a person about. SYNTHETIC."""

    CAP = "fin.cap.log_complaint_reference"
    ROOT = PACKS / "fixtures/workitems"  # a pack with a CONFIRM rule and writes that are not governed (A2309: the shipped pack has neither)

    def pack(self) -> dict:
        return json.loads((self.ROOT / "fintech_v1.json").read_text(encoding="utf-8"))

    def doc(self, version="3.0", **entries):
        shipped = {k: v for k, v in json.loads((self.ROOT / REL).read_text(encoding="utf-8")).items() if k != "confirmed"}  # the file may hold its own texts; each test brings its own
        return dict(shipped, schema_version=version, **({"confirmed": entries["confirmed"]} if entries else {}))

    def problems(self, entry=None, cap=None, version="3.0", mutate=None):
        doc = self.doc(version, confirmed={cap or self.CAP: CONFIRMED | (entry or {})})
        if mutate:
            mutate(doc)
        return checks.check_packet_labels(doc, self.pack())

    def test_a_version_3_file_passes_with_the_texts_and_without_them(self):
        self.assertEqual(checks.check_packet_labels(self.doc(), self.pack()), [])
        self.assertEqual(self.problems(), [])

    def test_a_version_2_file_stays_valid_and_never_holds_them(self):  # AGENT-15
        self.assertEqual(checks.check_packet_labels(self.doc("2.0"), self.pack()), [])
        self.assertTrue(any("confirmed" in m for _, m in self.problems(version="2.0")))

    def test_another_version_is_refused(self):
        for version in ("1.0", "3", "4.0", None, 3, ["3.0"]):
            with self.subTest(version):
                self.assertTrue(any("schema_version" in m for _, m in checks.check_packet_labels(self.doc(version), self.pack())))

    def test_an_unknown_version_is_refused_by_its_name_and_by_nothing_else(self):  # AGENT-15: the schema is chosen by the exact version, so no file is judged by another version's rules
        for version in ("1.0", "3", "4.0", None, 3, ["3.0"]):
            for doc in (self.doc(version), {"schema_version": version}):
                with self.subTest(version):
                    self.assertEqual([m for _, m in checks.check_packet_labels(doc, self.pack())], [f"schema_version {version!r} is not 2.0 or 3.0"])
        for doc in ({}, [], None):
            self.assertEqual([m for _, m in checks.check_packet_labels(doc, self.pack())], ["schema_version None is not 2.0 or 3.0"])

    def test_version_3_is_version_2_and_the_one_optional_member(self):
        v2, v3 = (json.loads(f.read_text(encoding="utf-8")) for f in (SCHEMA, SCHEMA_V3))
        confirmed = v3["properties"].pop("confirmed")
        for doc, version in ((v2, "2.0"), (v3, "3.0")):
            self.assertEqual(doc["properties"].pop("schema_version"), {"const": version})
            for member in ("$id", "description"):
                doc.pop(member)
        self.assertEqual(v3, v2)
        entry, governed = confirmed["additionalProperties"], v2["properties"]["governed"]
        self.assertEqual((confirmed["propertyNames"], confirmed["minProperties"]), (governed["propertyNames"], 1))
        self.assertIs(entry["additionalProperties"], False)
        self.assertEqual((sorted(entry["required"]), sorted(entry["properties"])), (sorted(CONFIRMED), sorted(CONFIRMED)))
        for member in ("on_approve", "on_decline"):
            for bound in ("minLength", "maxLength", "pattern"):
                self.assertEqual(entry["properties"][member][bound], governed["additionalProperties"]["properties"][member][bound])

    def test_an_entry_has_all_four_members_and_no_other(self):
        for member in CONFIRMED:
            with self.subTest(member):
                self.assertTrue(self.problems(mutate=lambda d, m=member: d["confirmed"][self.CAP].pop(m)))
        for extra in ("approver_requirement", "derivation_label", "amount"):
            with self.subTest(extra):
                self.assertTrue(self.problems({extra: "SELF"}))
        self.assertTrue(self.problems(mutate=lambda d: d["confirmed"].clear()))
        self.assertTrue(self.problems(mutate=lambda d: d.__setitem__("confirmed", None)))

    def test_the_capability_is_declared_not_prohibited_and_not_governed(self):
        caps = self.pack()["capabilities"]
        prohibited = next(c["capability_id"] for c in caps if c["prohibited"])
        governed = next(c["capability_id"] for c in caps if "governed_write" in c)
        for cap, words in (("fin.cap.made_up", "does not declare"), (prohibited, "prohibited"), (governed, "governed")):
            with self.subTest(cap):
                found = self.problems(cap=cap)
                self.assertEqual(len(found), 1, found)
                self.assertTrue(found[0][0] == "packet_labels" and found[0][1].startswith("confirmed:") and cap in found[0][1] and words in found[0][1], found)

    def test_the_reason_code_has_a_label_in_the_same_file(self):
        found = self.problems({"reason_code": "fin.reason.made_up"})
        self.assertEqual(len(found), 1, found)
        self.assertIn(self.CAP, found[0][1])
        self.assertTrue(any(m.startswith("confirmed:") for _, m in self.problems(mutate=lambda d: d["reason"].pop(CONFIRMED["reason_code"]))))

    def test_the_tier_is_one_the_file_declares(self):
        for tier in ("D", "b", "", "AB", None):
            with self.subTest(tier):
                self.assertTrue(self.problems({"connector_tier": tier}))
        self.assertTrue(any(m.startswith("confirmed:") for _, m in self.problems(mutate=lambda d: d["connector_tier"].pop("B"))))

    def test_a_text_is_plain_language(self):  # AGENT-13; the message names the member, never the text
        for member in ("on_approve", "on_decline"):
            for text in ("CHECK_RESULT", "DONE", "send_once_then_verify", "", "   ", "Account 12345 held", "x" * 301):
                with self.subTest(member=member, text=text[:20]):
                    found = self.problems({member: text})
                    self.assertTrue(found and all(member in m for _, m in found), found)
            for text in ("CHECK_RESULT", "send_once_then_verify"):
                self.assertFalse(any(text in m for _, m in self.problems({member: text})))
            self.assertEqual(self.problems({member: "x" * 300}), [])


class TheWholeRun(unittest.TestCase):
    def run_on_copy(self, mutate):
        with tempfile.TemporaryDirectory() as tmp:
            dst = Path(tmp) / "packs"
            shutil.copytree(PACKS, dst)
            mutate(dst)
            return checks.run(dst / "fintech_v1.json")

    def test_the_shipped_pack_passes_with_no_packet_label_problem(self):
        self.assertEqual([p for p in checks.run(PACKS / "fintech_v1.json") if p[0] == "packet_labels"], [])

    def test_a_pack_with_a_limits_folder_and_no_labels_file_fails(self):
        problems = self.run_on_copy(lambda dst: (dst / REL).unlink())
        self.assertTrue(any(k == "packet_labels" for k, _ in problems), problems)

    def test_a_label_removed_from_the_file_fails_the_whole_run(self):
        def drop(dst):
            f = dst / REL
            d = json.loads(f.read_text(encoding="utf-8"))
            d["connector_tier"].pop("B")
            f.write_text(json.dumps(d), encoding="utf-8")
        problems = self.run_on_copy(drop)
        self.assertTrue(any(k == "packet_labels" and "B" in m for k, m in problems), problems)

    def test_a_file_that_is_not_json_fails_the_whole_run(self):
        problems = self.run_on_copy(lambda dst: (dst / REL).write_text("{", encoding="utf-8"))
        self.assertTrue(any(k == "packet_labels" for k, _ in problems), problems)


VIEW_SCHEMA = Path(__file__).resolve().parents[2] / "contracts/schemas/approval-packet-view.v1.json"
VIEW_LABEL_MAX = 80  # A955: the longest label approval-packet-view.v1 carries (its capability, reason, derivation and status labels)
VIEW_NEXT_STEP_MAX = 300  # the same schema's two next-step texts


def max_lengths(node, found: list[int]) -> list[int]:
    """Every `maxLength` under a node of a JSON Schema document."""
    if isinstance(node, dict):
        if isinstance(node.get("maxLength"), int):
            found.append(node["maxLength"])
        for v in node.values():
            max_lengths(v, found)
    elif isinstance(node, list):
        for v in node:
            max_lengths(v, found)
    return found


class TheLengthsAreTheViews(unittest.TestCase):
    """A947 (A955): a label cannot be longer than the approver's packet view lets it be, so the labels schema and the view agree on the maximum."""

    def test_the_labels_schema_holds_the_views_maximum_for_a_label_and_for_a_next_step(self):
        schema = json.loads(SCHEMA.read_text(encoding="utf-8"))
        self.assertEqual(schema["$defs"]["label"]["maxLength"], VIEW_LABEL_MAX)
        for member in ("on_approve", "on_decline"):
            self.assertEqual(schema["properties"]["next_step"]["properties"][member]["maxLength"], VIEW_NEXT_STEP_MAX, member)

    def test_where_the_view_schema_is_present_its_maximums_are_the_same_numbers(self):
        if not VIEW_SCHEMA.exists():
            self.skipTest("approval-packet-view.v1 is not on this branch; the pinned numbers above carry the check until it merges")
        found = set(max_lengths(json.loads(VIEW_SCHEMA.read_text(encoding="utf-8")), []))
        self.assertIn(VIEW_LABEL_MAX, found)
        self.assertIn(VIEW_NEXT_STEP_MAX, found)

    def test_a_label_of_the_maximum_passes_and_one_over_it_is_refused(self):
        doc = real()
        code = next(iter(doc["reason"]))
        doc["reason"][code] = "x" * VIEW_LABEL_MAX
        self.assertFalse([p for p in checks.check_packet_labels(doc, pack()) if "maxLength" in p[1] or "too long" in p[1]])
        doc["reason"][code] = "x" * (VIEW_LABEL_MAX + 1)
        self.assertTrue(checks.check_packet_labels(doc, pack()))


class TheRiskSignalWordingIsInterim(unittest.TestCase):
    """A947: the pack's risk-signal names and wording stay interim until a decision record adopts them (PERD P.2)."""

    def test_the_schema_and_the_packs_readme_both_say_so(self):
        schema = json.loads(SCHEMA.read_text(encoding="utf-8"))
        self.assertIn("interim", schema["properties"]["risk_signal"]["description"].lower())
        readme = (PACKS / "README.md").read_text(encoding="utf-8")
        row = next(line for line in readme.splitlines() if line.startswith("**Approval-packet labels"))
        self.assertIn("interim", row.lower())


if __name__ == "__main__":
    unittest.main()
