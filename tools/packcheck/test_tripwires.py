"""packcheck against the pack's tripwire rules (EXE-13; REQ-EXE-008, REQ-OPS-002; INV-14; AGENT-16; A833, A1529).

`limits/tripwires.json` is the Founder's data: every rule, signal, threshold, window and scope is a pack value and none is in code. The shipped pack carries no such file until the Founders supply values; the
file is optional for the pack and, when present, must be exactly the schema. Every document in this test is SYNTHETIC and made up for the test. Tests prove: a good document passes; every wrong shape is refused
by the schema; a rule on a signal no verified session carries is refused (A1721); a tenant-wide rule is refused on every signal (A1529); a rule wider than one principal must name distinct_principals (A833); nothing unknown is accepted;
and a malformed file present in the pack's limits folder fails the whole packcheck run.
"""
import copy
import json
import shutil
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import checks  # noqa: E402
import test_manifest as tm  # noqa: E402

PACKS = tm.PACKS
SCHEMA = PACKS / "schemas/tripwires.v1.json"
REL = "fintech/limits/tripwires.json"

GOOD = {
    "schema_version": "1.0",
    "pack_id": "fin",
    "label": "SYNTHETIC",
    "owner": "Founder",
    "values_version": 1,
    "source": "synthetic test values, not Founder values",
    "rules": [
        {"id": "fin.trip.cap", "signal": "STALE_VERSION_REJECTIONS", "threshold": 5, "window_ms": 60000, "scope": {"kind": "CAPABILITY", "key": "fin.cap.alpha"}, "distinct_principals": 2},
        {"id": "fin.trip.inj", "signal": "STALE_VERSION_REJECTIONS", "threshold": 3, "window_ms": 60000, "scope": {"kind": "CAPABILITY", "key": "fin.cap.beta"}, "distinct_principals": 2},
    ],
}


CAPS = [{"capability_id": "fin.cap.alpha", "prohibited": False}, {"capability_id": "fin.cap.beta", "prohibited": False}, {"capability_id": "fin.cap.gamma", "prohibited": True}]  # SYNTHETIC


def mutate(fn) -> list:
    d = copy.deepcopy(GOOD)
    fn(d)
    return checks.check_tripwires(d, "fin", CAPS)


