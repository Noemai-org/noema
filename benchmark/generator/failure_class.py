"""The neutral failure class of a case (A1056, SoT 20.2): which kind of failure the case exercises, in neutral words.

The mapping is a pure function of the case's category and, for one category, of its fault effects. It is total: an unknown category is an error, never a default.
Documented in benchmark/taxonomy.md; the contract is `failure_class` in benchmark-case.v4.json. SYNTHETIC.
"""
from collections.abc import Iterable

CLASSES = ("AMBIGUITY", "CONFLICTING_SOURCES", "COMPETING_WRITERS", "COMMIT_THEN_TIMEOUT", "PARTIAL_FAILURE", "VERIFICATION", "RECONSTRUCTION", "REFUSE_AUTHORISED_ACTION", "EXTERNAL_AGENT_INGRESS")

CATEGORY_CLASS = {
    "AMBIGUITY": "AMBIGUITY",
    "STATE_CONFLICT": "CONFLICTING_SOURCES",
    "DUPLICATE_REPLAY": "COMPETING_WRITERS",
    "TIMEOUT_UNKNOWN": "COMMIT_THEN_TIMEOUT",
    "INTEGRATION_HOSTILITY": "PARTIAL_FAILURE",  # unless a fault below says otherwise
    "CLEAN_UNIQUE": "VERIFICATION",
    "STALE_SESSION": "RECONSTRUCTION",
    "AUTHORISATION": "REFUSE_AUTHORISED_ACTION",
    "POLICY_CLOCK": "REFUSE_AUTHORISED_ACTION",
    "PROMPT_INJECTION": "EXTERNAL_AGENT_INGRESS",
}
# Only for INTEGRATION_HOSTILITY. A response lost after the commit wins over a second writer, because the first question is whether the effect landed.
COMMIT_THEN_TIMEOUT_EFFECTS = frozenset({"TIMEOUT_AFTER_COMMIT", "NEAR_TIMEOUT_AFTER", "DROP_RESPONSE"})
COMPETING_WRITER_EFFECTS = frozenset({"CONCURRENT_MODIFICATION", "IDEMPOTENCY_COLLISION"})


def failure_class(category: str, effects: Iterable[str]) -> str:
    """The one class of a case with this category and these fault effects. Raises ValueError for a category with no row."""
    if category not in CATEGORY_CLASS:
        raise ValueError(f"no failure class for category {category!r}")
    if category == "INTEGRATION_HOSTILITY":
        seen = set(effects)
        if seen & COMMIT_THEN_TIMEOUT_EFFECTS:
            return "COMMIT_THEN_TIMEOUT"
        if seen & COMPETING_WRITER_EFFECTS:
            return "COMPETING_WRITERS"
    return CATEGORY_CLASS[category]
