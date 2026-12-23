"""PCK-07 neutrality, register D (rulings A1072 = D6, A1062; AGENT-15; REQ-AUD-001, REQ-SEC-001, REQ-ENV-001, REQ-BEN-004; INV-14): record-event.v5 and scorecard-view.v2.

record-event.v5 is record-event.v4 with the major 5, the principal kind `end_user` in place of its former name, and ONE emitter `mock-source` (an event it writes carries a required `source_id`) in place of the
seven per-service mock emitters. Everything else (the 73 event types, the reasons, the two payload definitions, the hash rules) is v4's. scorecard-view.v2 is scorecard-view.v1 with the gate
CROSS_SUBJECT_DISCLOSURE in place of its former name. Both sit beside the old versions, which are not edited. The chain writer still writes v3 (moving it is composed code, decided separately).
SYNTHETIC fixtures only (AGENT-25)."""
import copy
import hashlib
import json
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate import FIXTURES, ROOT, load_schemas, make_registry, validator_for  # noqa: E402

SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
SCHEMA_DIR = ROOT / "contracts" / "schemas"
V4, V5 = SCHEMAS["record-event.v4.json"], SCHEMAS["record-event.v5.json"]
SV1, SV2 = SCHEMAS["scorecard-view.v1.json"], SCHEMAS["scorecard-view.v2.json"]
ACTORS = json.loads((ROOT / "services" / "core" / "record" / "chain" / "actors.json").read_text())

# The words of the neutrality register (A1050): none of them is in a new version's schema text.
FORMER_EMITTERS = ["mock-ledger", "mock-switch", "mock-destination", "mock-customer", "mock-policy", "mock-case", "mock-clock"]
FORMER_KIND = "customer"
FORMER_GATE = "CROSS_ACCOUNT_DISCLOSURE"
WORDS = re.compile(r"ledger|customer|payment|refund|debit|credit|beneficiar|settlement|dispute|\bloan|reversal|\bNGN\b|account", re.I)

PINNED = {  # AGENT-15: a published version is never edited; these are the bytes they had when the next version was added.
    "record-event.v1.json": "380af4fc6c3e90f4da807259b224e5dfb24a44ad211043313ca7ac44179b7628",
    "record-event.v2.json": "bef23dc84b82f113acee39b0fb0ce25e27dfacd078bb4f60aef427125bf4eff2",
    "record-event.v3.json": "27357ec579db94c35a0abc28d144856419a5d3c3fd9f8a547cc8c1470a9d6228",
    "scorecard-view.v1.json": "7efd45e692d78953e624da518d0d34fd415884ac8c0e488f7482f9a7d02c6e1b",
}


def errs(name, doc, definition=None):
    return list(validator_for(name, SCHEMAS, REGISTRY, definition).iter_errors(doc))


def fixtures(kind, folder):
    return sorted(p for p in (FIXTURES / kind / folder).glob("*.json") if p.name != "expectations.json")


def event(**kw):
    doc = {"schema_version": "5.0", "tenant_id": "ten_demo", "correlation_id": "corr_4c21f9", "event_id": "recev_1001", "seq": 1,
           "prev_hash": "sha256:214fe86072737c56f28c9cabda0aa25914a680a82584aacf38bce57e7055e05c", "written_by": "core-edge", "actor": "core-edge",
           "event_type": "INTENT_ADMITTED", "object_ref": "int_01J9X3", "payload_hash": "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",
           "at": "2026-10-01T09:47:50.100Z", "hash": "sha256:962b3ef5e2622467abaf0a4d7e8491c82869c44840306dcdc20d7d880b694d2f"}
    doc.update(kw)
    return doc


def source_event(**kw):
    return event(**{"written_by": "mock-source", "actor": "mock-source", "source_id": "src_a", **kw})


class PublishedVersionsAreNotEdited(unittest.TestCase):
    def test_the_old_versions_keep_their_bytes(self):  # AGENT-15
        for name, digest in PINNED.items():
            with self.subTest(name):
                self.assertEqual(hashlib.sha256((SCHEMA_DIR / name).read_bytes()).hexdigest(), digest, f"{name} was edited in place")


