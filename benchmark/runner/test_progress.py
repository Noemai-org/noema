"""A1648: evidence survives a hang. A progress line is written before and after each case, and the stack of every thread is dumped to a captured log at a fixed interval. SYNTHETIC; generated layer only (INV-22).
Written before the code and seen failing."""
import io
import json
import tempfile
import threading
import time
import unittest
from contextlib import redirect_stdout
from pathlib import Path

from benchmark.runner.progress import Progress, dump_tracebacks_every
from benchmark.runner.run import run_suite
from benchmark.runner.test_run import Rig, plain_case, suite
from benchmark.runner.suite import Suite
from benchmark.runner.test_suite import suite_dir


class ProgressLines(unittest.TestCase):
    def test_a_line_before_and_after_each_case_is_in_the_file_and_on_stdout(self) -> None:
        with Rig() as rig, tempfile.TemporaryDirectory() as tmp:
            s = suite()
            one = Suite(s.root, s.manifest, [plain_case()], [])
            log = Path(tmp) / "joblog" / "run-progress.log"
            printed = io.StringIO()
            with redirect_stdout(printed):
                run_suite(rig.env, one, Path(tmp) / "run", commit_sha="0" * 40, providers=[], suite_manifest_bytes=(suite_dir() / "manifest.json").read_bytes(), progress=Progress(log))
            lines = [json.loads(line) for line in log.read_text().splitlines()]
        case_id = plain_case().case["case_id"]
        self.assertEqual([("START", case_id), ("END", case_id)], [(x["phase"], x["case_id"]) for x in lines])
        self.assertEqual("COMPLETED", lines[1]["status"])
        self.assertIn("progress END " + case_id, printed.getvalue())

    def test_a_case_that_never_ends_leaves_its_start_line(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            progress = Progress(Path(tmp) / "p.log")
            progress.start("BEN-X-0001")
            self.assertEqual(["START"], [json.loads(x)["phase"] for x in (Path(tmp) / "p.log").read_text().splitlines()])


class Tracebacks(unittest.TestCase):
    def test_the_stack_of_a_stuck_thread_is_in_the_log_after_the_interval(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "traceback.log"
            stop = threading.Event()

            def stuck_in_a_named_function() -> None:
                stop.wait(5)

            t = threading.Thread(target=stuck_in_a_named_function, name="stuck")
            t.start()
            with dump_tracebacks_every(0.2, path):
                time.sleep(0.6)
            stop.set()
            t.join()
            text = path.read_text()
        self.assertIn("stuck_in_a_named_function", text)


if __name__ == "__main__":
    unittest.main()
