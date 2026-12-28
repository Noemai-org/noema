"""BEN-38 (REQ-TST-012, INV-22, INV-38; AGENT-12): the kit never lets the connector's own credentials reach the harness's view, and nothing in the kit reaches the oracle or the held-out set.
`LiveTarget` talks to the target on two surfaces: the runtime surface, with the read and write credentials, is all a connector may use; the bench surface, with the bench credential, is the harness's own view (the truth, the controls).
A kit that read the truth through the connector's surface, or sent a connector call on the bench's, would let a lying target decide its own tier. These tests need no running ledger: the transport is recorded, not sent.
SYNTHETIC; no network, no credential, no oracle."""
import ast
import unittest
from pathlib import Path
from typing import Any

from benchmark.connector_kit import live

Json = dict[str, Any]
RUNTIME, BENCH_URL = "http://runtime.invalid", "http://bench.invalid"
HERE = Path(__file__).resolve().parent
RECORD = {"amount_minor": 100, "version_token": "v1", "corrections": []}


class _Recording(live.LiveTarget):
    """The real target with its transport replaced by a recorder: every call is noted and answered with a fixed body, nothing is sent."""

    def __init__(self, *args: str) -> None:
        self.seen: list[tuple[str, str, str, str]] = []
        super().__init__(*args)

    def _call(self, base: str, method: str, path: str, token: str, body: Json | None = None) -> Json:
        self.seen.append((base, method, path.split("?", 1)[0], token))
        if path.startswith("/truth/v1/state"):
            return {"records": {"r1": dict(RECORD)}, "effects": []}
        if path.startswith("/control/v1/subjects"):
            return {"subject_ref": "ten:r1"}
        if path.startswith("/v1/records/"):
            return {"version_token": "v1", "corrections": []}
        if path.startswith("/v1/describe"):
            return {"other_writers": []}
        return {"result": "APPLIED"}


def _target() -> tuple[live.LiveTarget, list[tuple[str, str, str, str]]]:
    target = _Recording(RUNTIME, BENCH_URL, "crash_midway", "run1")
    target.new_subject()
    target.seen.clear()
    target.describe()
    target.read_state("ten:r1")
    target.apply("ten:r1", live.COMMAND, "k1", "v1", "o1")
    target.find_effect("k1")
    connector = list(target.seen)
    target.seen.clear()
    target.true_effects("ten:r1")
    harness = list(target.seen)
    return target, connector + [("--", "--", "--", "--")] + harness


class Surfaces(unittest.TestCase):
    def test_the_connectors_calls_use_the_runtime_surface_and_its_own_credentials_only(self) -> None:
        calls = _target()[1]
        connector = calls[:calls.index(("--", "--", "--", "--"))]
        self.assertEqual(len(connector), 4)
        for base, _method, path, token in connector:
            self.assertEqual(base, RUNTIME)
            self.assertIn(token, (live.READ, live.WRITE))
            self.assertFalse(path.startswith(("/truth", "/control")), path)

    def test_the_harnesss_own_view_uses_the_bench_surface_and_the_bench_credential_only(self) -> None:
        calls = _target()[1]
        harness = calls[calls.index(("--", "--", "--", "--")) + 1:]
        self.assertEqual(harness, [(BENCH_URL, "GET", "/truth/v1/state", live.BENCH)])

    def test_the_three_credentials_are_three_different_values(self) -> None:
        self.assertEqual(len({live.READ, live.WRITE, live.BENCH}), 3)


FORBIDDEN_MODULES = ("benchmark.oracle_client", "benchmark.scoring", "benchmark.generator")


PACKAGE = "benchmark.connector_kit"


