"""DEBT-77 (A1659, A1661; AGENT-16, A1466): the pair (pack label, manifest SHA-256) of the fintech pack is pinned. The recorded `gw1-compile` requests carry the pack, so a change of the pack under the
same label `fin@1.0.0` would make a recording no longer serve, and a paid re-record is barred (A1466). The bump of `pack_version` and every pin rides on the next authorised re-record, in one pull request
with a Founder-approved `.github` edit; that pull request changes the label and, with it, the pins below. This test changes no request byte. SYNTHETIC.

The manifest pin moves in the pull request of the proposed SYNTHETIC values (A1947 to A1977, relayed), and only if a Founder merges it. The pack file's pin moves with it:
three evidence sources gain `read_capability` (A1949). No model request carries a source, and the tests of the recorded G1 and GW1 requests find every request served as before."""
import hashlib
import json
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
LABEL = "fin@1.0.0"
MANIFEST_SHA256 = "0e209061d419bcef39ed051d74487c7a41a608781404e4c15906b201fb87c79e"  # packs/fintech/manifest.v3.json: it lists the SHA-256 of every pack file the core loads
PACK_SHA256 = "96fafee0bc7f83c8141104fa2f0e0fcb22e370e7dd61cab46e9a78db2506cc49"  # packs/fintech_v1.json: the pack the compile request carries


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
