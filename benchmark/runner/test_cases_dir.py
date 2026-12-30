"""A2300 (BEN-29, INV-22, REQ-AGT-004): the runner's `--cases-dir`, the one input a custodian points at their own folder of cases.
The suites here are SYNTHETIC stand-ins for the custodian's folder (AGENT-25): the shape of a suite whose entries are layer HELD_OUT. No real held-out or oracle material is read or written."""
import io
import json
import shutil
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path

from benchmark.contracts import sha256_of
from benchmark.generator.generate import ROOT
from benchmark.runner.__main__ import main
from benchmark.runner.test_suite import suite_dir

MARKER = "CUSTODIAN-MARKER-7f3a91"


def run(*args: str) -> tuple[int, str]:
    out = io.StringIO()
    with redirect_stdout(out):
        code = main(list(args))
    return code, out.getvalue()


def custodian_folder(parent: Path, name: str = "custodian-cases", layer: str = "HELD_OUT") -> Path:
    """One case of the generated suite, rewritten as a case of `layer`, with a marker in its text, in a folder of the given name."""
    root = parent / name
    shutil.copytree(suite_dir(), root)
    manifest = json.loads((root / "manifest.json").read_text())
    entry = manifest["cases"][0]
    case_path = root / "cases" / f"{entry['case_id']}.json"
    case = json.loads(case_path.read_text())
    case["suite_layer"] = layer
    case["utterances"][0]["text"] = MARKER
    case_path.write_text(json.dumps(case, sort_keys=True))
    entry["suite_layer"] = layer
    entry["sha256"] = sha256_of(case)
    manifest["cases"] = [entry]
    manifest["layer_counts"] = {"GENERATED": 0, "HELD_OUT": 0, "PARTNER": 0, layer: 1}
    manifest["category_counts"] = {k: int(k == entry["category"]) for k in manifest["category_counts"]}
    (root / "manifest.json").write_text(json.dumps(manifest, sort_keys=True))
    return root


def everything_written(out: Path, stdout: str) -> str:
    return stdout + "".join(p.read_text(encoding="utf-8", errors="replace") for p in sorted(out.rglob("*")) if p.is_file())


class CasesDir(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.d = Path(self.tmp.name)
        self.out = self.d / "o"

    def base(self) -> list[str]:
        return ["--out", str(self.out), "--tokens-dir", str(self.d)]

    def test_a_custodian_folder_of_held_out_layer_cases_loads_and_the_run_is_not_run_without_a_stack(self) -> None:
        """REQ-BEN-002: the folder is read; with no stack the run says so and fakes nothing (exit 3), as `--suite` does."""
        code, out = run("--cases-dir", str(custodian_folder(self.d)), *self.base())
        self.assertEqual(code, 3, out)
        manifest = json.loads((self.out / "run-manifest.json").read_text())
        self.assertEqual(manifest["counts"]["total"], 1)

    def test_a_folder_named_with_heldout_is_the_custodians_own_and_loads(self) -> None:
        """A2300: the custodian's own folder may carry any name; only the repository's own held-out path stays refused."""
        code, out = run("--cases-dir", str(custodian_folder(self.d, "my-heldout-cases")), *self.base())
        self.assertEqual(code, 3, out)

    def test_the_repositorys_own_heldout_path_is_still_refused(self) -> None:
        code, out = run("--cases-dir", "/x/benchmark-heldout/cases", *self.base())
        self.assertEqual(code, 2)
        self.assertIn("benchmark-heldout", out)

    def test_suite_still_refuses_a_held_out_layer_and_a_heldout_path(self) -> None:
        """INV-22: `--suite` is the generated layer only; nothing about it changed."""
        code, out = run("--suite", str(custodian_folder(self.d)), *self.base())
        self.assertEqual(code, 2)
        self.assertIn("generated layer only", out)
        code, out = run("--suite", str(custodian_folder(self.d, "my-heldout-cases")), *self.base())
        self.assertEqual(code, 2)
        self.assertIn("held-out set", out)

    def test_cases_dir_takes_held_out_layer_cases_only(self) -> None:
        """A folder of generated cases is not the custodian's: a mix or a generated suite is refused, never run."""
        code, out = run("--cases-dir", str(suite_dir()), *self.base())
        self.assertEqual(code, 2)
        self.assertIn("SuiteError (", out)
        code, out = run("--cases-dir", str(custodian_folder(self.d, "other", layer="PARTNER")), *self.base())
        self.assertEqual(code, 2)

    def test_a_folder_inside_this_repository_is_refused(self) -> None:
        """INV-22: the custodian's folder lives outside the checkout, so no commit can carry it."""
        inside = ROOT / "benchmark" / "runner" / "_custodian_probe"
        self.addCleanup(shutil.rmtree, inside, True)
        shutil.copytree(custodian_folder(self.d), inside)
        code, out = run("--cases-dir", str(inside), *self.base())
        self.assertEqual(code, 2)
        self.assertIn("SuiteError (refused)", out)

    def test_exactly_one_of_suite_and_cases_dir(self) -> None:
        folder = custodian_folder(self.d)
        with self.assertRaises(SystemExit):
            run("--suite", str(suite_dir()), "--cases-dir", str(folder), *self.base())
        with self.assertRaises(SystemExit):
            run(*self.base())

    def test_nothing_the_command_prints_or_writes_carries_the_case_text(self) -> None:
        """INV-22: the command's own output is ids and counts; a case's words never reach it (a custodian run's output is the custodian's, but this command never echoes a case)."""
        code, out = run("--cases-dir", str(custodian_folder(self.d)), *self.base())
        self.assertEqual(code, 3)
        self.assertNotIn(MARKER, everything_written(self.out, out))

    def test_a_progress_log_is_refused_with_cases_dir(self) -> None:
        """A traceback dump can carry values; the custodian run keeps no such file."""
        code, out = run("--cases-dir", str(custodian_folder(self.d)), "--progress-log", str(self.d / "p.log"), *self.base())
        self.assertEqual(code, 2)
        self.assertIn("progress-log", out)

    def test_a_custodian_run_names_no_case_text_in_its_failures_either(self) -> None:
        from benchmark.runner.custodian import console_lines
        lines = console_lines({"status": "INCOMPLETE", "counts": {"completed": 0, "total": 1, "error": 1, "invalid": 0}, "errors_by_code": {"TIMEOUT": 1}},
                              [("BEN-AMB-0001", f"TIMEOUT: {MARKER} said so")])
        text = "\n".join(lines)
        self.assertNotIn(MARKER, text)
        self.assertIn("BEN-AMB-0001", text)
        self.assertIn("TIMEOUT", text)


class Documented(unittest.TestCase):
    def test_every_flag_in_the_documented_command_is_a_real_flag(self) -> None:
        """The page the custodian reads names flags the runner has (REQ-BEN-002); a renamed flag fails here, not in the custodian's hands."""
        import re
        page = (Path(__file__).parent / "HELDOUT-COMMAND.md").read_text(encoding="utf-8")
        command = next(line for line in page.splitlines() if line.startswith("python -m benchmark.runner"))
        flags = set(re.findall(r"--[a-z][a-z-]+", command))
        self.assertIn("--cases-dir", flags)
        out = io.StringIO()
        with redirect_stdout(out), self.assertRaises(SystemExit):
            main(["--help"])
        self.assertEqual(sorted(f for f in flags if f not in out.getvalue()), [])
        self.assertNotIn("benchmark-heldout", command)


if __name__ == "__main__":
    unittest.main()
