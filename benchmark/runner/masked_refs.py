"""A2318: the references a reconstruction serves masked, read back whole."""
from typing import Any

Json = dict[str, Any]


def masked(ref: str) -> str:
    return ref


def known_refs(case: Json, fixture: Json) -> list[str]:
    return []


def whole(body: Any, known: list[str]) -> Any:
    return body