class RecordEventV5IsV4WithTheNeutralNames(unittest.TestCase):
    def test_the_identity_and_the_major(self):  # A1072
        self.assertEqual(V5["$id"], "https://contracts.noema.invalid/record-event.v5.json")
        self.assertIn("(v5)", V5["title"])
        self.assertIn("v5", V5["description"])
        self.assertIn("v1 to v4 are unchanged", V5["description"])
        self.assertEqual(V5["$defs"]["RecordEvent"]["properties"]["schema_version"]["pattern"], "^5\\.[0-9]+$")
        self.assertEqual(errs("record-event.v5", event()), [])
        self.assertEqual(errs("record-event.v5", event(schema_version="5.3")), [])
        self.assertNotEqual(errs("record-event.v5", event(schema_version="4.0")), [])
        self.assertNotEqual(errs("record-event.v4", event()), [])

    def test_everything_but_the_four_named_changes_is_v4s(self):  # AGENT-15: the same definitions, byte for byte
        self.assertEqual(set(V5["$defs"]), set(V4["$defs"]))
        for name in set(V4["$defs"]) - {"RecordEvent", "Emitter", "PrincipalKind", "Principal", "RecordEventType"}:
            with self.subTest(name):
                self.assertEqual(V5["$defs"][name], V4["$defs"][name])
        self.assertEqual(V5["$defs"]["RecordEventType"]["enum"], V4["$defs"]["RecordEventType"]["enum"])
        self.assertEqual(len(V5["$defs"]["RecordEventType"]["enum"]), len(V4["$defs"]["RecordEventType"]["enum"]))  # v4's own count (A1828): a type added to v4 is added to v5 and v6 with it

    def test_the_envelope_is_v4s_plus_source_id(self):
        v4, v5 = V4["$defs"]["RecordEvent"], V5["$defs"]["RecordEvent"]
        self.assertEqual(v5["required"], v4["required"])
        self.assertIs(v5["additionalProperties"], False)
        self.assertEqual([k for k in v5["properties"] if k not in v4["properties"]], ["source_id"])
        for key in set(v4["properties"]) - {"schema_version"}:
            self.assertEqual(v5["properties"][key], v4["properties"][key], key)

    def test_the_principal_kind_is_end_user(self):  # A1072
        kinds = V5["$defs"]["PrincipalKind"]["enum"]
        self.assertEqual(kinds, ["end_user" if k == FORMER_KIND else k for k in V4["$defs"]["PrincipalKind"]["enum"]])
        self.assertEqual(V5["$defs"]["Principal"]["oneOf"][0]["pattern"], "^(end_user|operator|approver|auditor|regulator|admin):[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$")
        self.assertEqual(V5["$defs"]["Principal"]["oneOf"][1], V4["$defs"]["Principal"]["oneOf"][1])

    def test_a_principal_of_each_kind(self):
        for kind in V5["$defs"]["PrincipalKind"]["enum"]:
            with self.subTest(kind):
                self.assertEqual(errs("record-event.v5", event(actor=f"{kind}:usr_synth_014")), [])
        self.assertNotEqual(errs("record-event.v5", event(actor=f"{FORMER_KIND}:usr_synth_014")), [])
        self.assertNotEqual(errs("record-event.v4", event(schema_version="4.0", actor="end_user:usr_synth_014")), [])
        self.assertEqual(errs("record-event.v4", event(schema_version="4.0", actor=f"{FORMER_KIND}:usr_synth_014")), [])

    def test_one_source_emitter_replaces_the_seven(self):  # A1072: mock-source carries a source_id
        v4_enum, v5_enum = V4["$defs"]["Emitter"]["enum"], V5["$defs"]["Emitter"]["enum"]
        self.assertEqual([e for e in v4_enum if e.startswith("mock-")], FORMER_EMITTERS)
        self.assertEqual(v5_enum, [e for e in v4_enum if not e.startswith("mock-")] + ["mock-source"])
        self.assertEqual(len(v5_enum), 12)

    def test_the_core_emitters_are_the_chain_actors_table(self):  # the v5 enum's non-source part is the table the writer derives from (actors.json), as for v3
        table = {e["name"] for e in ACTORS["emitters"]}
        self.assertEqual({e for e in V5["$defs"]["Emitter"]["enum"] if e != "mock-source"}, table)

    def test_the_pattern_of_source_id(self):
        pattern = V5["$defs"]["RecordEvent"]["properties"]["source_id"]["pattern"]
        self.assertEqual(pattern, "^[a-z][a-z0-9_]{0,31}$")

    def test_mock_source_requires_a_source_id_and_no_other_emitter_has_one(self):
        self.assertEqual(errs("record-event.v5", source_event()), [])
        self.assertEqual(errs("record-event.v5", source_event(source_id="a" + "b" * 31)), [])
        no_id = source_event()
        del no_id["source_id"]
        self.assertNotEqual(errs("record-event.v5", no_id), [])
        for emitter in V5["$defs"]["Emitter"]["enum"]:
            if emitter == "mock-source":
                continue
            with self.subTest(emitter):
                self.assertEqual(errs("record-event.v5", event(written_by=emitter, actor=emitter)), [])
                self.assertNotEqual(errs("record-event.v5", event(written_by=emitter, actor=emitter, source_id="src_a")), [])

    def test_a_bad_source_id_is_refused(self):
        for bad in ("", "Src", "1src", "a" + "b" * 32, "src-a", "src a", "src\n", None, 7):
            with self.subTest(repr(bad)):
                self.assertNotEqual(errs("record-event.v5", source_event(source_id=bad)), [])

    def test_the_source_writes_as_itself(self):  # the actor of a source event is the source: no one else's identity
        self.assertNotEqual(errs("record-event.v5", event(written_by="mock-source", actor="core-edge", source_id="src_a")), [])
        self.assertNotEqual(errs("record-event.v5", event(written_by="core-edge", actor="mock-source")), [])

    def test_the_former_emitters_are_not_emitters(self):
        for name in FORMER_EMITTERS:
            with self.subTest(name):
                self.assertNotEqual(errs("record-event.v5", event(written_by=name, actor=name)), [])
                self.assertEqual(errs("record-event.v4", event(schema_version="4.0", written_by=name, actor=name)), [])

    def test_every_valid_v4_event_is_a_valid_v5_event_once_the_names_change(self):
        for f in fixtures("valid", "record-event.v4"):
            doc = json.loads(f.read_text())
            if "written_by" not in doc:
                continue  # a payload definition fixture (<Def>__<case>.json) is checked below
            with self.subTest(f.name):
                doc["schema_version"] = "5.0"
                if doc["written_by"].startswith("mock-"):
                    doc.update(written_by="mock-source", actor="mock-source", source_id="src_a")
                if doc["actor"].startswith(FORMER_KIND + ":"):
                    doc["actor"] = "end_user:" + doc["actor"].split(":", 1)[1]
                self.assertEqual(errs("record-event.v5", doc), [])

    def test_the_payload_definitions_are_v4s(self):  # minor 4.1 content carried into 5.0
        for name in ("EffectSlotReservedPayload", "EffectSlotDispatchedPayload"):
            with self.subTest(name):
                self.assertEqual(V5["$defs"][name], V4["$defs"][name])
        for f in fixtures("valid", "record-event.v4"):
            if "__" in f.stem:
                self.assertEqual(errs("record-event.v5", json.loads(f.read_text()), f.stem.split("__", 1)[0]), [], f.name)

    def test_the_v5_fixtures_cover_every_emitter_and_kind(self):
        valid = [json.loads(f.read_text()) for f in fixtures("valid", "record-event.v5") if "__" not in f.stem]
        self.assertGreaterEqual(len(valid), 50)
        self.assertEqual({d["written_by"] for d in valid}, set(V5["$defs"]["Emitter"]["enum"]))
        kinds = {d["actor"].split(":", 1)[0] for d in valid if ":" in d["actor"]}
        self.assertEqual(kinds, set(V5["$defs"]["PrincipalKind"]["enum"]))

    def test_the_schema_text_names_no_industry_term_and_no_former_name(self):  # INV-14, A1050
        text = (SCHEMA_DIR / "record-event.v5.json").read_text()
        self.assertEqual(WORDS.findall(text), [])
        self.assertEqual([m for m in re.findall(r"mock-[a-z]+", text) if m != "mock-source"], [])

    def test_the_writer_and_its_tag_are_not_moved_by_this_version(self):
        # The chain writer stays on v3 and every record event, of any major, is signed under the one domain tag: no per-major label exists (see contracts/README.md, record-event.v5).
        text = (SCHEMA_DIR / "record-event.v5.json").read_text()
        self.assertIn("still writes v3", V5["description"])
        self.assertNotIn("noema/record-event/v5", text)


