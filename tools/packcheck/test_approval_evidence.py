"""packcheck against the pack's approval-evidence policy (TRU-15; A1774, A1755; REQ-TRU-009, INV-25, AGENT-16).

`limits/approval_evidence.json` is the Founders' data: how fresh an approver's login must be, which factors count and which factor proves possession. None of it is in code, and with no file the core
refuses every approval. The shipped pack carries no such file until the Founders supply values; the file is optional for the pack and, when present, must be exactly the schema. Every document in
this test is SYNTHETIC, made up for the test, and never shipped. Tests prove: a good document passes; every wrong shape is refused; a possession factor that is not an allowed factor is refused;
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
SCHEMA = PACKS / "schemas/approval_evidence.v1.json"
REL = "fintech/limits/approval_evidence.json"

GOOD = {
    "schema_version": "1.0",
    "pack_id": "fin",
    "label": "SYNTHETIC",
    "owner": "Founder",
    "values_version": 1,
    "source": "synthetic test values, not Founder values",
    "max_age_seconds": 300,
    "allowed_amr": ["hwk", "otp"],
    "possession_amr": ["hwk"],
}


def mutate(fn) -> list:
    d = copy.deepcopy(GOOD)
    fn(d)
    return checks.check_approval_evidence(d)


class TheSchema(unittest.TestCase):
    def test_a_good_document_passes(self):
        self.assertEqual(checks.check_approval_evidence(GOOD), [])

    def test_the_schema_file_exists_and_is_strict(self):
        self.assertTrue(SCHEMA.is_file())
        s = json.loads(SCHEMA.read_text(encoding="utf-8"))
        self.assertIs(s["additionalProperties"], False)

    def test_each_wrong_header_fails(self):
        for k, v in (("pack_id", "other"), ("owner", "Agent"), ("label", "FINAL"), ("schema_version", "2.0"), ("values_version", 0), ("source", "")):
            self.assertTrue(mutate(lambda d, k=k, v=v: d.__setitem__(k, v)), k)

    def test_a_missing_member_fails(self):
        for k in GOOD:
            self.assertTrue(mutate(lambda d, k=k: d.pop(k)), k)

    def test_the_channel_is_optional_and_has_the_form_of_a_channel_id(self):
        self.assertEqual(mutate(lambda d: d.__setitem__("channel", "synthetic_channel")), [])
        for bad in ("", "Synthetic", "a channel", "1st", None, 7):
            self.assertTrue(mutate(lambda d, bad=bad: d.__setitem__("channel", bad)), bad)

    def test_an_unknown_member_fails(self):
        self.assertTrue(mutate(lambda d: d.__setitem__("default_max_age_seconds", 60)))

    def test_an_age_that_is_not_a_positive_integer_fails(self):
        for bad in (0, -1, 1.5, "300", None, True):
            self.assertTrue(mutate(lambda d, bad=bad: d.__setitem__("max_age_seconds", bad)), bad)

    def test_an_empty_or_repeating_factor_list_fails(self):
        for k in ("allowed_amr", "possession_amr"):
            self.assertTrue(mutate(lambda d, k=k: d.__setitem__(k, [])), k)
            self.assertTrue(mutate(lambda d, k=k: d.__setitem__(k, ["hwk", "hwk"])), k)
            self.assertTrue(mutate(lambda d, k=k: d.__setitem__(k, [""])), k)

    def test_a_possession_factor_that_is_not_allowed_fails(self):
        self.assertTrue(mutate(lambda d: d.__setitem__("possession_amr", ["fpt"])))


class ThePackRun(unittest.TestCase):
    def test_a_malformed_file_in_the_limits_folder_fails_the_whole_run(self):
        with tempfile.TemporaryDirectory() as tmp:
            dst = Path(tmp) / "packs"
            shutil.copytree(PACKS, dst)
            bad = copy.deepcopy(GOOD)
            bad["possession_amr"] = ["fpt"]
            (dst / REL).write_text(json.dumps(bad), encoding="utf-8")
            problems = checks.run(dst / "fintech_v1.json")
        self.assertTrue(any(k == "approval_evidence" for k, _ in problems), problems)

    def test_the_pack_passes_without_the_file(self):  # the file is optional: without it every approval is refused (AGENT-16)
        with tempfile.TemporaryDirectory() as tmp:
            dst = Path(tmp) / "packs"
            shutil.copytree(PACKS, dst)
            (dst / REL).unlink(missing_ok=True)
            problems = checks.run(dst / "fintech_v1.json")
        self.assertFalse(any(k == "approval_evidence" for k, _ in problems), problems)


if __name__ == "__main__":
    unittest.main()
