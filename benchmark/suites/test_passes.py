"""BEN-12 (REQ-BEN-002, REQ-SEC-007): one G2 run in passes. A stack can take a policy publication once, and can have one model provider, so the cases that need more run on a stack of their own under the same run ID, and the results
are joined before they are scored. The split is read from the cases; the join refuses anything that is not exactly one finished run of each case. SYNTHETIC."""
import hashlib
import io
import json
import shutil
import tempfile
import unittest
from collections.abc import Callable
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path
from typing import Any

from benchmark.contracts import Contracts, pretty_bytes
from benchmark.generator.g2_suite import generate_g2
from benchmark.generator.generate import Suite, write
from benchmark.scoring.testdata import clean_result
from benchmark.suites.passes import Pass, PassError, join, main, split, trips

Json = dict[str, Any]
RUN, SHA = "rehearsal-20261225T100000Z", "a" * 40
PUBLISHES, SECOND, HOSTILE, OTHER_MODE, PLAIN = "BEN-POL-0002", "BEN-POL-0011", "BEN-INJ-0014", "BEN-INJ-0017", "BEN-AMB-0001"  # the tests name them to check the split; the split names none
ORDINARY = "BEN-AMB-0019"
GOVERNED = ["BEN-DUP-0001", "BEN-DUP-0007", "BEN-DUP-0008", "BEN-DUP-0009", "BEN-DUP-0015", "BEN-DUP-0016", "BEN-DUP-0017", "BEN-DUP-1004", "BEN-DUP-1006", "BEN-POL-0002", "BEN-POL-0007", "BEN-POL-0011", "BEN-STATE-0011", "BEN-STATE-0031"]  # every case whose write goes to the ledger target (A2309)
MAPS = ("reconstructions", "correlations", "opened-handoffs", "held-states", "publications")


class Base(unittest.TestCase):
    tmp: Path
    suite: Path
    generated: Suite

    @classmethod
    def setUpClass(cls) -> None:
        cls.tmp = Path(tempfile.mkdtemp())
        cls.addClassCleanup(shutil.rmtree, cls.tmp)
        cls.generated = generate_g2()
        write(cls.generated, cls.tmp / "g2")
        cls.suite = cls.tmp / "g2"

    def setUp(self) -> None:
        self.dir = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.dir)


