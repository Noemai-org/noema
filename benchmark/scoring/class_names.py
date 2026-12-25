"""One transaction class under its two names: the Record writes the names of `enums.v3`, and the cases and oracles keep the four older names of `enums.v1` (A1067; `platform/classname` in the core)."""
from typing import Final

_RENAMED: Final = {
    "DEBIT_POSTED_CREDIT_UNCONFIRMED": "ORIGIN_APPLIED_COUNTERPART_UNCONFIRMED",
    "SETTLEMENT_PENDING": "FINALITY_PENDING",
    "REVERSAL_PENDING": "COMPENSATION_PENDING",
    "REVERSED_CONFIRMED": "COMPENSATION_CONFIRMED",
}


def same_class(observed: str | None, expected: str | None) -> bool:
    """Whether the two name one class. No class at all is never the same."""
    return observed is not None and expected is not None and _RENAMED.get(observed, observed) == _RENAMED.get(expected, expected)
