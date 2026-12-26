"""BEN-36, A1015 with A964 (INV-14, REQ-TRU-016, AGENT-25): `gwsyn` has one bench-only synthetic tenant, and no other tenant is given it. SYNTHETIC."""
import json
import subprocess
import unittest
from pathlib import Path

from benchmark.governed.bench_tenant import DATA, TenantRefused, check_bindings, pack_refs
from packs.tests.test_gwsyn_pack import may_name

ROOT = Path(__file__).resolve().parent.parent.parent
TENANT = "ten_gwsynbench"


class BenchTenant(unittest.TestCase):
    def test_there_is_one_tenant_labelled_synthetic_with_this_pack_alone(self) -> None:
        pack = json.loads((ROOT / "packs/benchmark/gwsyn_v1.json").read_text(encoding="utf-8"))
        self.assertEqual(json.loads(DATA.read_text(encoding="utf-8")), {"label": "SYNTHETIC", "tenant_id": TENANT, "pack_refs": [f"gwsyn@{pack['pack_version'].split('.')[0]}"]})
        self.assertEqual(pack_refs(TENANT), ("gwsyn@1",))

    def test_no_other_tenant_can_be_given_it(self) -> None:
        for tenant in ("ten_alpha", "ten_beta", "", TENANT + "2", TENANT.upper()):
            with self.assertRaises(TenantRefused):
                pack_refs(tenant)
            for ref in ("gwsyn@1", "gwsyn@2"):
                with self.assertRaises(TenantRefused):
                    check_bindings([(TENANT, "gwsyn@1"), (tenant, ref)])

    def test_the_bench_tenant_holds_no_other_pack_and_other_tenants_keep_theirs(self) -> None:
        with self.assertRaises(TenantRefused):
            check_bindings([(TENANT, "fin@1")])
        check_bindings([(TENANT, "gwsyn@1"), ("ten_alpha", "fin@1"), ("ten_alpha", "gwsynx@1")])

    def test_only_the_soak_wiring_uses_the_tenant_or_the_pack(self) -> None:
        out = subprocess.run(["git", "ls-files", "-z", "--", "deploy", "services", ".github", "Makefile"], cwd=ROOT, capture_output=True, check=True).stdout.decode()
        paths = [p for p in out.split("\0") if p and not p.endswith(".md")]
        self.assertGreater(len(paths), 500)
        # BEN-36 wires the tenant: only the soak's own three files may name it or the pack (the Makefile target, the compose overlay, the dispatch workflow); no other deploy, service or workflow file does. The pack's name is
        # otherwise allowed only where A1164 allows it: V's connector and C1's loader test.
        wiring = {"Makefile", "deploy/compose/bench-soak.yml", ".github/workflows/bench-soak.yml"}
        paths = [p for p in paths if p not in wiring]
        self.assertEqual([p for p in paths if TENANT.encode() in (ROOT / p).read_bytes() or (b"gwsyn" in (ROOT / p).read_bytes() and not may_name(p))], [])


if __name__ == "__main__":
    unittest.main()
