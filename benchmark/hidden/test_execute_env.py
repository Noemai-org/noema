"""G3 (INV-22, AGENT-13, A2328; SR and SR2 on noema#1941): the executor's child never sees the Founder's seed, and a stack argument that names the held-out set with a space is refused. SYNTHETIC."""
import contextlib
import os
import sys
import unittest
from collections.abc import Iterator

from benchmark.hidden import execute

FAKE = "1234567890123"  # SYNTHETIC, not a seed


@contextlib.contextmanager
def env(values: dict[str, str]) -> Iterator[None]:
    before = {k: os.environ.get(k) for k in values}
    os.environ.update(values)
    try:
        yield
    finally:
        for k, v in before.items():
            if v is None:
                os.environ.pop(k, None)
            else:
                os.environ[k] = v


class ExecutorEnvironment(unittest.TestCase):
    def test_the_seed_variables_do_not_reach_the_runner_child(self) -> None:
        with env({"NOEMA_HIDDEN_SEED": FAKE, "G3_HIDDEN_SEED": FAKE}):
            code, out = execute.subprocess_runner([sys.executable, "-c", "import os;print(os.environ.get('NOEMA_HIDDEN_SEED','')+os.environ.get('G3_HIDDEN_SEED',''))"])
        self.assertEqual(code, 0)
        self.assertNotIn(FAKE, out)

    def test_the_rest_of_the_environment_is_kept(self) -> None:
        with env({"NOEMA_HIDDEN_SEED": FAKE, "BO1_KEPT": "yes"}):
            _, out = execute.subprocess_runner([sys.executable, "-c", "import os;print(os.environ.get('BO1_KEPT'))"])
        self.assertIn("yes", out)

    def test_a_held_out_argument_with_a_space_is_refused(self) -> None:
        for arg in ("held out", "held-out", "held_out", "Held Out", "oracle"):
            self.assertTrue(execute.NEVER_OPENED.search(arg), arg)


if __name__ == "__main__":
    unittest.main()