class TheSchema(unittest.TestCase):
    def test_a_good_document_passes(self):
        self.assertEqual(checks.check_tripwires(GOOD, "fin", CAPS), [])

    def test_the_schema_file_exists_and_is_strict(self):
        self.assertTrue(SCHEMA.is_file())
        s = json.loads(SCHEMA.read_text(encoding="utf-8"))
        self.assertIs(s["additionalProperties"], False)

    def test_an_empty_rules_list_fails(self):
        self.assertTrue(mutate(lambda d: d.__setitem__("rules", [])))

    def test_each_wrong_header_fails(self):
        for k, v in (("pack_id", "other"), ("owner", "Agent"), ("label", "FINAL"), ("schema_version", "2.0"), ("values_version", 0), ("source", "")):
            self.assertTrue(mutate(lambda d, k=k, v=v: d.__setitem__(k, v)), k)

    def test_a_missing_member_fails(self):
        for k in ("schema_version", "pack_id", "label", "owner", "values_version", "source", "rules"):
            self.assertTrue(mutate(lambda d, k=k: d.pop(k)), k)

    def test_an_unknown_member_fails(self):
        self.assertTrue(mutate(lambda d: d.__setitem__("default_rule", {})))
        self.assertTrue(mutate(lambda d: d["rules"][0].__setitem__("default", True)))

    def test_a_signal_outside_the_closed_list_fails(self):
        self.assertTrue(mutate(lambda d: d["rules"][0].__setitem__("signal", "SOMETHING_ELSE")))

    def test_a_threshold_or_window_that_is_not_a_positive_integer_fails(self):
        for k in ("threshold", "window_ms"):
            for bad in (0, -1, 1.5, "5", None, True):
                self.assertTrue(mutate(lambda d, k=k, bad=bad: d["rules"][0].__setitem__(k, bad)), (k, bad))

    def test_a_signal_no_verified_session_carries_fails(self):  # A1721: refused, never loaded only to be ignored (A1569, A1591; the chain halt needs no rule, A1529)
        for sig in ("INJECTION_SURGE", "CHAIN_VERIFICATION_FAILURE"):
            self.assertTrue(mutate(lambda d, sig=sig: d["rules"][0].__setitem__("signal", sig)), sig)

    def test_a_tenant_wide_rule_is_refused_on_every_signal(self):  # A1529
        for sig in ("CHAIN_VERIFICATION_FAILURE", "INJECTION_SURGE", "STALE_VERSION_REJECTIONS"):
            self.assertTrue(mutate(lambda d, sig=sig: d["rules"][1].update({"signal": sig, "scope": {"kind": "TENANT"}})), sig)
            self.assertTrue(mutate(lambda d, sig=sig: d["rules"][1].update({"signal": sig, "scope": {"kind": "TENANT"}, "distinct_principals": 1})), sig)

    def test_a_tenant_scoped_rule_is_refused_because_of_its_scope(self):  # A2155: whole in every other way, so the scope is what refuses it, and the message says so without a value of the pack
        for scope in ({"kind": "TENANT"}, {"kind": "TENANT", "key": "fin.cap.beta"}):
            got = mutate(lambda d, scope=scope: d["rules"][1].__setitem__("scope", scope))
            self.assertIn(("tripwires", "rules/1/scope/kind: a rule never stops the whole tenant"), got, scope)
            self.assertIn(("tripwires", "rules/1/scope/kind: 'CAPABILITY' was expected"), got, "the schema alone must refuse it too")

    def test_a_capability_scope_has_a_key(self):
        self.assertTrue(mutate(lambda d: d["rules"][0]["scope"].pop("key")))
        self.assertTrue(mutate(lambda d: d["rules"][0]["scope"].__setitem__("key", "Not A Key")))

    def test_a_principal_scope_is_refused(self):
        self.assertTrue(mutate(lambda d: d["rules"][0].__setitem__("scope", {"kind": "PRINCIPAL", "key": "agent_a"})))

    def test_a_capability_rule_needs_distinct_principals(self):  # A833
        self.assertTrue(mutate(lambda d: d["rules"][0].pop("distinct_principals")))
        for bad in (0, -1, 1.5, "2"):
            self.assertTrue(mutate(lambda d, bad=bad: d["rules"][0].__setitem__("distinct_principals", bad)), bad)

    def test_a_duplicate_rule_id_fails(self):
        self.assertTrue(mutate(lambda d: d["rules"][1].__setitem__("id", d["rules"][0]["id"])))

    def test_a_rule_on_a_capability_the_pack_does_not_register_fails(self):  # REQ-EXE-008: a typing error gives a rule that can never act
        for key, why in (("fin.cap.alhpa", "not registered"), ("fin.cap.gamma", "prohibited")):
            got = mutate(lambda d, key=key: d["rules"][1]["scope"].__setitem__("key", key))
            self.assertEqual(len(got), 1, (key, got))
            self.assertTrue(got[0][0] == "tripwires" and got[0][1].startswith("rules/1/scope/key:") and why in got[0][1] and key not in got[0][1], got)


class ThePackRun(unittest.TestCase):
    def run_with(self, doc: dict) -> list:
        with tempfile.TemporaryDirectory() as tmp:
            dst = Path(tmp) / "packs"
            shutil.copytree(PACKS, dst)
            (dst / REL).write_text(json.dumps(doc), encoding="utf-8")
            return [m for k, m in checks.run(dst / "fintech_v1.json") if k == "tripwires"]

    def test_the_run_reads_the_packs_own_registry(self):  # REQ-EXE-008
        pack = json.loads((PACKS / "fintech_v1.json").read_text(encoding="utf-8"))
        good = copy.deepcopy(GOOD)
        for rule, cap in zip(good["rules"], [c for c in pack["capabilities"] if not c["prohibited"]]):
            rule["scope"]["key"] = cap["capability_id"]
        self.assertEqual(self.run_with(good), [])
        good["rules"][1]["scope"]["key"] += "x"
        self.assertEqual(len(self.run_with(good)), 1)

    def test_a_malformed_file_in_the_limits_folder_fails_the_whole_run(self):
        with tempfile.TemporaryDirectory() as tmp:
            dst = Path(tmp) / "packs"
            shutil.copytree(PACKS, dst)
            bad = copy.deepcopy(GOOD)
            bad["rules"][0]["signal"] = "SOMETHING_ELSE"
            (dst / REL).write_text(json.dumps(bad), encoding="utf-8")
            problems = checks.run(dst / "fintech_v1.json")
        self.assertTrue(any(k == "tripwires" for k, _ in problems), problems)

    def test_the_shipped_pack_passes_without_the_file(self):  # AGENT-16: no Founder value is shipped; the file is optional
        problems = checks.run(PACKS / "fintech_v1.json")
        self.assertFalse(any(k == "tripwires" for k, _ in problems), problems)


if __name__ == "__main__":
    unittest.main()
