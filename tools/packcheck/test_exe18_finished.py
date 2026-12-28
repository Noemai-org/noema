"""EXE-18 (A2035, A2036; PERD REQ-EXE-002; INV-14, INV-19): a new version of a pack may not drop a finished status the version before it had. SYNTHETIC: every pack is the fixture pack with work items, changed in
memory; the shipped pack is not changed.
Usage: python3 -I tools/packcheck/test_exe18_finished.py"""
import contextlib
import copy
import io
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import checks  # noqa: E402,F401
import finished  # noqa: E402
from test_exe18_handoff import DELIVER, PACK, cap, handoff_pack  # noqa: E402

SOURCE = "fin.src.case_system"


def shipped() -> dict:
    return json.loads(PACK.read_text(encoding="utf-8"))


def words(*statuses: str) -> dict:
    p = handoff_pack()
    p["handoff"]["terminal_statuses"] = list(statuses)
    return p


def console(with_status: bool = False) -> dict:
    p = shipped()
    p["schema_version"] = "3.1"
    p["handoff"] = {"steps": [], "destinations": ["CONSOLE"], "destination_has_status": with_status}
    if with_status:
        p["handoff"]["terminal_statuses"] = ["Opened"]
    return p


class FinishedStatuses(unittest.TestCase):
    def dropped(self, previous: dict, new: dict, *want: str) -> None:
        found = finished.check_previous(new, previous)
        self.assertEqual(len(found), len(want), found)
        for w in want:
            self.assertTrue(any(w in m for _, m in found), f"want {w!r} in {found}")

    def test_the_words_describe_the_system_the_delivery_is_read_back_from(self) -> None:  # A2035
        self.assertEqual(finished.finished_words(words("Done")), {SOURCE: ["Done"]})
        for p in (shipped(), console(), console(with_status=True)):
            self.assertEqual(finished.finished_words(p), {})

    def test_the_same_words_or_more_pass(self) -> None:
        self.dropped(words("CLOSED", "Done"), words("Done", "CLOSED"))
        self.dropped(words("CLOSED"), words("CLOSED", "Done"))
        self.dropped(shipped(), shipped())

    def test_a_dropped_word_is_refused(self) -> None:  # A2036
        self.dropped(words("CLOSED", "Done"), words("CLOSED"), "Done")
        self.dropped(words("CLOSED", "Done"), words("CLOSED", "done"), "Done")
        self.dropped(words("A", "B", "CLOSED"), words("CLOSED"), "'A'", "'B'")

    def test_the_words_go_with_the_declaration(self) -> None:
        for new in (shipped(), console(), console(with_status=True)):
            self.dropped(words("CLOSED", "Done"), new, "Done")
            self.dropped(words("CLOSED"), new)

    def test_a_delivery_that_moves_to_another_system_drops_the_words_of_the_first(self) -> None:
        moved = words("CLOSED", "Done")
        cap(moved, DELIVER)["verification"]["source"] = "fin.src.core_ledger"
        self.dropped(words("CLOSED", "Done"), moved, "Done")

    def test_a_pack_that_declared_nothing_had_the_one_word_the_core_uses(self) -> None:
        self.dropped(shipped(), words("Done"), "CLOSED")
        self.dropped(console(), words("Done"), "CLOSED")
        self.dropped(shipped(), words("Done", "CLOSED"))

    def test_a_console_handoff_on_the_shipped_pack_drops_nothing(self) -> None:  # release B
        self.dropped(shipped(), console())

    def test_a_system_the_pack_no_longer_has_is_still_compared(self) -> None:
        new = console()
        new["evidence_sources"] = [s for s in new["evidence_sources"] if s["source_id"] != SOURCE]
        self.dropped(words("CLOSED", "Done"), new, "Done")

    def test_another_pack_is_not_a_previous_version(self) -> None:
        other = copy.deepcopy(shipped())
        other["pack_id"] = "syn"
        self.dropped(other, shipped(), "not a version of this pack")


class CommandLine(unittest.TestCase):
    """The command as the Makefile runs it."""

    def setUp(self) -> None:
        import importlib.util
        spec = importlib.util.spec_from_file_location("packcheck_main", Path(__file__).resolve().parent / "__main__.py")
        assert spec and spec.loader
        self.cli = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(self.cli)

    def run_cli(self, *args: str) -> tuple[int, str]:
        out = io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(out):
            code = self.cli.main(list(args))
        return code, out.getvalue()

    def previous(self, content: str) -> str:
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        path = Path(folder.name) / "previous.json"
        path.write_text(content, encoding="utf-8")
        return str(path)

    def test_the_shipped_pack_against_itself_passes(self) -> None:
        self.assertEqual(self.run_cli("validate", "--previous", str(PACK), str(PACK))[0], 0)

    def test_a_dropped_word_fails_the_command(self) -> None:
        code, out = self.run_cli("validate", "--previous", self.previous(json.dumps(words("CLOSED", "Done"))), str(PACK))
        self.assertEqual(code, 1, out)
        self.assertIn("finished_statuses", out)

    def test_a_previous_version_that_cannot_be_read_never_passes(self) -> None:
        self.assertEqual(self.run_cli("validate", "--previous", self.previous(""), str(PACK))[0], 1)
        self.assertEqual(self.run_cli("validate", "--previous", self.previous("[]"), str(PACK))[0], 1)
        self.assertEqual(self.run_cli("validate", "--previous", "/nowhere/previous.json", str(PACK))[0], 2)
        self.assertEqual(self.run_cli("validate", str(PACK), "--previous")[0], 2)


class Wiring(unittest.TestCase):
    def test_the_repository_compares_every_pack_that_has_a_handoff_to_give(self) -> None:
        text = (Path(__file__).resolve().parents[2] / "Makefile").read_text(encoding="utf-8")
        recipe = text.split("contracts-validate:", 1)[1].split("\n\n", 1)[0]
        for name in ("packs/fintech_v1.json", "packs/acct_v1.json"):
            self.assertIn(name, recipe)
        self.assertIn("--previous", recipe)
        self.assertIn("merge-base", recipe)


if __name__ == "__main__":
    unittest.main()
