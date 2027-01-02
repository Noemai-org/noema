"""A2300 (BEN-29, INV-22, REQ-AGT-004): the custodian command reads the custodian's own folder and nothing else, and says nothing about what is in it.
Every folder here is a SYNTHETIC stand-in built under a temporary directory (AGENT-25); no held-out or oracle material is read or written. The words in these files are markers, never scenario text.
What is proved: a link, a `..`, a special file or an unreadable part of the folder is refused, never followed, never blocked on; and no failure message carries a word from a file."""
import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from benchmark.generator.generate import ROOT
from benchmark.runner.test_cases_dir import MARKER, custodian_folder, everything_written, run

LOOKALIKE = "SYNTHETIC-LOOKALIKE-MARKER-2c81"


def scenario_with_faults(folder: Path) -> str:
    """The id of a scenario in the folder (the first); the folder holds one."""
    manifest = json.loads((folder / "manifest.json").read_text())
    return str(manifest["cases"][0]["case_id"])


def move_out_and_link(folder: Path, outside: Path, relative: str) -> Path:
    """Move `relative` out of the folder and leave a link to it in its place: the folder now reads through a link to a place it does not hold."""
    target = outside / relative.replace("/", "__")
    outside.mkdir(parents=True, exist_ok=True)
    shutil.move(str(folder / relative), target)
    (folder / relative).symlink_to(target)
    return target


