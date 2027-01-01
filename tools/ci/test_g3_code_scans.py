"""G3 dependency-vulnerability scan and static code-security scan (A2403, REQ-SEC-003, REQ-SEC-007; AGENT-14): the two approved scanners are pinned by version and SHA-256, installed after a checksum check that fails closed, read-only, with no secret, and each is shown red on a planted fault and green on a clean tree (A2323).

Real scanner runs need OSV_SCANNER=<path> and GOSEC=<path> (never skipped: without them the tests error). OSV_SCANNER_LOCAL_DB_CACHE_DIRECTORY may name a directory that already holds the advisory database. SYNTHETIC fixtures.
Usage: OSV_SCANNER=<path> GOSEC=<path> python3 -I tools/ci/test_g3_code_scans.py"""
import hashlib
import io
import os
import re
import shutil
import stat
import subprocess
import sys
import tarfile
import tempfile
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent.parent
sys.path.insert(0, str(HERE))
import g3_code_scans as cs  # noqa: E402

OSV = os.environ.get("OSV_SCANNER", "")
GOSEC = os.environ.get("GOSEC", "")
INSTALL = (HERE / "install_tools.sh").read_text(encoding="utf-8")
WORKFLOW = (ROOT / ".github" / "workflows" / "g3-scanners.yml").read_text(encoding="utf-8")
FETCH = re.compile(r"^fetch (\S+) (\S+) \\\n\s+([0-9a-f]{64}) (\S+)$", re.M)


def tool_bundle() -> bytes:
    """One small tarball holding every member the install script extracts; the stub curl serves it for every URL."""
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w:gz") as tf:
        for name in ("gitleaks", "syft", "gosec"):
            data = b"#!/bin/sh\nexit 0\n"
            info = tarfile.TarInfo(name)
            info.size = len(data)
            info.mode = 0o755
            tf.addfile(info, io.BytesIO(data))
    return buf.getvalue()


class InstallScript(unittest.TestCase):
    def test_it_lists_exactly_the_four_pinned_tools(self) -> None:  # AGENT-14: a new tool is a reviewed change
        self.assertEqual([m[0] for m in FETCH.findall(INSTALL)], ["gitleaks", "syft", "osv-scanner", "gosec"])

    def test_each_tool_is_pinned_by_version_and_sha256_from_its_release_page(self) -> None:
        got = {m[0]: m[1:] for m in FETCH.findall(INSTALL)}
        self.assertEqual(got["osv-scanner"][0], "https://github.com/google/osv-scanner/releases/download/v2.8.1/osv-scanner_linux_amd64")
        self.assertEqual(got["osv-scanner"][1], "57f5f728d1d2e5fe74c38e9e900d3ce707316b206360cfc3a798eb997d183b1f")
        self.assertEqual(got["gosec"][0], "https://github.com/securego/gosec/releases/download/v2.31.0/gosec_2.31.0_linux_amd64.tar.gz")
        self.assertEqual(got["gosec"][1], "2b7a0a078ae4a524459181d8eec8fb993a171c6038ffc9c0b3e8d2223f0e5cf0")
        self.assertNotIn("latest", INSTALL)

    def run_install(self, wrong: str | None) -> tuple[subprocess.CompletedProcess[str], Path]:
        """Run a copy of the install script with a stub curl serving one bundle; every pin is replaced by the bundle's hash except the tool named in `wrong`, whose pin is zeros."""
        work = Path(tempfile.mkdtemp())
        bundle = tool_bundle()
        good = hashlib.sha256(bundle).hexdigest()
        (work / "bundle").write_bytes(bundle)
        stub = work / "bin" / "curl"
        stub.parent.mkdir()
        stub.write_text('#!/bin/sh\nwhile [ $# -gt 0 ]; do if [ "$1" = -o ]; then out="$2"; fi; shift; done\ncp "' + str(work / "bundle") + '" "$out"\n')
        stub.chmod(stub.stat().st_mode | stat.S_IEXEC)

        def pin(m: re.Match[str]) -> str:
            return m.group(0).replace(m.group(3), "0" * 64 if m.group(1) == wrong else good)

        script = work / "install_tools.sh"
        script.write_text(FETCH.sub(pin, INSTALL))
        script.chmod(script.stat().st_mode | stat.S_IEXEC)
        dest = work / "dest"
        env = {"PATH": f"{stub.parent}:{os.environ['PATH']}", "HOME": str(work), "TMPDIR": str(work)}
        return subprocess.run(["bash", str(script), str(dest)], capture_output=True, text=True, env=env, check=False), dest

    def test_matching_hashes_install_all_four_tools(self) -> None:
        p, dest = self.run_install(None)
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertEqual(sorted(x.name for x in dest.iterdir()), ["gitleaks", "gosec", "osv-scanner", "syft"])
        self.assertTrue(os.access(dest / "osv-scanner", os.X_OK))

    def test_a_wrong_hash_is_refused_for_each_new_tool_and_nothing_of_it_is_installed(self) -> None:
        for tool in ("osv-scanner", "gosec"):
            with self.subTest(tool=tool):
                p, dest = self.run_install(tool)
                self.assertNotEqual(p.returncode, 0)
                self.assertIn("FAILED", p.stdout + p.stderr)
                self.assertFalse((dest / tool).exists())


