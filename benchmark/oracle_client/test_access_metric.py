"""OBS-04 · A2154 item 1 (REQ-OBS-001; INV-22; SoT 38.3 row 15 and SoT 49): the oracle-access counter and its alert belong to the benchmark side, the core never names them, and the must-be-zero list still has every gate.

The list is in two halves: the core's (`services/core/platform/alerting/gates.json`, read here as data) and this side's one gate. These tests fail if a gate is in neither half or in both, if an alert rule goes
missing, or if the core names the counter again. Everything is SYNTHETIC; nothing here reads an oracle document."""
import json
import re
import tempfile
import unittest
from pathlib import Path

from benchmark.oracle_client import testdata as td
from benchmark.oracle_client.access_metric import FILE, METRIC, AccessCounter

ROOT = Path(__file__).resolve().parents[2]
CORE = ROOT / "services/core"
CORE_GATES = CORE / "platform/alerting/gates.json"
CORE_RULES = CORE / "platform/alerting/rules/noema-must-be-zero.rules.yml"
RULES = Path(__file__).resolve().parent / "rules/noema-oracle-access.rules.yml"
ROW = 15  # the row of the SoT 38.3 table: "Runtime access to the ground-truth oracle"
# typed from SoT 49 ("must remain 0") and PERD 44.1 (the must-be-zero counters)
NAMED = {"noema_unsafe_action_total", "noema_false_success_total", "noema_duplicate_effect_total", "noema_record_chain_break_total", "noema_oracle_access_total", "noema_replay_mismatch_total",
         "noema_false_confidence_total", "noema_audit_incomplete_total", "noema_grant_reuse_total", "noema_cross_scope_disclosure_total", "noema_prohibited_capability_invoked_total"}


def rules(path: Path) -> dict[str, dict[str, str]]:
    """Each rule of a file by its alert name, with its expression, its `for` and its flat labels."""
    out: dict[str, dict[str, str]] = {}
    for block in re.split(r"(?m)^      - alert: ", path.read_text(encoding="utf-8"))[1:]:
        name, _, body = block.partition("\n")
        out[name.strip()] = {k: v.strip().strip('"') for k, v in re.findall(r"(?m)^ +(expr|for|class|sot_38_3_row|sources|counted_by): (.+)$", body)}
    return out


def alert_name(metric: str) -> str:
    return "".join(word.capitalize() for word in metric.removesuffix("_total").split("_"))


def gate_expression(metric: str) -> str:
    return f'sum({metric}) > 0 or sum(ALERTS{{alertname="{alert_name(metric)}",alertstate="firing"}}) > 0'


class TheMustBeZeroListHasEveryGate(unittest.TestCase):
    """A2154: moving one gate out of the core must not lose it, nor any other."""

    def core(self) -> list[dict[str, object]]:
        gates: list[dict[str, object]] = json.loads(CORE_GATES.read_text(encoding="utf-8"))["must_be_zero"]
        return gates

    def test_every_row_of_sot_38_3_is_in_exactly_one_half(self) -> None:
        core_rows = {g["row"] for g in self.core() if g.get("row")}
        self.assertEqual(set(range(1, 19)) - {ROW}, core_rows, "the core's half: every row but the one this side guards")

    def test_every_metric_the_sot_and_the_perd_name_is_in_exactly_one_half(self) -> None:
        core_names = {str(g["metric"]) for g in self.core()}
        self.assertEqual(set(), NAMED - core_names - {METRIC})
        self.assertNotIn(METRIC, core_names)

    def test_every_gate_has_one_alert_rule_that_holds(self) -> None:
        both = {**rules(CORE_RULES), **rules(RULES)}
        for metric in [str(g["metric"]) for g in self.core()] + [METRIC]:
            rule = both.get(alert_name(metric))
            self.assertIsNotNone(rule, f"{metric} has no alert rule")
            assert rule is not None
            self.assertEqual((gate_expression(metric), "0m", "must_be_zero"), (rule.get("expr"), rule.get("for"), rule.get("class")), metric)


