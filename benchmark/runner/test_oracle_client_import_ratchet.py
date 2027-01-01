"""A2395 runner decoupling, the part that can be built without opening the oracle path: a ratchet.

The runner still imports the oracle client's transport helpers, client, counters and test data (see status/BEN-runner.md, OPEN).
Until a contract ratifies a neutral package, this test makes the debt only able to shrink:
  * every import of `benchmark.oracle_client` inside `benchmark/runner` must be listed in `oracle_client_imports.json`;
  * every listed import must still exist, so a removed import must also be removed from the list (the list can only get shorter).
The scan finds `import benchmark.oracle_client...`, `from benchmark import oracle_client`, `from benchmark.oracle_client... import`, relative
imports that reach it, `importlib.import_module("...")` and `__import__("...")` with a constant name. It reads no file under the oracle path.
Proves: INV-22, AGENT-05 (the runner's reach into the oracle-named package is bounded and visible)."""
import ast
import json
import pathlib
import unittest

HERE = pathlib.Path(__file__).resolve().parent
REPO = HERE.parents[1]
LISTED = HERE / "oracle_client_imports.json"
NAME = "oracle_client"


def _reaches(name: str) -> bool:
    return name == f"benchmark.{NAME}" or name.startswith(f"benchmark.{NAME}.") or name == NAME or name.startswith(f"{NAME}.")


def imports_of(source: str, module: str = "benchmark.runner.x") -> list[str]:
    """Every oracle-client import in `source`, as `module:name` (or the bare module for `import m`)."""
    found: list[str] = []
    package = module.rsplit(".", 1)[0]
    for node in ast.walk(ast.parse(source)):
        if isinstance(node, ast.Import):
            found += [a.name for a in node.names if _reaches(a.name)]
        elif isinstance(node, ast.ImportFrom):
            base = node.module or ""
            if node.level:
                parts = package.split(".")
                parts = parts[: len(parts) - (node.level - 1)]
                base = ".".join(parts + ([node.module] if node.module else []))
            for a in node.names:
                if _reaches(base):
                    found.append(f"{base}:{a.name}")
                elif base in ("benchmark", "") and a.name == NAME:
                    found.append(f"{base or 'benchmark'}:{NAME}")
        elif isinstance(node, ast.Call):
            fn = node.func
            called = fn.attr if isinstance(fn, ast.Attribute) else fn.id if isinstance(fn, ast.Name) else ""
            if called in ("import_module", "__import__") and node.args and isinstance(node.args[0], ast.Constant) and isinstance(node.args[0].value, str) and _reaches(node.args[0].value):
                found.append(node.args[0].value)
    return sorted(set(found))


def tree_imports() -> dict[str, list[str]]:
    out: dict[str, list[str]] = {}
    for path in sorted((REPO / "benchmark" / "runner").glob("**/*.py")):
        rel = path.relative_to(REPO)
        found = imports_of(path.read_text(), ".".join(rel.with_suffix("").parts))
        if found:
            out[rel.as_posix()] = found
    return out


class TheRatchet(unittest.TestCase):
    def test_every_import_in_the_runner_is_listed_and_every_listed_import_still_exists(self) -> None:
        listed = json.loads(LISTED.read_text())
        actual = tree_imports()
        new = {f: sorted(set(v) - set(listed.get(f, []))) for f, v in actual.items() if set(v) - set(listed.get(f, []))}
        stale = {f: sorted(set(v) - set(actual.get(f, []))) for f, v in listed.items() if set(v) - set(actual.get(f, []))}
        self.assertEqual(new, {}, "a runner file imports the oracle client in a way not listed in oracle_client_imports.json (A2395): do not add to the list; use a neutral package")
        self.assertEqual(stale, {}, "oracle_client_imports.json lists an import the runner no longer has: delete the entry (the list may only shrink)")


class TheScanner(unittest.TestCase):
    def test_it_finds_every_form(self) -> None:
        for source in ("import benchmark.oracle_client.transport", "from benchmark import oracle_client", "from benchmark.oracle_client.transport import HttpError",
                       "from .. import oracle_client", "from ..oracle_client import client", 'import importlib\nimportlib.import_module("benchmark.oracle_client.client")',
                       '__import__("benchmark.oracle_client")', "from benchmark import oracle_client as o"):
            with self.subTest(source=source):
                self.assertTrue(imports_of(source, "benchmark.runner.x"), source)

    def test_it_ignores_legitimate_imports(self) -> None:
        for source in ("import json", "from benchmark.runner import api", "from benchmark import suite", "from benchmark.scorer import x", "import benchmark.runner.transport",
                       'import importlib\nimportlib.import_module("benchmark.runner.api")', "from . import api"):
            with self.subTest(source=source):
                self.assertEqual(imports_of(source, "benchmark.runner.x"), [], source)


if __name__ == "__main__":
    unittest.main()
