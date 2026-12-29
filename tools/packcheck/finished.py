"""EXE-18 (A2035, A2036; PERD REQ-EXE-002; INV-14, INV-19): the finished statuses of a pack, by the system they describe, and the comparison of two versions of one pack.

A case the target finished closes an epoch, and the epoch is part of the idempotency key. A version that drops a finished word would make those cases open again and give a stored key a second life,
so a new version may add a word and never drop one."""

# The one finished word of a system no version had declared words for: the core's own (services/core/platform/packdoc, finished.go).
UNDECLARED = ["CLOSED"]


def finished_words(pack: dict) -> dict[str, list[str]]:
    """The words by evidence source. They are the words of the system a CONNECTOR handoff is read back from (the DELIVER_HANDOFF capability's verification.source). The console's words describe the
    console, and a destination with no status has none, so both give nothing. The core reads the same rule in packdoc.FinishedOf."""
    handoff = pack.get("handoff") or {}
    if "CONNECTOR" not in handoff.get("destinations", []) or not handoff.get("destination_has_status"):
        return {}
    steps = {s["capability_id"] for s in handoff["steps"]}
    delivers = {b["capability_id"] for b in pack.get("archetype_bindings", []) if b["archetype"] == "DELIVER_HANDOFF"} & steps
    return {c["verification"]["source"]: list(handoff["terminal_statuses"]) for c in pack["capabilities"] if c["capability_id"] in delivers}


def check_previous(pack: dict, previous: dict) -> list[tuple[str, str]]:
    """Every finished word a system had in the previous version it still has, declared or by the core's own word."""
    if previous.get("pack_id") != pack.get("pack_id"):
        return [("finished_statuses", "the previous file is not a version of this pack")]
    before, now = finished_words(previous), finished_words(pack)
    sources = {s["source_id"] for s in previous.get("evidence_sources", [])} | set(before)
    return [("finished_statuses", f"{source}: the finished status {word!r} of the previous version is dropped")
            for source in sorted(sources) for word in before.get(source, UNDECLARED) if word not in now.get(source, UNDECLARED)]
