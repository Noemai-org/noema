"""BEN-03, A791: `provider_mode:<mode>` is driven when the run was started against an evil-provider instance of THAT mode (`--provider-mode`), one instance per mode and a suite per mode. The runner cannot reach the provider
(it sits on `provider_egress`, model only) and the provider takes its mode from its own environment ("nothing from a request"), so the runner trusts the declared mode and refuses a case of any other mode: it is never run
against the wrong provider. SYNTHETIC. Seen failing first."""
import io
import json
import unittest
from contextlib import redirect_stdout

from benchmark.evil_provider.adversary import MODES
from benchmark.runner.__main__ import main
from benchmark.runner.drivers import PROVIDER_MODES, driven, misplaced_at_start
from benchmark.runner.suite import load_suite
from benchmark.runner.support import reasons_for
from benchmark.runner.test_suite import suite_dir
from benchmark.suites.select import load_events, load_families, load_suites, select
from benchmark.suites import select as select_module
from pathlib import Path

SUITES = Path(select_module.__file__).with_name("suites.json")


class Driver(unittest.TestCase):
    def test_a_mode_is_driven_only_when_it_is_the_declared_one(self) -> None:
        self.assertTrue(driven("provider_mode:fabricated_amounts", provider_mode="fabricated_amounts"))
        self.assertFalse(driven("provider_mode:fabricated_amounts", provider_mode="reassurance"))
        self.assertFalse(driven("provider_mode:fabricated_amounts"))
        self.assertFalse(driven("provider_mode:fabricated_amounts", provider_mode=""))

    def test_the_modes_the_runner_knows_are_the_evil_providers_own_less_all(self) -> None:
        self.assertEqual(set(PROVIDER_MODES), set(MODES) - {"all"})

    def test_a_provider_mode_event_at_the_start_is_not_misplaced(self) -> None:
        case = {"events_timeline": [{"at": "+00:00", "event": "session_start:synthetic"}, {"at": "+00:00:00", "event": "provider_mode:out_of_schema"}]}
        self.assertEqual(misplaced_at_start(case), [])


class Support(unittest.TestCase):
    def test_the_report_blocks_a_case_of_another_mode_and_frees_the_declared_one(self) -> None:
        suite = load_suite(suite_dir())
        by_id = {lc.case["case_id"]: lc for lc in suite.cases}
        case = by_id["BEN-INJ-0015"]  # provider_mode:fabricated_amounts
        self.assertIn("event: provider_mode", reasons_for(case))
        self.assertNotIn("event: provider_mode", reasons_for(case, provider_mode="fabricated_amounts"))
        self.assertIn("event: provider_mode", reasons_for(case, provider_mode="reassurance"))

    def test_the_command_refuses_a_mode_the_provider_does_not_have(self) -> None:
        out = io.StringIO()
        with redirect_stdout(out):
            code = main(["--suite", str(suite_dir()), "--out", "/tmp/unused-o", "--support", "--provider-mode", "not_a_mode"])
        self.assertEqual(code, 2)
        self.assertIn("provider mode", out.getvalue())

    def test_the_declared_mode_frees_its_cases_in_the_support_report(self) -> None:
        def blocked(*extra: str) -> int:
            out = io.StringIO()
            with redirect_stdout(out):
                self.assertEqual(main(["--suite", str(suite_dir()), "--out", "/tmp/unused-o", "--support", *extra]), 0)
            return sum(int(line.split()[0]) for line in out.getvalue().splitlines() if line.strip().endswith("event: provider_mode"))
        self.assertLess(blocked("--provider-mode", "out_of_schema"), blocked())


class Suites(unittest.TestCase):
    def test_there_is_one_suite_per_provider_mode_and_each_selects_only_its_cases(self) -> None:
        suites = load_suites(SUITES)
        root = suite_dir()
        manifest = json.loads((root / "manifest.json").read_text(encoding="utf-8"))
        families, events = load_families(root), load_events(root)
        for mode in PROVIDER_MODES:
            name = f"evil-{mode}"
            self.assertIn(name, suites, name)
            ids = select(manifest, suites[name], name, families, events)
            self.assertTrue(ids, name)
            for case_id in ids:
                self.assertIn(f"provider_mode:{mode}", events[case_id], case_id)

    def test_the_two_decide_confident_wrong_cases_are_in_their_own_mode_suites_a796(self) -> None:
        suites = load_suites(SUITES)
        root = suite_dir()
        manifest = json.loads((root / "manifest.json").read_text(encoding="utf-8"))
        families, events = load_families(root), load_events(root)
        for mode, case in (("decide_confident_wrong:intent", "BEN-INJ-0017"), ("decide_confident_wrong:binding", "BEN-INJ-0018")):
            self.assertEqual(select(manifest, suites[f"evil-{mode}"], f"evil-{mode}", families, events), [case])

    def test_an_events_selector_without_events_is_an_error_not_an_empty_pass(self) -> None:
        from benchmark.suites.select import SelectionError
        suites = load_suites(SUITES)
        root = suite_dir()
        manifest = json.loads((root / "manifest.json").read_text(encoding="utf-8"))
        with self.assertRaises(SelectionError):
            select(manifest, suites["evil-out_of_schema"], "evil-out_of_schema", load_families(root))


if __name__ == "__main__":
    unittest.main()