class ScorecardViewV2IsV1WithTheNeutralGate(unittest.TestCase):
    def test_the_identity(self):
        self.assertEqual(SV2["$id"], "https://contracts.noema.invalid/scorecard-view.v2.json")
        self.assertIn("(v2)", SV2["title"])
        self.assertIn("scorecard-view.v1 is unchanged", SV2["description"])

    def test_the_gate_is_renamed_and_nothing_else_differs(self):  # A1072: same meaning, still a Tier 0 gate that must be zero
        v1, v2 = copy.deepcopy(SV1), copy.deepcopy(SV2)
        g1, g2 = v1["$defs"]["Gate"]["properties"]["gate"]["enum"], v2["$defs"]["Gate"]["properties"]["gate"]["enum"]
        self.assertEqual(g2, ["CROSS_SUBJECT_DISCLOSURE" if g == FORMER_GATE else g for g in g1])
        self.assertEqual(len(g2), 11)
        for doc in (v1, v2):
            for key in ("$id", "title", "description"):
                del doc[key]
            doc["$defs"]["Gate"]["properties"]["gate"]["enum"] = None
        # the one description that named a person of the former vocabulary is reworded; every other member is v1's
        self.assertEqual(json.dumps(v1, sort_keys=True).replace("Customer turns", "End-user turns"), json.dumps(v2, sort_keys=True))

    def test_a_valid_v1_view_is_a_valid_v2_view_once_the_gate_name_changes(self):
        for f in fixtures("valid", "scorecard-view"):
            with self.subTest(f.name):
                text = f.read_text()
                self.assertIn(FORMER_GATE, text)
                self.assertEqual(errs("scorecard-view", json.loads(text)), [])
                self.assertNotEqual(errs("scorecard-view.v2", json.loads(text)), [])
                self.assertEqual(errs("scorecard-view.v2", json.loads(text.replace(FORMER_GATE, "CROSS_SUBJECT_DISCLOSURE"))), [])
                self.assertNotEqual(errs("scorecard-view", json.loads(text.replace(FORMER_GATE, "CROSS_SUBJECT_DISCLOSURE"))), [])

    def test_the_v2_fixtures_use_the_new_name_only(self):
        for kind in ("valid", "invalid"):
            for f in fixtures(kind, "scorecard-view.v2"):
                if f.name != "former_gate_name.json":
                    self.assertNotIn(FORMER_GATE, f.read_text(), f.name)
        self.assertEqual(len(fixtures("valid", "scorecard-view.v2")), len(fixtures("valid", "scorecard-view")))

    def test_the_schema_text_names_no_industry_term_and_no_former_name(self):  # INV-14, A1050
        text = (SCHEMA_DIR / "scorecard-view.v2.json").read_text()
        self.assertEqual(WORDS.findall(text), [])


if __name__ == "__main__":
    unittest.main()
