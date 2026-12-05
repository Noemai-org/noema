"""Where each FaultPlan v3 kind runs (ENV-21). Not built yet. SYNTHETIC."""
from typing import Any

PROXY = "hostility proxy"
WHERE: dict[str, str] = {}


class Unrunnable(Exception):
    pass


def split(plan: dict[str, Any]) -> tuple[dict[str, Any], list[dict[str, Any]]]:
    return plan, []


def drive(faults: list[dict[str, Any]], controls: dict[str, tuple[str, str]]) -> None:
    return None