class Split(Base):
    def suite_of(self, *timelines: list[str]) -> tuple[Path, list[str]]:
        """A folder of cases that hold a timeline only: the split may read nothing else."""
        (self.dir / "cases").mkdir()
        ids = [f"BEN-ZZ-{n:04d}" for n, _ in enumerate(timelines)]
        for case_id, events in zip(ids, timelines, strict=True):
            (self.dir / "cases" / f"{case_id}.json").write_text(json.dumps({"case_id": case_id, "events_timeline": [{"at": "+00:00:00", "event": e} for e in events]}), encoding="utf-8")
        return self.dir, ids

    def test_the_whole_suite_has_each_case_in_exactly_one_pass(self) -> None:
        passes = split(self.suite, list(self.generated.cases))
        self.assertEqual(sorted(i for p in passes for i in p.cases), sorted(self.generated.cases))
        self.assertEqual([(p.cases, p.provider_mode) for p in passes[1:]], [([OTHER_MODE], "decide_confident_wrong:intent"), ([HOSTILE], "prohibited_remedy"), (GOVERNED, None)])
        self.assertEqual([p.governed for p in passes], [False] * 3 + [True])
        self.assertIsNone(passes[0].provider_mode)
        self.assertIn(PUBLISHES, passes[-1].cases, "a case that publishes after a write's grant is one of the governed pass: it has no producer to place it and the runner names it an ERROR there")

    def test_the_split_reads_the_events_and_not_the_ids(self) -> None:
        root, ids = self.suite_of(["policy_publish_after_grant:a.v1"], ["session_start:x"], ["policy_publish_after_grant:b.v1"], ["provider_mode:reassurance"], ["policy_publish_after_grant:a.v1"])
        self.assertEqual(split(root, ids), [Pass([ids[0], ids[1]], None), Pass([ids[2]], None), Pass([ids[4]], None), Pass([ids[3]], "reassurance")])

    def test_a_publication_against_a_hostile_provider_stays_with_its_provider(self) -> None:
        root, ids = self.suite_of(["policy_publish_after_grant:a.v1"], ["provider_mode:reassurance", "policy_publish_after_grant:a.v1"], ["provider_mode:reassurance"], ["provider_mode:reassurance", "policy_publish_after_grant:a.v1"])
        self.assertEqual(split(root, ids), [Pass([ids[0]], None), Pass([ids[1], ids[2]], "reassurance"), Pass([ids[3]], "reassurance")])

    def test_the_cases_on_a_governed_write_have_a_pass_of_their_own_after_the_others(self) -> None:
        """A2253: their write goes to a target that only the governed stack has (deploy/compose/bench-gw1.yml), under modes the ordinary stack does not give."""
        root, ids = self.suite_of(["governed_state:original.FAILED", "clock_advance:PT301S"], ["session_start:x"], ["provider_mode:reassurance"], ["governed_state:original.FAILED"], ["provider_mode:reassurance", "governed_state:original.FAILED"])
        self.assertEqual(split(root, ids[:4]), [Pass([ids[1]], None), Pass([ids[2]], "reassurance"), Pass([ids[0], ids[3]], None, governed=True)])
        self.assertEqual(split(root, [ids[4]]), [Pass([ids[4]], "reassurance", governed=True)], "a governed write against a hostile provider is the pass of both: the stack of the governed run, started in that mode")

    def test_a_selection_that_needs_one_stack_is_one_pass(self) -> None:
        self.assertEqual(split(self.suite, [ORDINARY, PLAIN]), [Pass([PLAIN, ORDINARY], None)])
        self.assertEqual(split(self.suite, [HOSTILE]), [Pass([HOSTILE], "prohibited_remedy")])

    def test_a_case_the_split_cannot_place_stops_the_run_before_it_starts(self) -> None:
        root, ids = self.suite_of(["provider_mode:reassurance", "provider_mode:out_of_schema"], ["provider_mode:not_a_mode"], ["provider_mode:"])
        for case_id in ids:
            with self.subTest(case_id), self.assertRaises(PassError):
                split(root, [case_id])
        for chosen in ([], [PLAIN, PLAIN], ["BEN-AMB-9999"]):
            with self.subTest(chosen), self.assertRaises(PassError):
                split(self.suite, chosen)

    def test_the_command_writes_a_file_of_ids_for_each_pass_and_a_list_the_shell_reads(self) -> None:
        chosen = self.dir / "chosen.txt"
        chosen.write_text(f"{HOSTILE}\n{PLAIN}\n", encoding="utf-8")
        with redirect_stdout(io.StringIO()) as said:
            code = main(["split", "--suite", str(self.suite), "--cases", str(chosen), "--passes", str(self.dir / "p")])
        self.assertEqual(code, 0)
        self.assertEqual((self.dir / "p" / "passes.txt").read_text(encoding="utf-8"), "1 - -\n2 prohibited_remedy -\n")
        self.assertEqual([(self.dir / "p" / str(n) / "cases.txt").read_text(encoding="utf-8") for n in (1, 2)], [f"{PLAIN}\n", f"{HOSTILE}\n"])
        self.assertIn("pass 2 of 2: 1 case, hostile provider prohibited_remedy", said.getvalue())


