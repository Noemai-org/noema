"""BEN-35: stub."""
from typing import Any


class WriteError(ValueError):
    pass


def build_result(env: dict[str, str], cases: dict[str, str], tests: dict[str, str]) -> dict[str, Any]:
    return {"version": "1", "run_id": env.get("GITHUB_RUN_ID", ""), "head_sha": env.get("GITHUB_SHA", ""), "cases": cases, "tests": tests}