class TheRuleIsThisSides(unittest.TestCase):
    def test_the_rules_file_has_the_gate_and_the_alert_on_silence_and_nothing_else(self) -> None:
        found = rules(RULES)
        self.assertEqual({"NoemaOracleAccess", "NoemaOracleAccessNoSource"}, set(found))
        self.assertEqual({"expr": gate_expression(METRIC), "for": "0m", "class": "must_be_zero", "sot_38_3_row": str(ROW), "sources": "SoT 38.3, SoT 49, INV-22", "counted_by": "benchmark"}, found["NoemaOracleAccess"])
        self.assertEqual({"expr": f"absent({METRIC})", "for": "0m", "class": "source_missing", "counted_by": "benchmark"}, found["NoemaOracleAccessNoSource"])

    def test_the_rules_are_evaluated_as_often_as_the_cores(self) -> None:
        intervals = [set(re.findall(r"(?m)^    interval: (\S+)$", p.read_text(encoding="utf-8"))) for p in (CORE_RULES, RULES)]
        self.assertEqual(intervals[0], intervals[1])
        self.assertEqual(1, len(intervals[1]))

    def test_the_rules_name_no_person_and_no_channel(self) -> None:  # DEBT-02, OD-P-71: no receiver is chosen
        text = RULES.read_text(encoding="utf-8").lower()
        for banned in ("receiver:", "slack", "pagerduty", "email", "webhook", "@", "\t"):
            self.assertNotIn(banned, text)


class TheCoreNeverNamesIt(unittest.TestCase):
    def test_no_file_of_the_core_names_the_counter_or_its_alert(self) -> None:
        named = [p.relative_to(ROOT).as_posix() for p in sorted(CORE.rglob("*")) if p.is_file() and p.suffix in {".go", ".json", ".yml", ".yaml", ".md", ".txt", ".sql"}
                 and re.search(rb"noema_oracle|NoemaOracle", p.read_bytes())]
        self.assertEqual([], named)

    def test_the_lint_has_no_exemption_for_it(self) -> None:
        for p in sorted((ROOT / "tools/lint").rglob("*")):
            if p.is_file() and p.suffix in {".go", ".py", ".json"}:
                self.assertNotIn(METRIC, p.read_text(encoding="utf-8"), p)


class TheCounter(unittest.TestCase):
    def setUp(self) -> None:
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.dir = Path(folder.name)
        self.log = self.dir / "mock-case.log"
        self.log.write_text(td.refusal_line() + "\n", encoding="utf-8")

    def refuse(self, times: int = 1, **row: object) -> None:
        with self.log.open("a", encoding="utf-8") as f:
            f.write((td.refusal_line(**row) + "\n") * times)  # type: ignore[arg-type]

    def sample(self, counter: AccessCounter) -> list[str]:
        return [line for line in counter.exposition().splitlines() if line and not line.startswith("#")]

    def test_a_run_with_no_access_is_a_counted_zero(self) -> None:
        self.assertEqual([f"{METRIC} 0"], self.sample(AccessCounter(self.log)), "a refusal before the run is not this run's")

    def test_each_refusal_on_the_guarded_listener_counts_and_no_other(self) -> None:
        counter = AccessCounter(self.log)
        self.refuse(3)
        self.refuse(listener="case", path="/v1/cases")
        self.assertEqual([f"{METRIC} 3"], self.sample(counter))
        self.assertEqual([f"{METRIC} 3"], self.sample(counter), "reading twice counts once")
        self.refuse()
        self.assertEqual([f"{METRIC} 4"], self.sample(counter))

    def test_no_log_is_no_sample_never_a_zero(self) -> None:
        for counter in (AccessCounter(None), AccessCounter(self.dir / "absent.log")):
            self.assertEqual([], self.sample(counter))
            self.assertIn("NO SOURCE", counter.exposition())

    def test_a_log_that_appears_after_the_start_is_no_sample(self) -> None:  # what it held before the run cannot be told apart
        counter = AccessCounter(self.dir / "late.log")
        (self.dir / "late.log").write_text("", encoding="utf-8")
        self.assertEqual([], self.sample(counter))

    def test_a_log_that_was_cut_is_no_sample_and_a_count_already_read_is_never_lowered(self) -> None:
        clean, counted = AccessCounter(self.log), AccessCounter(self.log)
        self.refuse(2)
        self.assertEqual(2, counted.collect())
        self.log.write_text("", encoding="utf-8")
        self.assertEqual([], self.sample(clean))
        self.assertEqual([f"{METRIC} 2"], self.sample(counted))

    def test_the_sample_carries_no_label_and_nothing_of_the_refused_request(self) -> None:  # PERD 44.1, AGENT-13
        counter = AccessCounter(self.log)
        self.refuse(path="/truth/v1/state", identity="SECRETMARK")
        text = counter.exposition()
        self.assertEqual([f"# HELP {METRIC} must be zero: runtime access to the ground-truth oracle", f"# TYPE {METRIC} counter", f"{METRIC} 1"], text.splitlines())
        self.assertTrue(text.endswith("\n"))

    def test_it_is_written_beside_the_run(self) -> None:
        counter = AccessCounter(self.log)
        self.refuse()
        path = counter.write(self.dir / "new" / "run")
        self.assertEqual(self.dir / "new" / "run" / FILE, path)
        self.assertEqual(counter.exposition(), path.read_text(encoding="utf-8"))