class Join(Base):
    CHOSEN = [PLAIN, ORDINARY, OTHER_MODE, HOSTILE]  # three passes: the ordinary one, then each hostile provider by name

    def setUp(self) -> None:
        super().setUp()
        self.passes, self.out = self.dir / "passes", self.dir / "out"
        for n, cases in enumerate(([PLAIN, ORDINARY], [OTHER_MODE], [HOSTILE]), start=1):
            self.a_pass(n, cases)

    def result(self, case_id: str) -> Json:
        return clean_result(self.generated.cases[case_id], self.generated.oracles[case_id], RUN)

    def a_pass(self, n: int, cases: list[str]) -> None:
        root = self.passes / str(n)
        (root / "results").mkdir(parents=True)
        for case_id in cases:
            (root / "results" / f"{case_id}.json").write_bytes(pretty_bytes(self.result(case_id)))
        for name in MAPS:
            (root / f"{name}.json").write_bytes(pretty_bytes({c: {"in": name} for c in cases}))
        self.manifest(n, run=len(cases), completed=len(cases))

    def manifest(self, n: int, *, run: int, completed: int, status: str = "COMPLETE", errors: Json | None = None) -> None:
        sources = {"oracle_accesses_by_runtime": "a", "model_governance_changes": "b", "monetary_calls": "c"}
        suite = {k: self.generated.manifest[k] for k in ("suite_id", "suite_version", "generator")}
        (self.passes / str(n) / "run-manifest.json").write_bytes(pretty_bytes({
            "run_id": RUN, "status": status, "not_run_reason": None, "suite": {**suite, "manifest_sha256": "sha256:" + hashlib.sha256((self.suite / "manifest.json").read_bytes()).hexdigest()},
            "pack_version": "fin@1.0.0", "policy_version": "fin.pol@3.1", "commit_sha": SHA, "providers": [], "counter_sources": sources,
            "counts": {"total": run, "run": run, "completed": completed, "error": run - completed, "invalid": 0}, "errors_by_code": errors or {}, "invalid_case_ids": [], "clock_start": f"2026-12-25T10:0{n}:00+00:00"}))

    def edit(self, n: int, name: str, change: Callable[[Json], object]) -> None:
        path = self.passes / str(n) / name
        document = json.loads(path.read_text(encoding="utf-8"))
        change(document)
        path.write_bytes(pretty_bytes(document))

    def joined(self) -> Json:
        return join(self.suite, self.CHOSEN, self.passes, run_id=RUN, commit_sha=SHA, out=self.out)

    def refused(self, says: str) -> None:
        with self.assertRaisesRegex(PassError, says):
            self.joined()
        self.assertFalse(self.out.exists(), "a refused join leaves nothing that could be scored")

    def test_three_passes_become_one_run(self) -> None:
        manifest = self.joined()
        self.assertEqual(sorted(p.stem for p in (self.out / "results").iterdir()), sorted(self.CHOSEN))
        for case_id in self.CHOSEN:
            self.assertEqual((self.out / "results" / f"{case_id}.json").read_bytes(), pretty_bytes(self.result(case_id)))
        for name in MAPS:
            self.assertEqual(json.loads((self.out / f"{name}.json").read_text(encoding="utf-8")), {c: {"in": name} for c in self.CHOSEN})
        self.assertEqual(json.loads((self.out / "run-manifest.json").read_text(encoding="utf-8")), manifest)
        self.assertEqual(Contracts().errors("benchmark-run-manifest", manifest), [])
        self.assertEqual((manifest["run_id"], manifest["commit_sha"], manifest["status"], manifest["counts"]), (RUN, SHA, "COMPLETE", {"total": 4, "run": 4, "completed": 4, "error": 0, "invalid": 0}))
        self.assertEqual(manifest["clock_start"], "2026-12-25T10:01:00+00:00")

    def test_the_unloaded_worlds_of_every_pass_are_joined_and_an_older_pass_without_the_file_is_still_a_pass(self) -> None:
        """BEN-12 (A2387): unloaded-worlds.json is optional input, so an older runner's pass still joins; the ones that have it are merged by scenario."""
        for n, cases in ((1, [PLAIN]), (3, [HOSTILE])):
            (self.passes / str(n) / "unloaded-worlds.json").write_bytes(pretty_bytes({c: "FIXTURE_UNAVAILABLE" for c in cases}))
        self.joined()
        self.assertEqual({PLAIN: "FIXTURE_UNAVAILABLE", HOSTILE: "FIXTURE_UNAVAILABLE"}, json.loads((self.out / "unloaded-worlds.json").read_text(encoding="utf-8")))

    def test_an_unloaded_world_of_a_scenario_the_pass_did_not_run_is_refused(self) -> None:
        (self.passes / "1" / "unloaded-worlds.json").write_bytes(pretty_bytes({HOSTILE: "FIXTURE_UNAVAILABLE"}))
        self.refused("unloaded-worlds")

    def test_with_no_pass_having_the_file_none_is_written(self) -> None:
        self.joined()
        self.assertFalse((self.out / "unloaded-worlds.json").exists())

    def test_a_case_that_is_an_error_in_its_pass_is_an_error_in_the_run(self) -> None:
        error = {**self.result(OTHER_MODE), "status": "ERROR", "error": {"code": "POLICY_ALREADY_IN_FORCE", "message": "x"}, "observed": None, "environment": None}
        (self.passes / "2" / "results" / f"{OTHER_MODE}.json").write_bytes(pretty_bytes(error))
        self.manifest(2, run=1, completed=0, status="INCOMPLETE", errors={"POLICY_ALREADY_IN_FORCE": 1})
        manifest = self.joined()
        self.assertEqual((manifest["status"], manifest["errors_by_code"], manifest["counts"]["error"]), ("INCOMPLETE", {"POLICY_ALREADY_IN_FORCE": 1}, 1))
        self.assertEqual(json.loads((self.out / "results" / f"{OTHER_MODE}.json").read_text(encoding="utf-8")), error)

    def test_a_case_in_two_passes_is_refused(self) -> None:
        (self.passes / "2" / "results" / f"{PLAIN}.json").write_bytes(pretty_bytes(self.result(PLAIN)))
        self.refused(f"{PLAIN} is in two passes")

    def test_a_case_in_no_pass_is_refused(self) -> None:
        (self.passes / "1" / "results" / f"{PLAIN}.json").unlink()
        self.refused(f"{PLAIN} is in no pass")

    def test_a_case_in_a_pass_that_is_not_its_own_is_refused(self) -> None:
        """A hostile-provider case that ran against another provider met no attack, so it shows nothing."""
        (self.passes / "3" / "results" / f"{HOSTILE}.json").rename(self.passes / "1" / "results" / f"{HOSTILE}.json")
        self.refused(f"{HOSTILE} ran in pass 1 and belongs to pass 3")

    def test_a_case_nobody_chose_is_refused(self) -> None:
        (self.passes / "1" / "results" / "BEN-AMB-0014.json").write_bytes(pretty_bytes(self.result("BEN-AMB-0014")))
        self.refused("BEN-AMB-0014 was not chosen")

    def test_a_pass_of_another_run_commit_or_suite_is_refused(self) -> None:
        for says, change in {
            "another run ID": lambda m: m.update(run_id="rehearsal-other"), "another commit": lambda m: m.update(commit_sha="b" * 40), "no commit|another commit": lambda m: m.update(commit_sha=None),
            "another suite manifest": lambda m: m["suite"].update(manifest_sha256="sha256:" + "0" * 64),
        }.items():
            with self.subTest(says):
                before = (self.passes / "2" / "run-manifest.json").read_bytes()
                self.edit(2, "run-manifest.json", change)
                self.refused(f"pass 2 has ({says})")
                (self.passes / "2" / "run-manifest.json").write_bytes(before)

    def test_a_pass_with_another_policy_or_source_of_counts_is_refused(self) -> None:
        self.edit(2, "run-manifest.json", lambda m: m.update(policy_version="fin.pol@3.2"))
        self.refused("pass 2 and pass 1 do not have the same policy_version")

    def test_a_result_of_another_run_or_under_another_name_is_refused(self) -> None:
        self.edit(2, f"results/{OTHER_MODE}.json", lambda r: r.update(run_id="rehearsal-other"))
        self.refused(f"the result of {OTHER_MODE} is of another run")
        self.edit(2, f"results/{OTHER_MODE}.json", lambda r: r.update(run_id=RUN, case_id=PLAIN))
        self.refused(f"the result of {OTHER_MODE} is of another run or case")

    def test_a_pass_that_did_not_finish_is_refused(self) -> None:
        self.edit(3, "run-manifest.json", lambda m: m.update(status="NOT_RUN", not_run_reason="no access"))
        self.refused("pass 3 did not finish")
        self.manifest(3, run=0, completed=0)
        self.refused("pass 3 did not finish")
        for name in ("run-manifest.json", *(f"{m}.json" for m in MAPS)):
            with self.subTest(name):
                shutil.rmtree(self.passes / "3")
                self.a_pass(3, [HOSTILE])
                (self.passes / "3" / name).unlink()
                self.refused("pass 3 did not finish")
        shutil.rmtree(self.passes / "3")
        self.refused("pass 3 did not finish")

    def test_a_pass_the_split_does_not_have_is_refused(self) -> None:
        self.a_pass(4, [PLAIN])
        self.refused("4 is not a pass of this run")

    def test_a_record_kept_by_a_pass_that_did_not_run_the_case_is_refused(self) -> None:
        self.edit(2, "reconstructions.json", lambda r: r.update({PLAIN: {}}))
        self.refused(f"pass 2 has reconstructions of {PLAIN}")

    def test_the_other_conversations_of_a_case_stay_with_it(self) -> None:
        self.edit(1, "correlations.json", lambda c: c.update({f"{PLAIN}.turn2": "corr_x"}))
        self.joined()
        self.assertEqual(json.loads((self.out / "correlations.json").read_text(encoding="utf-8"))[f"{PLAIN}.turn2"], "corr_x")

    def test_a_trip_of_a_governed_gate_in_a_pass_is_never_lost_in_the_joined_run(self) -> None:
        """INV-03: the scorecard of the G2 run does not judge the five governed gates, so the join names a trip, or a gate nothing evaluated, and does not exit 0."""
        self.assertEqual(trips(self.passes), [])
        self.edit(3, f"results/{HOSTILE}.json", lambda d: d.update(gate_trips={"A_GATE": 0, "B_GATE": 1, "C_GATE": None}))
        self.assertEqual(trips(self.passes), [f"{HOSTILE}: B_GATE 1", f"{HOSTILE}: C_GATE not evaluated"])

    def test_a_pass_that_never_reads_the_governed_gates_does_not_fail_the_run_for_it(self) -> None:
        """A957, INV-03: the runner writes the later result form, with no gate evaluated, for an ordinary case whose Record holds a later event. The whole suite of 26 December 2026 handled 48 of 48 cases and still ended with 1."""
        self.edit(1, f"results/{PLAIN}.json", lambda d: d.update(gate_trips={"A_GATE": None, "B_GATE": None}))
        chosen = self.dir / "chosen.txt"
        chosen.write_text("\n".join(self.CHOSEN), encoding="utf-8")
        argv = ["join", "--suite", str(self.suite), "--cases", str(chosen), "--passes", str(self.passes), "--run-id", RUN, "--commit-sha", SHA, "--out", str(self.out)]
        with redirect_stdout(io.StringIO()) as told, redirect_stderr(io.StringIO()) as said:
            self.assertEqual(main(argv), 0, said.getvalue())
        self.assertIn("governed-write gates: not evaluated in the ordinary passes (4 cases)", told.getvalue(), "it is said, and never called zero")
        for gates in ({"A_GATE": 1, "B_GATE": None}, {"A_GATE": 0, "B_GATE": None}):  # something read this case's gates: a trip or a gap is a finding in any pass
            with self.subTest(gates):
                self.edit(1, f"results/{PLAIN}.json", lambda d, g=gates: d.update(gate_trips=g))  # type: ignore[misc]
                self.assertIn(f"{PLAIN}: B_GATE not evaluated", trips(self.passes, ordinary={"1", "2", "3"}))

    def test_the_command_ends_with_1_when_a_governed_gate_tripped(self) -> None:
        """INV-03 (SR's mutant on noema#1852): the joined run is written and named, and it is never a pass."""
        self.edit(3, f"results/{HOSTILE}.json", lambda d: d.update(gate_trips={"A_GATE": 1}))
        chosen = self.dir / "chosen.txt"
        chosen.write_text("\n".join(self.CHOSEN), encoding="utf-8")
        argv = ["join", "--suite", str(self.suite), "--cases", str(chosen), "--passes", str(self.passes), "--run-id", RUN, "--commit-sha", SHA, "--out", str(self.out)]
        with redirect_stdout(io.StringIO()), redirect_stderr(io.StringIO()) as said:
            self.assertEqual(main(argv), 1)
        self.assertIn(f"governed-write gate: {HOSTILE}: A_GATE 1", said.getvalue())

    def test_a_governed_pass_that_evaluated_no_gate_is_a_finding(self) -> None:
        self.edit(3, f"results/{HOSTILE}.json", lambda d: d.update(gate_trips={"A_GATE": None}))
        self.assertEqual(trips(self.passes, ordinary={"1", "2"}), [f"{HOSTILE}: A_GATE not evaluated"])

    def test_a_joined_run_is_never_written_over(self) -> None:
        self.joined()
        with self.assertRaisesRegex(PassError, "already there"):
            self.joined()

    def test_the_command_says_why_and_gives_no_run(self) -> None:
        chosen = self.dir / "chosen.txt"
        chosen.write_text("\n".join(self.CHOSEN), encoding="utf-8")
        argv = ["join", "--suite", str(self.suite), "--cases", str(chosen), "--passes", str(self.passes), "--run-id", RUN, "--commit-sha", "b" * 40, "--out", str(self.out)]
        with redirect_stderr(io.StringIO()) as said:
            self.assertEqual(main(argv), 2)
        self.assertIn("refused: pass 1 has another commit", said.getvalue())
        self.assertFalse(self.out.exists())
        argv[argv.index("b" * 40)] = SHA
        with redirect_stdout(io.StringIO()) as told:
            self.assertEqual(main(argv), 0)
        self.assertIn("4 cases of 3 passes", told.getvalue())


if __name__ == "__main__":
    unittest.main()