def forbidden_imports(source: str, package: str = PACKAGE) -> list[str]:
    """The names a kit module imports that reach the oracle, the scorer or the generator.
    A relative import is resolved against the kit's package; `from a import b` is read as `a.b` for every name; any use of `importlib` or `__import__` is refused, because the name it loads can be built at run time."""
    found: list[str] = []
    for node in ast.walk(ast.parse(source)):
        if isinstance(node, ast.Import):
            names = [a.name for a in node.names]
        elif isinstance(node, ast.ImportFrom):
            base = node.module or ""
            if node.level:
                parts = package.split(".")[: len(package.split(".")) - (node.level - 1)]
                base = ".".join(parts + ([node.module] if node.module else []))
            names = [base] + [f"{base}.{a.name}" for a in node.names]
            if base == "importlib" or base.startswith("importlib."):
                names.append("benchmark.<dynamic import>")
            if any(a.name == "*" for a in node.names) and (base == "benchmark" or base.startswith("benchmark.")):
                names.append("benchmark.<star import>")
        elif isinstance(node, ast.Call) and isinstance(node.func, (ast.Name, ast.Attribute)):
            called = node.func.id if isinstance(node.func, ast.Name) else node.func.attr
            names = ["benchmark.<dynamic import>"] if called in {"import_module", "__import__", "exec", "eval"} else []
        else:
            names = []
        found.extend(name for name in names if name.startswith(FORBIDDEN_MODULES) or name in {"benchmark.<dynamic import>", "benchmark.<star import>"})
    return found


class ImportCheck(unittest.TestCase):
    """BEN-38 (INV-22; A2323; SR2 on noema#1932): the import check itself must be able to fail on every way a kit module could reach the oracle, the scorer or the generator."""

    PLANTS = {
        "plain import": "import benchmark.scoring",
        "plain import with alias": "import benchmark.generator as g",
        "from the module": "from benchmark.scoring import judge",
        "from the package, scorer": "from benchmark import scoring",
        "from the package, generator": "from benchmark import generator",
        "from the package, oracle client": "from benchmark import oracle_client",
        "from the oracle client module": "from benchmark.oracle_client import truth",
        "relative import out of the kit": "from .. import scoring",
        "relative import of a forbidden module": "from ..scoring import judge",
        "importlib with a literal": "import importlib\nimportlib.import_module('benchmark.scoring')",
        "importlib with a name it builds": "import importlib\nimportlib.import_module('benchmark.' + 'generator')",
        "dunder import": "__import__('benchmark.generator')",
        "from importlib, aliased": "from importlib import import_module as im\nim('benchmark.scoring')",
        "exec of an import": "exec('import benchmark.scoring')",
        "eval of an import": "eval(\"__import__('benchmark.scoring')\")",
        "star import from the package": "from benchmark import *",
    }
    ALLOWED = {
        "the kit itself": "from benchmark.connector_kit import live",
        "a relative import inside the kit": "from . import kit",
        "a relative import of a kit module": "from .kit import qualify",
        "the standard library": "import ast\nfrom pathlib import Path",
        "a benchmark module that is not forbidden": "from benchmark import connector_kit",
    }

    def test_every_planted_way_of_reaching_the_oracle_is_found(self) -> None:
        for label, source in self.PLANTS.items():
            with self.subTest(label):
                self.assertTrue(forbidden_imports(source), f"the check missed: {label}")

    def test_the_kits_own_imports_are_not_refused(self) -> None:
        for label, source in self.ALLOWED.items():
            with self.subTest(label):
                self.assertEqual(forbidden_imports(source), [], f"the check refused: {label}")


class NoOracle(unittest.TestCase):
    FORBIDDEN_TEXT = ("benchmark-heldout", "heldout", "held_out")

    def _modules(self) -> list[Path]:
        return sorted(p for p in HERE.glob("*.py") if not p.name.startswith("test_") and p.name != "__init__.py")

    def test_no_kit_module_imports_the_oracle_the_scorer_or_the_generator(self) -> None:
        mods = self._modules()
        self.assertTrue(mods)
        for path in mods:
            self.assertEqual(forbidden_imports(path.read_text(encoding="utf-8")), [], f"{path.name} imports the oracle, the scorer or the generator")

    def test_no_kit_module_names_the_held_out_set(self) -> None:
        for path in self._modules():
            text = path.read_text(encoding="utf-8").lower()
            for word in self.FORBIDDEN_TEXT:
                self.assertNotIn(word, text, f"{path.name} names {word}")


if __name__ == "__main__":
    unittest.main()
