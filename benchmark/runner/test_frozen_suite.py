"""NEU-12 (A1885, A1986; REQ-TST-011, REQ-BEN-002, INV-21): gw1-v1 is a frozen record. It is read only by its exact digest, only for a replay or a comparison, never run or scored again; gw1-v2 takes its place.
A planted extra byte, file or missing file is refused, and so is any other suite that names the same missing id. SYNTHETIC (AGENT-25)."""
import contextlib
import io
import json
import shutil
import tempfile
import unittest
from collections.abc import Iterator
from pathlib import Path

from benchmark.generator.generate import Suite, generate_gw1, generate_gw1_v2, write
from benchmark.replay.__main__ import main as replay_main
from benchmark.runner.__main__ import main as runner_main
from benchmark.runner.suite import SuiteError, load_suite
from benchmark.suites.subset import subset_suite

MISSING = "invoke:fin.cap.release_dispute_hold"


@contextlib.contextmanager
def written(suite: Suite) -> Iterator[Path]:
    with tempfile.TemporaryDirectory() as folder:
        root = Path(folder) / "suite"
        write(suite, root)
        yield root


class TheFrozenSuite(unittest.TestCase):
    def refused(self, root: Path, said: str) -> None:
        with self.assertRaises(SuiteError) as ctx:
            load_suite(root, for_replay=True)
        self.assertIn(said, str(ctx.exception))

    def test_it_loads_for_a_replay_by_its_exact_digest(self) -> None:
        with written(generate_gw1()) as root:
            self.assertEqual(len(load_suite(root, for_replay=True).cases), 10)

    def test_it_is_never_loaded_to_be_run(self) -> None:
        with written(generate_gw1()) as root:
            with self.assertRaises(SuiteError) as ctx:
                load_suite(root)
            self.assertIn("frozen", str(ctx.exception))
            said = io.StringIO()
            with contextlib.redirect_stdout(said):
                self.assertEqual(runner_main(["--suite", str(root), "--out", str(root / "run"), "--support"]), 2)
            self.assertIn("frozen", said.getvalue())

    def test_it_is_never_scored_again(self) -> None:
        with written(generate_gw1()) as root, self.assertRaisesRegex(ValueError, "frozen"):
            subset_suite(root, ["BEN-AUTH-0954"], root / "subset", "gw1")

    def test_one_changed_byte_in_any_file_it_is_read_from_is_refused(self) -> None:
        with written(generate_gw1()) as root:
            files = [p for p in sorted(root.rglob("*.json")) if p.relative_to(root).parts[0] != "oracle"]
            self.assertEqual({p.relative_to(root).parts[0] for p in files}, {"manifest.json", "cases", "fixtures", "fault_plans"})
            for path in files:
                raw = path.read_bytes()
                path.write_bytes(raw + b"\n")  # still the same JSON: the digest is of the bytes
                self.refused(root, "digest")
                path.write_bytes(raw)
            load_suite(root, for_replay=True)

    def test_an_added_or_a_missing_file_is_refused(self) -> None:
        with written(generate_gw1()) as root:
            extra = root / "cases" / "BEN-AUTH-0999.json"
            shutil.copyfile(root / "cases" / "BEN-AUTH-0954.json", extra)
            self.refused(root, "digest")
            extra.unlink()
            next(iter(sorted((root / "fault_plans").glob("*.json")))).unlink()
            self.refused(root, "digest")

    def test_another_seed_is_another_suite_and_is_refused(self) -> None:
        with written(generate_gw1(7)) as root:
            self.refused(root, "digest")

    def test_another_suite_that_names_the_same_missing_id_is_refused(self) -> None:
        """The exemption belongs to the digest, not to the id: v1's own cases under any other suite id are refused, for a replay too."""
        with written(generate_gw1()) as root:
            path = root / "manifest.json"
            for name in ("gw1-v2", "gw1-v1b", "GW1-V1".lower() + "-gw1"):
                path.write_text(json.dumps({**json.loads(path.read_text()), "suite_id": name}))
                for replaying in (False, True):
                    with self.assertRaises(SuiteError) as ctx:
                        load_suite(root, for_replay=replaying)
                    self.assertIn(MISSING, str(ctx.exception))

    def test_the_next_version_loads_to_be_run(self) -> None:
        with written(generate_gw1_v2()) as root:
            loaded = load_suite(root)
            self.assertEqual((len(loaded.cases), loaded.invalid), (10, []))

    def test_the_replay_command_reads_it_only_by_its_digest(self) -> None:
        with written(generate_gw1()) as root:
            said = io.StringIO()
            argv = ["--suite", str(root), "--first", str(root / "a"), "--second", str(root / "b"), "--all", "--out", str(root / "out")]
            with contextlib.redirect_stderr(said):
                self.assertEqual(replay_main(argv), 2)
            self.assertIn("run-manifest.json", said.getvalue())  # the suite was accepted: the missing runs stop it
            case = root / "cases" / "BEN-AUTH-0954.json"
            case.write_bytes(case.read_bytes() + b"\n")
            said = io.StringIO()
            with contextlib.redirect_stderr(said):
                self.assertEqual(replay_main(argv), 2)
            self.assertIn("digest", said.getvalue())


if __name__ == "__main__":
    unittest.main()