class Contained(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.d = Path(self.tmp.name)
        self.out = self.d / "o"
        self.folder = custodian_folder(self.d)
        self.outside = self.d / "elsewhere"

    def go(self, folder: Path | None = None) -> tuple[int, str]:
        code, printed = run("--cases-dir", str(folder or self.folder), "--out", str(self.out), "--tokens-dir", str(self.d))
        return code, everything_written(self.out, printed) if self.out.exists() else printed

    def refused(self) -> str:
        code, text = self.go()
        self.assertEqual(code, 2, text)
        self.assertIn("unusable suite", text)
        return text

    def test_a_scenario_file_that_is_a_link_out_of_the_folder_is_refused(self) -> None:
        """INV-22: a link inside the folder to a file outside it is a read outside the folder; the load refuses it."""
        move_out_and_link(self.folder, self.outside, f"cases/{scenario_with_faults(self.folder)}.json")
        self.refused()

    def test_the_manifest_that_is_a_link_is_refused(self) -> None:
        move_out_and_link(self.folder, self.outside, "manifest.json")
        self.refused()

    def test_a_fixture_that_is_a_link_is_refused(self) -> None:
        fixtures = sorted((self.folder / "fixtures").iterdir())
        move_out_and_link(self.folder, self.outside, f"fixtures/{fixtures[0].name}")
        self.refused()

    def test_a_folder_inside_the_folder_that_is_a_link_is_refused(self) -> None:
        """A link in place of `cases` carries every scenario file out of the folder at once."""
        target = self.outside / "cases"
        target.parent.mkdir(parents=True)
        shutil.move(str(self.folder / "cases"), target)
        (self.folder / "cases").symlink_to(target, target_is_directory=True)
        self.refused()

    def test_a_link_to_a_place_named_for_the_repositorys_own_held_out_path_is_refused_and_unread(self) -> None:
        """The file a link points to is a lookalike of the repository's held-out path; its words never reach the output, and the run does not use it."""
        lookalike = self.d / "benchmark-heldout"
        lookalike.mkdir()
        (lookalike / "x.json").write_text(json.dumps({"words": LOOKALIKE}))
        name = f"cases/{scenario_with_faults(self.folder)}.json"
        (self.folder / name).unlink()
        (self.folder / name).symlink_to(lookalike / "x.json")
        text = self.refused()
        self.assertNotIn(LOOKALIKE, text)

    def test_a_dot_dot_path_into_this_repository_is_refused_after_it_is_resolved(self) -> None:
        sneaky = Path(os.path.relpath(ROOT / "benchmark", self.folder))
        code, text = self.go(self.folder / sneaky)
        self.assertEqual(code, 2, text)

    def test_a_dot_dot_that_stays_outside_the_repository_is_the_same_folder(self) -> None:
        """Resolution is by the real path: `a/../custodian-cases` is the folder, not a refusal and not another place."""
        roundabout = self.d / "nowhere" / ".." / self.folder.name
        (self.d / "nowhere").mkdir()
        code, text = self.go(roundabout)
        self.assertEqual(code, 3, text)

    def test_a_pipe_in_place_of_a_scenario_file_is_refused_without_blocking(self) -> None:
        """A named pipe has no writer; reading it as a file would wait for one forever. The load refuses it and returns."""
        name = f"cases/{scenario_with_faults(self.folder)}.json"
        (self.folder / name).unlink()
        os.mkfifo(self.folder / name)
        try:
            done = subprocess.run([sys.executable, "-m", "benchmark.runner", "--cases-dir", str(self.folder), "--out", str(self.out), "--tokens-dir", str(self.d)],
                                  cwd=ROOT, capture_output=True, text=True, timeout=30)
        except subprocess.TimeoutExpired:
            self.fail("the load blocked reading a named pipe")
        self.assertEqual(done.returncode, 2, done.stdout + done.stderr)

    def test_a_folder_in_place_of_a_scenario_file_is_refused(self) -> None:
        name = f"cases/{scenario_with_faults(self.folder)}.json"
        (self.folder / name).unlink()
        (self.folder / name).mkdir()
        self.refused()

    @unittest.skipIf(os.geteuid() == 0, "the owner of a folder can read it whatever its mode: this runs where the tests do not run as the superuser (CI)")
    def test_an_unreadable_part_of_the_folder_is_refused_by_name_not_by_a_traceback(self) -> None:
        (self.folder / "fixtures").chmod(0)
        self.addCleanup((self.folder / "fixtures").chmod, 0o755)
        text = self.refused()
        self.assertNotIn("Traceback", text)


class Silent(unittest.TestCase):
    """INV-22: no failure message carries a word from a file of the folder (a key, a value, a fragment)."""

    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.d = Path(self.tmp.name)
        self.out = self.d / "o"
        self.folder = custodian_folder(self.d)

    def go(self) -> tuple[int, str]:
        code, printed = run("--cases-dir", str(self.folder), "--out", str(self.out), "--tokens-dir", str(self.d))
        return code, everything_written(self.out, printed) if self.out.exists() else printed

    def edit_scenario(self, change: object) -> None:
        path = self.folder / "cases" / f"{scenario_with_faults(self.folder)}.json"
        document = json.loads(path.read_text())
        change(document)  # type: ignore[operator]
        path.write_text(json.dumps(document, sort_keys=True))

    def loader_message(self) -> str:
        """The loader's own message, read directly: the command now prints only its class and kind, so the loader's redaction (`QUOTED`) is checked here, where the plant `echoes_values` turns it red."""
        from benchmark.runner import custodian
        from benchmark.runner.suite import SuiteError
        try:
            custodian.load(self.folder)
        except SuiteError as error:
            return str(error)
        return ""

    def test_a_repeated_key_does_not_print_the_key(self) -> None:
        path = self.folder / "cases" / f"{scenario_with_faults(self.folder)}.json"
        path.write_text('{"%s": 1, "%s": 2}' % (MARKER, MARKER))
        code, text = self.go()
        self.assertEqual(code, 2, text)
        self.assertNotIn(MARKER, text)
        self.assertNotIn(MARKER, self.loader_message())

    def test_a_manifest_value_that_fails_its_schema_is_not_printed(self) -> None:
        manifest = json.loads((self.folder / "manifest.json").read_text())
        manifest["suite_id"] = MARKER
        manifest["layer_counts"] = {"GENERATED": 0, "HELD_OUT": MARKER, "PARTNER": 0}
        (self.folder / "manifest.json").write_text(json.dumps(manifest, sort_keys=True))
        code, text = self.go()
        self.assertEqual(code, 2, text)
        self.assertNotIn(MARKER, text)
        self.assertNotIn(MARKER, self.loader_message())

    def test_text_that_is_not_json_is_not_printed(self) -> None:
        (self.folder / "manifest.json").write_text(f"{MARKER} is not json")
        code, text = self.go()
        self.assertEqual(code, 2, text)
        self.assertNotIn(MARKER, text)

    def test_a_scenario_file_that_changed_since_the_manifest_names_only_its_id(self) -> None:
        self.edit_scenario(lambda doc: doc.update({"extra_" + MARKER: MARKER}))
        code, text = self.go()
        self.assertEqual(code, 2, text)
        self.assertNotIn(MARKER, text)

    def test_a_scenario_that_fails_its_schema_is_excluded_by_id_alone(self) -> None:
        """The manifest's digest is recomputed, so the edited file is read as written; it fails the case schema and is excluded, never echoed."""
        from benchmark.contracts import sha256_of
        path = self.folder / "cases" / f"{scenario_with_faults(self.folder)}.json"
        document = json.loads(path.read_text())
        document["utterances"] = MARKER
        path.write_text(json.dumps(document, sort_keys=True))
        manifest = json.loads((self.folder / "manifest.json").read_text())
        manifest["cases"][0]["sha256"] = sha256_of(document)
        (self.folder / "manifest.json").write_text(json.dumps(manifest, sort_keys=True))
        code, text = self.go()
        self.assertNotIn(MARKER, text)
        self.assertIn(code, (1, 2, 3), text)


if __name__ == "__main__":
    unittest.main()
