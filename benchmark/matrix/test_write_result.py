"""BEN-35 (REQ-TST-012, A2323): the writer of a run result sets the platform run ID and the run URL from the job's own environment, so what it writes passes the report's provenance check.
A writer that omits the run URL (planted) makes that test red. A missing variable is refused, never filled in. SYNTHETIC."""
import contextlib
import unittest
from collections.abc import Iterator
from typing import Any

from benchmark.matrix import matrix, report, stories, write_result
from benchmark.matrix.test_stories import shipped_cases

HEAD = "2" * 40
ENV = {"GITHUB_RUN_ID": "1000000007", "GITHUB_SERVER_URL": "https://github.com", "GITHUB_REPOSITORY": "example-org/example-repo", "GITHUB_SHA": HEAD}


@contextlib.contextmanager
def swapped(name: str, value: Any) -> Iterator[None]:
    old = getattr(write_result, name)
    setattr(write_result, name, value)
    try:
        yield
    finally:
        setattr(write_result, name, old)


def accepted_by_the_report(result: dict[str, Any]) -> bool:
    try:
        report.build(matrix.load(), stories.load(), results=result, known_cases=shipped_cases(), head_sha=HEAD)
    except report.ResultsError:
        return False
    return True


class Writer(unittest.TestCase):
    def test_what_the_writer_writes_passes_the_reports_check_and_names_the_run(self) -> None:
        result = write_result.build_result(ENV, {}, {})
        self.assertEqual((result["run_id"], result["head_sha"]), ("1000000007", HEAD))
        self.assertEqual(result["run_url"], "https://github.com/example-org/example-repo/actions/runs/1000000007")
        self.assertTrue(accepted_by_the_report(result))

    def test_a_missing_variable_is_refused_not_filled_in(self) -> None:
        for name in ENV:
            with self.assertRaises(write_result.WriteError, msg=name):
                write_result.build_result({k: v for k, v in ENV.items() if k != name}, {}, {})

    def test_outcomes_are_carried_and_only_pass_or_fail(self) -> None:
        result = write_result.build_result(ENV, {"BEN-AUTH-0921": "PASS"}, {"a.go::TestX": "FAIL"})
        self.assertEqual((result["cases"], result["tests"]), ({"BEN-AUTH-0921": "PASS"}, {"a.go::TestX": "FAIL"}))
        with self.assertRaises(write_result.WriteError):
            write_result.build_result(ENV, {"BEN-AUTH-0921": "OK"}, {})


class PlantedFault(unittest.TestCase):
    def test_a_writer_that_omits_the_run_url_is_refused_by_the_report(self) -> None:
        real = write_result.build_result
        self.assertTrue(accepted_by_the_report(real(ENV, {}, {})))
        with swapped("build_result", lambda env, cases, tests: {k: v for k, v in real(env, cases, tests).items() if k != "run_url"}):
            planted = write_result.build_result(ENV, {}, {})
        self.assertNotIn("run_url", planted)
        self.assertFalse(accepted_by_the_report(planted))
        # and the writer test itself goes red with that writer
        with swapped("build_result", lambda env, cases, tests: {k: v for k, v in real(env, cases, tests).items() if k != "run_url"}):
            outcome = unittest.TextTestRunner(stream=__import__("io").StringIO()).run(unittest.defaultTestLoader.loadTestsFromName(f"{__name__}.Writer.test_what_the_writer_writes_passes_the_reports_check_and_names_the_run"))
        self.assertFalse(outcome.wasSuccessful())


if __name__ == "__main__":
    unittest.main()
