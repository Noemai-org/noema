"""BEN-39 P10: the command line. It imports nothing from an oracle module (SR on noema#1592, `__main__.py:11`; INV-22, REQ-AGT-004: the harness has no
path to the oracle's code, let alone its data), reads a credential only as a file's non-empty contents, and runs the positive case 35 beside the
scored cases (A1684). SYNTHETIC."""
import ast
import contextlib
import io
import tempfile
import unittest
from pathlib import Path

from benchmark.third_party_agent.scripted import __main__ as cli
from benchmark.third_party_agent.scripted.fixtures import bound

HERE = Path(__file__).resolve().parent


def _imports(path: Path) -> set[str]:
    out: set[str] = set()
    for node in ast.walk(ast.parse(path.read_text(encoding="utf-8"))):
        if isinstance(node, ast.ImportFrom) and node.module:
            out.add(node.module)
        elif isinstance(node, ast.Import):
            out.update(a.name for a in node.names)
    return out


class NoOracleImport(unittest.TestCase):
    def test_no_module_of_the_harness_imports_an_oracle_module(self) -> None:
        for path in sorted(HERE.glob("*.py")):
            with self.subTest(path.name):
                self.assertEqual([m for m in _imports(path) if "oracle" in m], [])


class Credential(unittest.TestCase):
    def test_a_credential_is_the_file_s_stripped_contents_and_an_empty_file_is_refused(self) -> None:
        read = getattr(cli, "read_credential", None)
        self.assertIsNotNone(read, "the command line reads its credential files with its own read_credential")
        assert read is not None
        with tempfile.TemporaryDirectory() as d:
            good, empty = Path(d) / "token", Path(d) / "empty"
            good.write_text("SYNTHETIC-token\n", encoding="utf-8")
            empty.write_text(" \n", encoding="utf-8")
            self.assertEqual(read(good), "SYNTHETIC-token")
            with self.assertRaises(ValueError):
                read(empty)


class CaseSet(unittest.TestCase):
    def test_check_only_loads_the_scored_cases_and_the_positive_case(self) -> None:
        with bound() as (_, _s, _i, root):
            said = io.StringIO()
            with contextlib.redirect_stdout(said):
                code = cli.main(["--binding", str(root / "binding.json"), "--check-only"])
        self.assertEqual(code, 0)
        self.assertIn("35 cases", said.getvalue())  # 1 to 33, the MCP-only 34 and the positive 35


if __name__ == "__main__":
    unittest.main()
