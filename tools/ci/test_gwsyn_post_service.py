"""BEN-36 (SEC-21, EXE-15; INV-22, INV-29, AGENT-08, AGENT-25; Founder approval of 2 Jan 2027): the service that posts the gwsyn qualification through the ops route, and the step that calls it.
It is a copy of gw1-qualification-post with its own entrypoint and command, and it mounts only what it needs: never the repository root, never benchmark/hidden (noema#2135). SYNTHETIC.
The files are read as text and YAML; nothing here starts a container."""
import re
import sys
import unittest
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[2]
OPS = ROOT / "deploy" / "compose" / "bench-gw1-ops.yml"
WORKFLOW = ROOT / ".github" / "workflows" / "bench-gw1-stack.yml"
NAME = "gwsyn-qualification-post"
COMMAND = ["--records", "/bench-out/gwsyn-qualification.json", "--out", "/bench-out/gwsyn-posted.json", "--ops-url", "https://ops:8443", "--tenant", "ten_gwsynbench", "--ops-ca", "/tls/operator-ca.crt",
           "--operator-cert", "/tls/operator-client.crt", "--operator-key", "/tls/operator-client.key"]
ALLOWED_MOUNTS = {
    "../../benchmark/__init__.py:/repo/benchmark/__init__.py:ro",
    "../../benchmark/contracts.py:/repo/benchmark/contracts.py:ro",
    "../../benchmark/connector_kit:/repo/benchmark/connector_kit:ro",
    "../../packs/benchmark/gwsyn_v1.json:/repo/packs/benchmark/gwsyn_v1.json:ro",
    "./secrets/tls:/tls:ro",
    "${NOEMA_BENCH_OUT:?set by the workflow}/gwsyn:/bench-out",
}


def service() -> dict:
    return yaml.safe_load(OPS.read_text(encoding="utf-8"))["services"][NAME]


class Service(unittest.TestCase):
    def test_entrypoint_and_command_are_the_approved_ones(self) -> None:
        s = service()
        self.assertEqual(s["entrypoint"], ["python", "-m", "benchmark.connector_kit.post_gwsyn"])
        self.assertEqual(s["command"], COMMAND)

    def test_it_mounts_only_what_it_needs(self) -> None:  # INV-22: not the repository root, not benchmark/hidden, not the whole bench output
        mounts = set(service()["volumes"])
        self.assertEqual(mounts, ALLOWED_MOUNTS)
        for m in mounts:
            self.assertNotIn("hidden", m)
            self.assertNotRegex(m.split(":")[0], r"^\.\./\.\.$|^\.\./\.\./?$")

    def test_it_is_as_hardened_as_the_copy_and_has_its_own_profile(self) -> None:
        s, c = service(), yaml.safe_load(OPS.read_text(encoding="utf-8"))["services"]["gw1-qualification-post"]
        for key in ("image", "networks", "user", "restart", "read_only", "security_opt", "cap_drop", "working_dir", "environment", "depends_on"):
            self.assertEqual(s[key], c[key], key)
        self.assertEqual(s["profiles"], ["gwsyn-post"])  # bench-up must not start it before the records exist

    def test_no_key_secret_or_token_is_named(self) -> None:
        text = OPS.read_text(encoding="utf-8").split(f"  {NAME}:")[1]
        self.assertNotRegex(text.lower(), r"seed|password|bearer|token")
        self.assertEqual(re.findall(r"[\w./-]*\.key\b", text), ["/tls/operator-client.key"])  # only the operator client key FILE path under /tls is named


class Workflow(unittest.TestCase):
    def setUp(self) -> None:
        self.doc = yaml.safe_load(WORKFLOW.read_text(encoding="utf-8"))
        self.steps = self.doc["jobs"]["gw1-stack"]["steps"]

    def test_the_stack_holds_the_gwsyn_tenant(self) -> None:
        self.assertIn("ten_gwsynbench", self.doc["jobs"]["gw1-stack"]["env"]["NOEMA_TENANTS"].split())

    def test_a_step_after_the_gw1_qualification_calls_the_service_once(self) -> None:
        names = [s.get("name", "") for s in self.steps]
        qualify = next(i for i, n in enumerate(names) if n.startswith("Qualify the writes with the kit"))
        calls = [i for i, s in enumerate(self.steps) if NAME in s.get("run", "")]
        self.assertEqual(len(calls), 1)
        self.assertGreater(calls[0], qualify)
        run = self.steps[calls[0]]["run"]
        self.assertIn("qualify_gwsyn --out benchmark/out/gwsyn/gwsyn-qualification.json", run)  # the measurement the post reads
        self.assertRegex(run, r"run --rm --no-deps " + NAME)
        self.assertNotRegex(run, r"\|\| true")  # a failed post fails the step: nothing is retried or hidden (AGENT-08)

    def test_no_secret_is_named_in_the_step(self) -> None:
        step = next(s for s in self.steps if NAME in s.get("run", ""))
        self.assertNotRegex(str(step).lower(), r"secrets\.|seed|password|token")


if __name__ == "__main__":
    unittest.main()
