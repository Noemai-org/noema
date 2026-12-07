"""A995: proves that the agent container reaches only the proxy. Not built yet."""
from typing import Any

Json = dict[str, Any]


class CannotRun(Exception):
    pass


def build_plan(network: Json, containers: list[Json], proxy: str, name: str) -> Json:
    raise NotImplementedError


def judge(plan: Json, answer: Json) -> list[str]:
    raise NotImplementedError


def main(argv: list[str] | None = None) -> int:
    return 0
