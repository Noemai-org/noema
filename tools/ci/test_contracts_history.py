"""EXE-18, A2036: `make contracts-validate` compares each pack with its version on main, so the CI job that runs it must check out the history. A checkout has none unless it asks for it, and the
comparison then stops the job (seen on noema#1755, job 159574006261: "Not a valid object name origin/main"). The other way round, a target that no longer compares would let a finished status be dropped."""
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


class ContractsJobHasTheHistory(unittest.TestCase):
    def test_the_target_compares_with_main_and_never_skips(self) -> None:
        target = (ROOT / "Makefile").read_text(encoding="utf-8").split("\ncontracts-validate:\n", 1)[1].split("\n\n", 1)[0]
        self.assertIn("git merge-base origin/main HEAD) || exit 1", target)
        self.assertIn("--previous .venv-contracts/previous.json $$p || exit 1", target)
        for pack in ("packs/fintech_v1.json", "packs/acct_v1.json"):
            self.assertIn(pack, target)

    def test_the_job_checks_out_all_of_it(self) -> None:
        workflow = (ROOT / ".github/workflows/contracts.yml").read_text(encoding="utf-8")
        job = workflow.split("\n  contracts:\n", 1)[1]
        self.assertIn("make contracts-validate", job)
        checkout = re.search(r"- uses: actions/checkout@.*?(?=\n      - )", job, re.S)
        assert checkout is not None
        self.assertRegex(checkout[0], r"\n          fetch-depth: 0(\s|$)")


if __name__ == "__main__":
    unittest.main()
