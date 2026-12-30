"""The canary build (A2331; ruling of 27 Dec 2026, item 9): a TEST-ONLY build made in CI, with its protections switched off.

The build is a COPY of the source tree in a directory outside the repository, with throwaway text patches applied (`canary_patches.json`, reviewed data). Production source is never edited in git, and the
build is refused for any profile but the test one. Each patch turns one protection off; `verify` runs the protection's own test on the copy and requires it to go RED (and green on the unpatched tree), so a protection
that is not really switched off, or a patch that no longer applies, is seen. SYNTHETIC (AGENT-25). Reads no oracle or held-out material (INV-22)."""
import json
import shutil
from collections.abc import Callable
from dataclasses import dataclass
from pathlib import Path

from benchmark.hidden.seeds import Refused

PROFILE = "test"
MARKER = ".canary-build"
PATCHES = Path(__file__).with_name("canary_patches.json")
VERIFY_CHECKS = 1000  # property checks per protection test in a verify run: INV-09's test stayed green with its fault planted in 7 of 40 runs at 100, so 100 would answer DID_NOT_TRIP by chance (A2323)
NOT_A_PROTECTION_OF_THE_BUILD = ("ORACLE_ACCESS",)  # the oracle is unreachable by construction (INV-22); no build switch exists or may exist for it


@dataclass(frozen=True)
class Patch:
    id: str
    inv: str
    gates: tuple[str, ...]
    file: str
    find: str
    replace: str
    test: str


def load_patches(path: Path = PATCHES) -> list[Patch]:
    doc = json.loads(path.read_text(encoding="utf-8"))
    return [Patch(p["id"], p["inv"], tuple(p["gates"]), p["file"], p["find"], p["replace"], p["test"]) for p in doc["patches"]]


def _inside(path: Path, root: Path) -> bool:
    return path.resolve() == root.resolve() or root.resolve() in path.resolve().parents


def build(src: Path, dest: Path, profile: str, patches: list[Patch], repo_root: Path) -> list[str]:
    """Copy `src` to `dest` and switch the protections off there. Every refusal happens before anything is written."""
    if profile != PROFILE:
        raise Refused("PROFILE")
    if _inside(dest, repo_root):
        raise Refused("DEST_IN_REPO")
    if dest.exists() and any(dest.iterdir()):
        raise Refused("DEST_NOT_EMPTY")
    texts: dict[str, str] = {}
    for p in patches:
        text = texts.get(p.file)
        if text is None:
            target = src / p.file
            if not target.is_file():
                raise Refused("PATCH_NOT_EXACTLY_ONCE")
            text = target.read_text(encoding="utf-8")
        if text.count(p.find) != 1:
            raise Refused("PATCH_NOT_EXACTLY_ONCE")
        texts[p.file] = text.replace(p.find, p.replace, 1)
    dest.mkdir(parents=True, exist_ok=True)
    shutil.copytree(src, dest, dirs_exist_ok=True, ignore=shutil.ignore_patterns(".git", "node_modules", "__pycache__"))
    for name, text in texts.items():
        (dest / name).write_text(text, encoding="utf-8")
    (dest / MARKER).write_text("test-only build; protections off; never a release\n", encoding="utf-8")
    return [p.id for p in patches]


Runner = Callable[[Path, str, str], tuple[int, str]]  # (root, package directory, test name) -> (exit code, output)


def verify(dest: Path, patches: list[Patch], run: Runner, unpatched: Path) -> dict[str, str]:
    """For each patch: the protection's own test is green on the unpatched tree and RED on the canary. A test not in the tree is NOT_EVALUATED, never a pass."""
    rows: dict[str, str] = {}
    for p in patches:
        test_file, name = p.test.split("::")
        if not (dest / test_file).is_file() or not (unpatched / test_file).is_file():
            rows[p.id] = "NOT_EVALUATED"
            continue
        pkg = str(Path(test_file).parent)
        rc, out = run(unpatched, pkg, name)
        if NO_TESTS in out:
            rows[p.id] = "NO_TEST"  # the name matched no function: `go test -run` passes with a warning, which would read as SURVIVED on the canary (A2323)
            continue
        if rc != 0 or f"--- FAIL: {name}" in out:
            rows[p.id] = "UNMUTATED_NOT_GREEN"
            continue
        rc, out = run(dest, pkg, name)
        if NO_TESTS in out:
            rows[p.id] = "NO_TEST"
        elif rc == 0:
            rows[p.id] = "SURVIVED"
        elif f"--- FAIL: {name}" not in out:
            rows[p.id] = "NO_RED"
        else:
            rows[p.id] = "RED"
    return rows


NO_TESTS = "no tests to run"  # the words `go test` prints, with exit code 0, when -run matched no test function
SEED_VARIABLES = ("NOEMA_HIDDEN_SEED", "G3_HIDDEN_SEED")


def child_env(environ: dict[str, str]) -> dict[str, str]:
    """The environment of a process the canary starts: the Founder's seed is never in it (INV-22, AGENT-13)."""
    return {k: v for k, v in environ.items() if k not in SEED_VARIABLES}


def run_child(argv: list[str], cwd: Path) -> tuple[int, str]:
    import os
    import subprocess
    p = subprocess.run(argv, cwd=cwd, capture_output=True, text=True, env=child_env(dict(os.environ)), check=False)
    return p.returncode, p.stdout + p.stderr


def go_test_command(pkg: str, name: str) -> list[str]:
    """The command that runs one protection's own test from `services/core` (`pkg` is relative to the repository root)."""
    return ["go", "test", "-count=1", "-timeout", "20m", "./" + str(Path(pkg).relative_to("services/core")), "-run", f"^{name}$", "-v", f"-rapid.checks={VERIFY_CHECKS}", "-rapid.nofailfile"]


def summary(rows: dict[str, str]) -> str:
    """How many of the protections were evaluated at all: TRIPS over three of twenty-seven is a smaller claim than TRIPS over twenty-seven, and the line says which."""
    return f"CANARY_EVALUATED {evaluated(rows)} OF {len(rows)}"


def evaluated(rows: dict[str, str]) -> int:
    return sum(1 for v in rows.values() if v != "NOT_EVALUATED")


def trips(rows: dict[str, str]) -> bool:
    """The canary build is switched off for real only if every evaluated patch went RED and at least one was evaluated."""
    states = [v for v in rows.values() if v != "NOT_EVALUATED"]
    return bool(states) and all(v == "RED" for v in states)


def verdict(rows: dict[str, str]) -> str:
    """TRIPS, DID_NOT_TRIP or NOT_EVALUATED. DID_NOT_TRIP is the plant's own red: protections were meant to be off and a test stayed green. A row that never ran, a build error or a test that is red without the fault
    means the check could not tell, and that is NOT_EVALUATED, never DID_NOT_TRIP (A2323: a setup failure is not the plant's red)."""
    if evaluated(rows) == 0 or any(v in ("NO_RED", "NO_TEST", "UNMUTATED_NOT_GREEN") for v in rows.values()):
        return "NOT_EVALUATED"
    return "TRIPS" if trips(rows) else "DID_NOT_TRIP"