class JobHoldsNoSecret(unittest.TestCase):
    def test_permissions_are_contents_read_only(self) -> None:
        self.assertEqual(re.findall(r"^\s*permissions:\n((?:\s+\S+: \S+\n)+)", WORKFLOW, re.M), ["  contents: read\n"])

    def test_no_secret_token_or_write_scope_appears(self) -> None:
        text = "\n".join(line for line in WORKFLOW.splitlines() if not line.lstrip().startswith("#"))
        for banned in ("secrets.", "GITHUB_TOKEN", "id-token", "contents: write", "issues:", "pull-requests:", "environment:", "OSV_SCANNER_API", "--upload"):
            self.assertNotIn(banned, text)
        self.assertIn("persist-credentials: false", text)

    def test_both_scanners_are_handed_to_the_aggregator_and_go_is_set_up_from_the_core_module(self) -> None:
        self.assertIn('g3_scanners.py "$RUNNER_TEMP/bin/gitleaks" "$RUNNER_TEMP/bin/osv-scanner" "$RUNNER_TEMP/bin/gosec"', WORKFLOW)
        self.assertRegex(WORKFLOW, r"actions/setup-go@[0-9a-f]{40}")
        self.assertIn("go-version-file: services/core/go.mod", WORKFLOW)

    def test_the_scans_are_read_only_and_offline_apart_from_the_advisory_database(self) -> None:
        argv = cs.osv_argv("osv-scanner", ".")
        self.assertEqual(argv[:3], ["osv-scanner", "scan", "source"])
        for needed in ("--offline-vulnerabilities", "--download-offline-databases"):
            self.assertIn(needed, argv)
        self.assertFalse([a for a in argv if "upload" in a or "api" in a or "experimental" in a or "fix" in a or "--call-analysis" in a])
        self.assertNotIn("-no-fail", cs.gosec_argv("gosec"))


class ExitCodes(unittest.TestCase):
    def test_dependency_scan_exit_codes(self) -> None:
        self.assertEqual([cs.osv_result(c) for c in (0, 1, 127, 128, 2, -9)], [0, 1, 3, 3, 3, 3])

    def test_code_scan_report_verdicts(self) -> None:
        clean = {"Golang errors": {}, "Issues": [], "Stats": {"files": 3, "found": 0}}
        self.assertEqual(cs.gosec_result(clean), 0)
        self.assertEqual(cs.gosec_result({**clean, "Issues": [{"rule_id": "G401"}], "Stats": {"files": 3, "found": 1}}), 1)
        self.assertEqual(cs.gosec_result({**clean, "Stats": {"files": 0, "found": 0}}), 3, "a scan of no files is NOT_RUN, never clean")
        self.assertEqual(cs.gosec_result({**clean, "Golang errors": {"x.go": [{"error": "no required module"}]}}), 3, "a package that did not load is NOT_RUN")
        self.assertEqual(cs.gosec_result({}), 3)


class PlantedFaults(unittest.TestCase):
    """A2323: each scanner is red on the fault it targets and green without it, in a throwaway tree."""

    def fixture(self, files: dict[str, str]) -> Path:
        d = Path(tempfile.mkdtemp())
        for name, text in files.items():
            (d / name).parent.mkdir(parents=True, exist_ok=True)
            (d / name).write_text(text)
        return d

    def test_a_planted_vulnerable_dependency_is_found_and_a_clean_one_is_not(self) -> None:
        self.assertTrue(OSV, "OSV_SCANNER is not set")
        bad = self.fixture({"go.mod": "module example.test/bad\n\ngo 1.24\n\nrequire golang.org/x/net v0.0.0-20190620200207-3b0461eec859\n"})
        good = self.fixture({"go.mod": "module example.test/good\n\ngo 1.24\n\nrequire github.com/google/uuid v1.6.0\n"})
        self.assertEqual(cs.run_dependency(OSV, str(bad)), 1)
        self.assertEqual(cs.run_dependency(OSV, str(good)), 0)

    def test_a_tree_with_no_package_file_is_not_run_never_clean(self) -> None:
        self.assertTrue(OSV, "OSV_SCANNER is not set")
        self.assertEqual(cs.run_dependency(OSV, str(self.fixture({"README.md": "x"}))), 3)

    def test_a_planted_insecure_pattern_is_found_and_clean_code_is_not(self) -> None:
        self.assertTrue(GOSEC, "GOSEC is not set")
        mod = "module example.test/x\n\ngo 1.24\n"
        bad = self.fixture({"go.mod": mod, "main.go": 'package main\n\nimport (\n\t"crypto/md5"\n\t"fmt"\n)\n\nfunc main() { fmt.Printf("%x", md5.Sum([]byte("x"))) }\n'})
        good = self.fixture({"go.mod": mod, "main.go": 'package main\n\nimport "fmt"\n\nfunc main() { fmt.Println("ok") }\n'})
        self.assertEqual(cs.run_code(GOSEC, str(bad)), 1)
        self.assertEqual(cs.run_code(GOSEC, str(good)), 0)

    def test_a_tree_with_no_go_module_is_not_run_never_clean(self) -> None:
        self.assertTrue(GOSEC, "GOSEC is not set")
        self.assertEqual(cs.run_code(GOSEC, str(self.fixture({"README.md": "x"}))), 3)

    def test_the_selftests_pass_with_the_real_scanners_and_fail_with_a_blind_one(self) -> None:
        self.assertTrue(OSV and GOSEC, "OSV_SCANNER and GOSEC are not set")
        self.assertEqual(cs.selftest_dependency(OSV), 0)
        self.assertEqual(cs.selftest_code(GOSEC), 0)
        blind = Path(tempfile.mkdtemp()) / "blind"
        blind.write_text("#!/bin/sh\necho '{\"Golang errors\":{},\"Issues\":[],\"Stats\":{\"files\":1,\"found\":0}}'\nexit 0\n")
        blind.chmod(blind.stat().st_mode | stat.S_IEXEC)
        self.assertEqual(cs.selftest_dependency(str(blind)), 3)
        self.assertEqual(cs.selftest_code(str(blind)), 3)
        shutil.rmtree(blind.parent)


if __name__ == "__main__":
    unittest.main()
