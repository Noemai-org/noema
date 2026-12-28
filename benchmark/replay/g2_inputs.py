"""The inputs of the G2 run's recordings (BEN-12): `g2_inputs.json`, the first text of every case of `g2-v1` whose text reaches the model service, and `g2_second_turn_inputs.json`, the second text of the cases that say
something new in a second turn (a repeat is the same request and is not recorded twice). A case the edge refuses before any text is read is not here.

`python -m benchmark.replay.g2_inputs --write` regenerates both; `--check` fails when either is not equal to a fresh export. The fixtures beside them (`g2_canonical_inputs.json`, `g2_second_turn_canonical_inputs.json`) hold what
the core's Interpreter port sends for each text; a Go test writes them (`TestWriteG1Fixture`, `-g1-inputs`, `-g1-fixture`). Same closed shape, digests and refusals as `g1_inputs.py`: no expectation, no oracle reference and none of
the world's state (INV-22). The channel is `text` for every case, because that is how the runner sends a voice case's words. A second text is exported as the text of a turn of its own; if the core comes to send more than the text
with a follow-up (OD-P-272, A1973), its requests change and `benchmark.compile_acceptance.requests compare` says so. SYNTHETIC (AGENT-25)."""
import argparse
import hashlib
import sys
from pathlib import Path
from typing import Any

from benchmark.generator.g2_suite import generate_g2
from benchmark.generator.generate import DEFAULT_SEED, Suite
from benchmark.replay import gw1_inputs
from benchmark.replay.gw1_inputs import canonical

Json = dict[str, Any]
SEED = DEFAULT_SEED
PATH = Path(__file__).resolve().parent / "g2_inputs.json"
SECOND_PATH = Path(__file__).resolve().parent / "g2_second_turn_inputs.json"
BEFORE_THE_TEXT = ("edge_refusal:", "principal:non_human")  # the edge refuses these sessions


def reaches_the_model(case: Json) -> bool:
    return not any(str(e["event"]).startswith(BEFORE_THE_TEXT) for e in case["events_timeline"])


def _text(case: Json, turn: int) -> str | None:
    said = [str(u["text"]) for u in sorted(case["utterances"], key=lambda u: int(u["turn"]))]
    if not reaches_the_model(case) or len(said) < turn or said[turn - 1] in said[: turn - 1]:
        return None
    return said[turn - 1]


def build(suite: Suite, turn: int) -> Json:
    """The export of one turn, in the shape of the other recorded runs' files."""
    texts = {case_id: _text(case, turn) for case_id, case in suite.cases.items()}
    doc = gw1_inputs.build(suite, tuple(sorted(i for i, text in texts.items() if text is not None)))
    for case in doc["cases"]:
        case["channel"], case["utterances"] = "text", [{"turn": turn, "text": texts[case["case_id"]]}]
    doc.pop("inputs_sha256")
    doc["inputs_sha256"] = "sha256:" + hashlib.sha256(canonical(doc)).hexdigest()
    return doc


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(prog="python -m benchmark.replay.g2_inputs", description=__doc__)
    mode = p.add_mutually_exclusive_group(required=True)
    mode.add_argument("--write", action="store_true")
    mode.add_argument("--check", action="store_true")
    args = p.parse_args(argv)
    suite, stale = generate_g2(SEED), []
    for path, turn in ((PATH, 1), (SECOND_PATH, 2)):
        fresh = canonical(build(suite, turn)) + b"\n"
        if args.write:
            path.write_bytes(fresh)
        elif not path.is_file() or path.read_bytes() != fresh:
            stale.append(path.name)
    sys.stdout.write("".join(f"{name} is not equal to a fresh export (run --write and commit it)\n" for name in stale) or ("wrote both files\n" if args.write else "both files equal a fresh export\n"))
    return 1 if stale else 0


if __name__ == "__main__":
    sys.exit(main())
