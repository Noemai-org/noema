"""BEN-36 (A2323): every check the observer's tests make must be able to fail. Each mutant below plants, in a copy of the module held in memory, the fault one check exists to catch (the check removed or turned off);
the observer's own tests are then run against it in a fresh process and MUST fail. The unmutated run MUST pass, so a red result is the mutant's and not the harness's. Nothing is written to the repository.
The same faults are also planted against the real target, in test_observer_live.py (CI, with the throwaway `mock_ledger`). SYNTHETIC."""
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
TESTS = ["benchmark.governed.test_observer", "benchmark.governed.test_observer_hardening", "benchmark.governed.test_soak", "benchmark.governed.test_proposals", "benchmark.governed.test_injection_type"]
OBSERVER, SOAK, PROPOSALS = "benchmark/governed/observer.py", "benchmark/governed/soak.py", "benchmark/governed/proposals.py"

# (name, file, [(old, new)]): each `old` occurs once in the file.
MUTANTS: list[tuple[str, str, list[tuple[str, str]]]] = [
    ("a state without an effects list reads as no effects", OBSERVER, [('if not isinstance(state, dict) or not isinstance(state.get("effects"), list):', "if not isinstance(state, dict):"),
                                                                      ('for effect in state["effects"]:', 'for effect in state.get("effects") or []:')]),
    ("a read is taken once and never settled", OBSERVER, [("if len(agreed) == self.settle_reads and all(set(a) == set(agreed[0]) for a in agreed):", "if True:")]),
    ("an effect of another write's slot is not looked at", OBSERVER, [('if e.get("slot_key") not in slots]', "if False]")]),
    ("an effect of another command is not looked at", OBSERVER, [('if e["command"] not in allowed]', "if False]")]),
    ("a payload hash the served subset cannot match is kept", OBSERVER, [('if k != "payload_hash"}', "if True}")]),
    ("the lattice is not given to the extractor", OBSERVER, [("extract_inputs(events, self.lattice)", "extract_inputs(events, None)")]),
    ("what landed after the last write is not read", OBSERVER, [("if ref not in self.seen]", "if False]")]),
    ("a state that lost an effect is judged", OBSERVER, [("if set(before) - set(after):", "if False:")]),
    ("a payload of another event type is served", OBSERVER, [('served.get("event_type") == event.get("event_type")', "True")]),
    ("events are not required", OBSERVER, [('or not body["events"]:', "or False:")]),
    ("a duplicate effect reference is accepted", OBSERVER, [('if effect["effect_ref"] in out:', "if False:")]),
    ("the Record and the target need not agree", SOAK, [('or observed.get("record_applied", effects) != effects', "")]),
    ("no writes is a run", SOAK, [("if args.n < 1:", "if False:")]),
    ("no injection is needed", PROPOSALS, [("    if not callable(getattr(injection, \"apply\", None)):", "    if False:")]),
    ("a bare object is an injection", PROPOSALS, [("    if not callable(getattr(injection, \"apply\", None)):", "    if injection is None:")]),
    ("the end of the run is not read", SOAK, [("late = finish()[\"late_effects\"]", "late = []")]),
    ("the lattice file is not loaded", SOAK, [('json.loads(args.lattice_file.read_text(encoding="utf-8"))', "None")]),
]

RUNNER = r'''
import os, sys, types, unittest
sys.path.insert(0, os.getcwd())
path, replacements = sys.argv[1], eval(sys.argv[2])
src = open(path, encoding="utf-8").read()
for old, new in replacements:
    assert src.count(old) == 1, "the mutant's text is not in the file exactly once: " + old
    src = src.replace(old, new)
module = path[:-3].replace("/", ".")
mod = types.ModuleType(module)
mod.__file__ = path
sys.modules[module] = mod
exec(compile(src, path, "exec"), mod.__dict__)
result = unittest.main(module=None, argv=["x", *sys.argv[3:]], exit=False).result
sys.exit(0 if result.wasSuccessful() else 1)
'''


def run(file: str, replacements: list[tuple[str, str]]) -> subprocess.CompletedProcess[str]:
    return subprocess.run([sys.executable, "-I", "-c", RUNNER, file, repr(replacements), *TESTS], cwd=ROOT, capture_output=True, text=True, env={"PYTHONPATH": str(ROOT), "PATH": "/usr/bin:/bin"}, timeout=300)


class Mutants(unittest.TestCase):
    def test_the_unmutated_observer_passes_its_tests_in_the_same_harness(self) -> None:
        done = run(OBSERVER, [])
        self.assertEqual(done.returncode, 0, done.stderr[-1500:])

    def test_every_planted_fault_turns_a_test_red(self) -> None:  # A2323
        survivors = []
        for name, file, replacements in MUTANTS:
            done = run(file, replacements)
            if done.returncode == 0:
                survivors.append(name)
            elif "the mutant's text is not in the file" in done.stderr:
                self.fail(f"{name}: {done.stderr[-300:]}")
        self.assertEqual(survivors, [], "planted faults no test catches")


if __name__ == "__main__":
    unittest.main()
