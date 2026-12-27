"""DEBT-77 (A1659, A1661; AGENT-16, A1466): the pair (pack label, manifest SHA-256) of the fintech pack is pinned. The recorded `gw1-compile` requests carry the pack, so a change of the pack under the
same label `fin@1.0.0` would make a recording no longer serve, and a paid re-record is barred (A1466). The bump of `pack_version` and every pin rides on the next authorised re-record, in one pull request
with a Founder-approved `.github` edit; that pull request changes the label and, with it, the pins below. This test changes no request byte. SYNTHETIC.

Both pins moved once under the unchanged label, on 24 Dec 2026, by ruling A2047 (Interim, relayed, not yet committed): "The finance pack keeps its label and policy version. Its pin accepts this one
reviewed content change." The change is the `handoff` object (console only, A2043, A2046) and the minor it needs, `schema_version` 3.1 (EXE-18). No model request carries either: every request of the
recorded G1 and GW1 cases is byte-identical before and after, and nothing was re-recorded (status/EXE-18-fintech-handoff.md).

The manifest's pin moved a second time on 25 Dec 2026, by ruling A2119 (Interim, relayed, not yet committed): the freeze allowance of `limits/trust_limits.json` lists only steps of the pack's own handoff, which
has none, so the member is gone. Only that file's hash moved in the manifest; the pack's own pin did not. No request carries the limits.

Both pins move in the pull request of the proposed SYNTHETIC values (A1947 to A1977, relayed), and again in the one of the DRAFT wording, each only if a Founder merges it: three evidence sources gain
`read_capability` (A1949), and two slots gain the key of the question that asks for them. No model request carries a source or a question key, and the tests of the recorded G1 and GW1 requests find every
request served as before.

Both pins move again on 26 Dec 2026, by ruling A2309 (Interim, relayed, not yet committed): the POC has no case system, so the pack loses its four capabilities, their bindings, graphs, reasons and texts, and
the clock that started from that system's record. The label and the policy version stay. The manifest's pin moves once more by ruling A2313 (Interim, relayed): the evidence mapping (version 8) and the rule set (version 5, R9) of the reversal change. No model request changes: the served and compiled requests are pinned by their own tests."""
import hashlib
import json
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
LABEL = "fin@1.0.0"
MANIFEST_SHA256 = "5383d43d4060f2e05a19d3798cde6506e5dc52201cd55d9e3f4cd326bcb1266c"  # packs/fintech/manifest.v3.json: it lists the SHA-256 of every pack file the core loads
PACK_SHA256 = "ad133e8b1eb74ba35a7e44777042b029e9c1f3234074a36ad04231183e4e3490"  # packs/fintech_v1.json: the pack the compile request carries


def sha256(path: str) -> str:
    return hashlib.sha256((ROOT / path).read_bytes()).hexdigest()


class FintechPackIsPinnedUnderItsLabel(unittest.TestCase):
    def test_the_label_is_the_pack_id_and_version_the_recordings_were_made_under(self) -> None:
        pack = json.loads((ROOT / "packs/fintech_v1.json").read_text())
        self.assertEqual(LABEL, f"{pack['pack_id']}@{pack['pack_version']}")

    def test_a_pack_change_under_the_same_label_fails(self) -> None:
        self.assertEqual(MANIFEST_SHA256, sha256("packs/fintech/manifest.v3.json"), "the fintech manifest changed under the label fin@1.0.0: bump pack_version and the pins with the next authorised re-record (DEBT-77)")
        self.assertEqual(PACK_SHA256, sha256("packs/fintech_v1.json"), "packs/fintech_v1.json changed under the label fin@1.0.0 (DEBT-77)")


if __name__ == "__main__":
    unittest.main()
