"""The scripted bench provider's directive: the intent node of each archetype and the utterance that names it (A1014). SYNTHETIC; no model is called here.
The soak no longer sends utterances (A2324, its writes are structured agent requests); only the provider and its test use this."""
from benchmark.governed.soak import Write

NODES = {"COMPENSATING": "gwsyn.entry.failed.correct", "CONTAINMENT": "gwsyn.entry.disputed.hold", "GUARDED_UPDATE": "gwsyn.record.channel.update"}  # the pack's intent node of each archetype


def utterance(write: Write) -> str:
    """The one directive the scripted provider reads: the node it must select for this write."""
    return f"SYNTHETIC-SOAK node={NODES[write.archetype]} write={write.write_id}"
