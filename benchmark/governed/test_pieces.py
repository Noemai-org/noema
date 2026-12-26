"""BEN-36 (REQ-TST-012; INV-31, INV-32; A957): the soak's pieces are read from the tree, not from a list that goes stale. Each piece is IN_TREE only when its files hold what it names; WIRED
is a separate answer (a deploy or workflow file names it). A piece that is in the tree and not wired is never reported as a pass. SYNTHETIC."""
import contextlib
import io
import tempfile
import unittest
from pathlib import Path

from benchmark.governed import pieces

ROOT = Path(__file__).resolve().parents[2]


class Pieces(unittest.TestCase):
    def test_every_piece_the_soak_needs_is_probed_once_and_by_name(self) -> None:
        names = [p["name"] for p in pieces.probe(ROOT)]
        self.assertEqual(names, ["dispatcher", "revalidator", "plan source", "verifier", "gwsyn target", "pack loader", "tenant pack set", "qualification record", "scripted provider", "soak entry"])

    def test_the_core_pieces_that_are_merged_are_in_the_tree(self) -> None:
        by_name = {p["name"]: p for p in pieces.probe(ROOT)}
        for name in ("dispatcher", "revalidator", "plan source", "verifier", "gwsyn target", "pack loader"):
            self.assertEqual(by_name[name]["in_tree"], True, name)
            self.assertEqual(by_name[name]["missing_files"], [], name)

    def test_a_piece_is_not_wired_until_a_deploy_or_workflow_file_names_it(self) -> None:
        """A tree with the pieces' own files but none of the wiring places reads as not wired (the wiring itself is read in test_soak_wiring)."""
        with tempfile.TemporaryDirectory() as tmp:
            for rel in {path for piece in pieces.PIECES for path, _ in piece.evidence}:
                dest = Path(tmp) / rel
                dest.parent.mkdir(parents=True, exist_ok=True)
                dest.write_bytes((ROOT / rel).read_bytes() if (ROOT / rel).is_file() else b"")
            by_name = {p["name"]: p for p in pieces.probe(Path(tmp))}
        for name in ("soak entry", "tenant pack set", "scripted provider"):
            self.assertFalse(by_name[name]["wired"], name)

    def test_an_empty_tree_has_no_piece_in_it(self) -> None:
        with tempfile.TemporaryDirectory() as empty:
            result = pieces.probe(Path(empty))
        self.assertTrue(all(not p["in_tree"] and not p["wired"] for p in result))
        self.assertTrue(all(p["missing_files"] for p in result))

    def test_a_file_with_the_name_missing_from_it_is_not_evidence(self) -> None:
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            for piece in pieces.PIECES:
                for path, _needle in piece.evidence:
                    target = root / path
                    target.parent.mkdir(parents=True, exist_ok=True)
                    target.write_text("nothing here", encoding="utf-8")
            result = pieces.probe(root)
        self.assertTrue(all(not p["in_tree"] for p in result))

    def test_the_report_says_what_is_wired_and_what_is_not_and_never_says_pass(self) -> None:
        text = pieces.render(pieces.probe(ROOT))
        self.assertIn("IN_TREE", text)
        self.assertIn("NOT WIRED", text)
        self.assertNotIn("PASS", text)

    def test_the_command_prints_the_report_and_exits_3_while_a_piece_is_not_wired(self) -> None:
        with contextlib.redirect_stdout(io.StringIO()) as out:
            code = pieces.main([])
        self.assertEqual(code, 3)
        self.assertIn("soak entry", out.getvalue())

    def test_a_piece_in_the_tree_and_not_wired_is_exit_3_and_only_all_wired_is_exit_0(self) -> None:
        row = {"name": "x", "owner": "y", "in_tree": True, "missing_files": [], "wired": False, "gap": "g"}
        self.assertEqual(pieces.exit_code([row]), 3)
        self.assertEqual(pieces.exit_code([{**row, "in_tree": False, "wired": True}]), 3)
        self.assertEqual(pieces.exit_code([]), 3)
        self.assertEqual(pieces.exit_code([{**row, "wired": True}]), 0)


if __name__ == "__main__":
    unittest.main()