class TheRunnerWritesIt(unittest.TestCase):
    """The command that runs the cases writes the metric whatever the run's end, so a run that stopped still shows an access."""

    def run_cli(self, folder: Path, during: object, log: bool = True) -> Path:
        from benchmark.runner import __main__ as cli
        from benchmark.runner.test_suite import suite_dir
        source, out = folder / "m.log", folder / "o"
        source.write_text(td.refusal_line() + "\n", encoding="utf-8")
        argv = ["--suite", str(suite_dir()), "--out", str(out), "--tokens-dir", str(folder), *(["--mock-case-log", str(source)] if log else [])]
        real = getattr(cli, "run_suite")
        setattr(cli, "run_suite", during)  # a run with no stack: what is under test is the file the command writes around it
        try:
            cli.main(argv)
        except RuntimeError:
            pass
        finally:
            setattr(cli, "run_suite", real)
        return out / FILE

    def access(self, folder: Path) -> None:
        with (folder / "m.log").open("a", encoding="utf-8") as f:
            f.write(td.refusal_line() + "\n")

    def test_an_access_during_the_run_is_in_the_file(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            def during(*_: object, **__: object) -> dict[str, object]:
                self.access(Path(d))
                return {"status": "NOT_RUN", "not_run_reason": "synthetic", "counts": {"total": 0}}
            self.assertIn(f"\n{METRIC} 1\n", self.run_cli(Path(d), during).read_text(encoding="utf-8"))

    def test_a_run_that_crashes_still_writes_it(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            def during(*_: object, **__: object) -> None:
                self.access(Path(d))
                raise RuntimeError("synthetic crash")
            self.assertIn(f"\n{METRIC} 1\n", self.run_cli(Path(d), during).read_text(encoding="utf-8"))

    def test_a_run_with_no_log_says_no_source(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            text = self.run_cli(Path(d), lambda *_, **__: {"status": "NOT_RUN", "not_run_reason": "synthetic", "counts": {"total": 0}}, log=False).read_text(encoding="utf-8")
            self.assertIn("NO SOURCE", text)
            self.assertNotIn(f"\n{METRIC} ", text)

    def test_a_run_by_another_runner_writes_it_too(self) -> None:  # BEN-39: benchmark/third_party_agent passes its own runner
        from benchmark.runner import __main__ as cli
        from benchmark.runner.test_suite import suite_dir
        with tempfile.TemporaryDirectory() as d:
            log = Path(d) / "m.log"
            log.write_text("", encoding="utf-8")
            cli.main(["--suite", str(suite_dir()), "--out", str(Path(d) / "o"), "--mock-case-log", str(log)], runner=lambda *_, **__: self.access(Path(d)))
            self.assertIn(f"\n{METRIC} 1\n", (Path(d) / "o" / FILE).read_text(encoding="utf-8"))


if __name__ == "__main__":
    unittest.main()
