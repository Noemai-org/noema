"""The one value a ruling added in place to pinned versions (A2315, OD-P-326; AGENT-15).

The pin tests hold the SHA-256 of a version that may not be edited. A2315 orders EVALUATION_FAILED as an additive change of CoreReasonCode, which the Decision Record reads from enums.v1 and the Record's events from enums.v3.
The digests stay: a file must hash to its pinned digest once exactly that addition is taken out, so any other edit still fails."""
ADDED = (
    (b',\n        "EVALUATION_FAILED"\n      ]', b"\n      ]"),
    (b"ROUNDS_EXHAUSTED added by ruling A814, EVALUATION_FAILED added by ruling A2315 and", b"ROUNDS_EXHAUSTED added by ruling A814 and"),
)
CHANGED = {"enums.v1.json", "enums.v2.json", "enums.v3.json"}


def before_a2315(name, content):
    """The bytes of a pinned schema without the addition; a file that is not one of CHANGED, or does not hold it exactly once, is returned as it is."""
    if name in CHANGED and all(content.count(new) == 1 for new, _ in ADDED):
        for new, old in ADDED:
            content = content.replace(new, old)
    return content
