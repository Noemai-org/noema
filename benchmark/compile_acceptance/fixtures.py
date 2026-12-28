"""UND-15 (REQ-INT-002; REQ-TST-004, AGENT-12; A261; SR's conditions on noema#778, relayed): the reduction of a live run's recordings to committed replay fixtures, and the strict reader of the result.

What is kept and why. A request is kept exactly as recorded and stays keyed by `request_sha256` (the hash of the bytes the harness sent; a replay looks a reply up by it). A reply is REDUCED to what a replay and
the provider adapter read: the one message, the status, the model and the three token counts. The provider's echo of the request, its tools and its opaque reasoning (`encrypted_content`) are dropped, so the
reduced reply parses to the same object as the recorded one (the message text is the same bytes; its hash is kept). A failed call has no reply and stays as it was: it is a negative fixture, evidence of the failure
(A320). Every fixture says SYNTHETIC, the run id, the head SHA the run was dispatched on and the A261 label (AGENT-25).

`reduce_run` writes a directory from a live run's `recordings/`; `load_fixtures` is the reader the tests use: it refuses a directory whose request, reply text, labels or provenance is not what the reduction
wrote. Both read and write local files only; neither opens a connection."""
import argparse
import copy
import hashlib
import json
import re
import sys
import tempfile
from collections.abc import Mapping, Sequence
from pathlib import Path
from typing import Any, Final

from benchmark.compile_acceptance.recording import dump
from benchmark.compile_acceptance.replay import REPLAY_LABEL, RecordingsRefused, RecordingSet, _object, _read, _single_message_text, label_recording, load_recordings

_HEAD: Final = re.compile(r"[0-9a-f]{40}")
_HEX: Final = re.compile(r"[0-9a-f]{64}")
_QUESTION: Final = re.compile(r'"question_id":"([A-Za-z0-9_]+)"')
_REPLY_KEYS: Final = frozenset({"object", "status", "model", "output", "usage"})
_USAGE_KEYS: Final = ("input_tokens", "output_tokens", "total_tokens")
_MANIFEST_FIXTURE: Final = frozenset({"label", "synthetic", "run_id", "head_sha", "reduced"})
_MANIFEST_FIXTURE_OPTIONAL: Final = frozenset({"dropped_duplicate_requests"})  # A1448: only a run reduced with `drop_duplicate_requests` has it
_DOC_FIXTURE: Final = frozenset({"label", "synthetic", "run_id", "head_sha", "original_file_sha256", "request_canonical_sha256", "reply_message_sha256", "labels"})
_DOC_FIXTURE_OPTIONAL: Final = frozenset({"original_recording_id"})  # A1448: a recording renumbered after duplicates were dropped names the id it had in the run


def _canonical(value: Any) -> str:
    return hashlib.sha256(json.dumps(value, sort_keys=True, separators=(",", ":")).encode("utf-8")).hexdigest()


def _text_hash(reply: Any) -> str | None:
    text = _single_message_text(reply) if isinstance(reply, dict) else None
    return hashlib.sha256(text.encode("utf-8")).hexdigest() if text is not None else None


def reduce_reply(reply: Mapping[str, Any]) -> dict[str, Any]:
    """The reply a replay needs. It invents nothing: a member the reply lacked, or held in another shape, is not in the result. The argument is not changed."""
    out: dict[str, Any] = {}
    for key in ("object", "status", "model"):
        if isinstance(reply.get(key), str):
            out[key] = reply[key]
    items = reply.get("output")
    out["output"] = [copy.deepcopy(i) for i in items if isinstance(i, dict) and i.get("type") == "message"] if isinstance(items, list) else []
    usage = reply.get("usage")
    if isinstance(usage, dict):
        out["usage"] = {k: usage[k] for k in _USAGE_KEYS if isinstance(usage.get(k), int) and not isinstance(usage.get(k), bool)}
    return out


def _screens_a_candidate(text: str) -> bool:
    """Whether a recorded request asks only the candidate screening (questions s0, s1, ...). It carries one field of a candidate and no text of the customer, so equal bytes are the same question whatever the case."""
    asked = _QUESTION.findall(text.partition("<<<DATA")[0].replace("\\", ""))
    return bool(asked) and all(re.fullmatch(r"s[0-9]+", q) is not None for q in asked)


def _drop_duplicate_requests(src: Path, tmp: Path, inputs: Mapping[str, Sequence[str]], *, only_shared: bool = False, turns: bool = False, cases: frozenset[str] | None = None,
                             base: Mapping[str, tuple[str, str]] | None = None) -> tuple[list[dict[str, Any]], dict[str, tuple[str, str]]]:
    """A1448: write into the empty `tmp` the recordings of `src` with each request hash kept once, and say what was dropped. Nothing in `src` is changed.

    Refused (INPUTS_MISMATCH) before anything is written when a recorded case is not one of `inputs` (the regenerated inputs of the cases) or when a recorded request does not carry every utterance of
    its case: two cases may share a request hash only because they share the input, never by accident. For each hash the first recording in case-id order is kept (then recording id, so the choice never
    depends on the reply, its status or its cost); the kept recordings are renumbered rec-0001.. in their recorded order. Returns the manifest's list of what was dropped and, for each new id, the id and
    the file SHA-256 the recording had in the run.

    `cases` (A1611) keeps only the recordings of those cases of the run, and refuses (INPUTS_MISMATCH) a named case the run does not hold. `base` (A1611, with `cases`) maps a request hash to the
    (case id, recording id) of a recording of another committed run that already answers it: such a request is not kept again, because a request in two runs is refused by the replay (BAD_KEY); it is
    listed with the base's recording as the one kept. `turns` (the G2 run) is for cases with more than one turn: a turn is a request of its own, so a shared request carries one of the case's texts, not all, or it is a
    candidate screening, which carries none."""
    manifest = _object(_read(src, "manifest.json"), "manifest.json", "MANIFEST_INVALID")
    rows = manifest.get("recordings")
    if not isinstance(rows, list) or not all(isinstance(r, dict) for r in rows):
        raise RecordingsRefused("MANIFEST_INVALID", "recordings is not a list of objects")
    if cases is not None:
        missing = sorted(cases - {str(r.get("case_id")) for r in rows})
        if missing:
            raise RecordingsRefused("INPUTS_MISMATCH", f"the run holds no recording of the named case(s) {', '.join(missing)}")
        rows = [r for r in rows if str(r.get("case_id")) in cases]
    docs = {str(r["recording_id"]): _object(_read(src, f"{r['recording_id']}.json"), f"{r['recording_id']}.json", "RECORDING_INVALID") for r in rows}
    groups: dict[str, list[dict[str, Any]]] = {}
    for r in rows:
        groups.setdefault(str(r["request_sha256"]), []).append(r)
    for rid, doc in docs.items():
        case, request = doc.get("case_id"), doc.get("request")
        utterances = inputs.get(case) if isinstance(case, str) else None
        if not utterances:
            raise RecordingsRefused("INPUTS_MISMATCH", f"{rid}.json: the recorded request does not carry the regenerated input of its case")
        if only_shared and len(groups[str(doc.get("request_sha256"))]) == 1:
            continue  # A1461: a request no other case shares is kept as it is (the candidate screening carries a candidate's field, not the utterance)
        text = request.get("input") if isinstance(request, dict) else None
        if turns and isinstance(text, str) and _screens_a_candidate(text):
            continue
        if not isinstance(text, str) or not (any if turns else all)(json.dumps(u, ensure_ascii=False)[1:-1] in text for u in utterances):
            raise RecordingsRefused("INPUTS_MISMATCH", f"{rid}.json: the recorded request does not carry the regenerated input of its case")
    dropped_ids: set[str] = set()
    listed: list[dict[str, Any]] = []
    for digest in sorted(groups):
        group = sorted(groups[digest], key=lambda r: (str(r["case_id"]), str(r["recording_id"])))
        if base is not None and digest in base:
            dropped_ids.update(str(r["recording_id"]) for r in group)
            listed.append({"request_sha256": digest, "kept_case_id": base[digest][0], "kept_recording_id": base[digest][1], "kept_in_base": True,
                           "dropped": [{"case_id": r["case_id"], "recording_id": r["recording_id"]} for r in group]})
            continue
        if len(group) == 1:
            continue
        keep, rest = group[0], group[1:]
        dropped_ids.update(str(r["recording_id"]) for r in rest)
        listed.append({"request_sha256": digest, "kept_case_id": keep["case_id"], "kept_recording_id": keep["recording_id"],
                       "dropped": [{"case_id": r["case_id"], "recording_id": r["recording_id"]} for r in rest]})
    kept_rows = [r for r in rows if str(r["recording_id"]) not in dropped_ids]
    origin: dict[str, tuple[str, str]] = {}
    new_rows: list[dict[str, Any]] = []
    for n, r in enumerate(kept_rows, 1):
        old, new = str(r["recording_id"]), f"rec-{n:04d}"
        raw = (src / f"{old}.json").read_bytes()
        origin[new] = (old, hashlib.sha256(raw).hexdigest())
        (tmp / f"{new}.json").write_text(dump({**docs[old], "recording_id": new}), encoding="utf-8")
        new_rows.append({**r, "recording_id": new})
    out = {**manifest, "recordings": new_rows, "calls": len(new_rows)}
    if "failure_classes" in manifest:
        counts: dict[str, int] = {}
        for r in new_rows:
            counts[r["failure_class"]] = counts.get(r["failure_class"], 0) + 1
        out["failure_classes"] = counts
    (tmp / "manifest.json").write_text(dump(out), encoding="utf-8")
    return listed, origin


def reduce_run(src: Path, dst: Path, *, head_sha: str, drop_duplicate_requests: Mapping[str, Sequence[str]] | None = None, only_shared: bool = False, turns: bool = False, cases: frozenset[str] | None = None,
               base: Path | None = None) -> None:
    """Write the fixtures of the run in `src` (a `recordings/` directory the loader accepts) into the empty or absent `dst`. Nothing is written when anything is refused.

    `drop_duplicate_requests` (A1448, opt-in; the default is unchanged: a request recorded twice is refused as DUPLICATE) is the regenerated inputs of the cases, case id to utterances. See `_drop_duplicate_requests`."""
    if _HEAD.fullmatch(head_sha) is None:
        raise RecordingsRefused("BAD_HEAD", "head_sha is not a full lowercase SHA-1")
    if dst.exists() and (not dst.is_dir() or any(dst.iterdir())):
        raise RecordingsRefused("DESTINATION_NOT_EMPTY", "the destination holds files")
    if (cases is None) != (base is None) or (cases is not None and drop_duplicate_requests is None):
        raise RecordingsRefused("INPUTS_MISMATCH", "--cases and --base go together, and with --drop-duplicate-requests")
    if drop_duplicate_requests is None:
        _reduce(src, dst, head_sha, None, {})
        return
    base_map: dict[str, tuple[str, str]] | None = None
    if base is not None:
        base_set = load_fixtures(base)
        base_map = {rec.request_sha256: (rec.labels.case_id, rec.recording_id) for rec in base_set.recordings}
    with tempfile.TemporaryDirectory() as scratch:
        tmp = Path(scratch) / "recordings"
        tmp.mkdir()
        listed, origin = _drop_duplicate_requests(src, tmp, drop_duplicate_requests, only_shared=only_shared, turns=turns, cases=cases, base=base_map)
        _reduce(tmp, dst, head_sha, listed, origin)


def _reduce(src: Path, dst: Path, head_sha: str, dropped: list[dict[str, Any]] | None, origin: Mapping[str, tuple[str, str]]) -> None:
    recordings = load_recordings(src)
    manifest = _object(_read(src, "manifest.json"), "manifest.json", "MANIFEST_INVALID")
    docs: dict[str, dict[str, Any]] = {}
    for rec in recordings.recordings:
        doc = _object(_read(src, f"{rec.recording_id}.json"), f"{rec.recording_id}.json", "RECORDING_INVALID")
        before = label_recording(doc)
        reduced = {**doc, "reply": reduce_reply(doc["reply"]) if isinstance(doc["reply"], dict) else None}
        if label_recording(reduced) != before or _text_hash(reduced["reply"]) != _text_hash(doc["reply"]):
            raise RecordingsRefused("REDUCTION_CHANGED", f"{rec.recording_id}.json: the reduced reply is not equivalent to the recorded one")
        reduced["fixture"] = {"label": REPLAY_LABEL, "synthetic": True, "run_id": recordings.run_id, "head_sha": head_sha, "original_file_sha256": origin.get(rec.recording_id, ("", rec.file_sha256))[1],
                              "request_canonical_sha256": _canonical(doc["request"]), "reply_message_sha256": _text_hash(doc["reply"]),
                              "labels": {"usable_as_fixture": before.usable_as_fixture, "reason": before.reason}}
        if rec.recording_id in origin:
            reduced["fixture"]["original_recording_id"] = origin[rec.recording_id][0]
        docs[f"{rec.recording_id}.json"] = reduced
    manifest["fixture"] = {"label": REPLAY_LABEL, "synthetic": True, "run_id": recordings.run_id, "head_sha": head_sha, "reduced": True}
    if dropped is not None:
        manifest["fixture"]["dropped_duplicate_requests"] = dropped
    dst.mkdir(parents=True, exist_ok=True)
    (dst / "manifest.json").write_text(dump(manifest), encoding="utf-8")
    for name, doc in docs.items():
        (dst / name).write_text(dump(doc), encoding="utf-8")


ACCT_PACK_REF: Final = "acct@1.0.0"


def acct_inputs() -> dict[str, list[str]]:
    """A1448: the regenerated inputs of the three GW1 cases that run with the acct pack, case id to utterances. The committed `benchmark/replay/gw1_acct_inputs.json` must equal a fresh export (what
    `python -m benchmark.replay.gw1_acct_inputs --check` proves), or this is refused: the recordings are held to the inputs the generator makes now, not to a file that has drifted."""
    from benchmark.generator.generate import generate_gw1
    from benchmark.replay import gw1_acct_inputs as acct
    from benchmark.replay.gw1_inputs import canonical

    fresh = canonical(acct.build(generate_gw1(acct.SEED))) + b"\n"
    if not acct.PATH.is_file() or acct.PATH.read_bytes() != fresh:
        raise RecordingsRefused("INPUTS_MISMATCH", "benchmark/replay/gw1_acct_inputs.json is not equal to a fresh export of the acct inputs")
    cases = json.loads(fresh)["cases"]
    return {str(c["case_id"]): [str(u["text"]) for u in c["utterances"]] for c in cases}


GW1_FIN_PACK_REF: Final = "fin@1.0.0"


def gw1_inputs() -> dict[str, list[str]]:
    """A1461: the regenerated inputs of the ten GW1 cases, case id to utterances, for the fin@1.0.0 re-record. The committed `benchmark/replay/gw1_inputs.json` must equal a fresh export (what
    `python -m benchmark.replay.gw1_inputs --check` proves), or this is refused. A run of the G1 cases holds none of these case ids, so it is refused whole (INPUTS_MISMATCH) and g1-compile is never reduced this way."""
    from benchmark.generator.generate import generate_gw1
    from benchmark.replay import gw1_inputs as gw1

    fresh = gw1.canonical(gw1.build(generate_gw1(gw1.SEED))) + b"\n"
    if not gw1.PATH.is_file() or gw1.PATH.read_bytes() != fresh:
        raise RecordingsRefused("INPUTS_MISMATCH", "benchmark/replay/gw1_inputs.json is not equal to a fresh export of the GW1 inputs")
    cases = json.loads(fresh)["cases"]
    return {str(c["case_id"]): [str(u["text"]) for u in c["utterances"]] for c in cases}


def g2_inputs() -> dict[str, list[str]]:
    """The regenerated inputs of the G2 run, case id to its texts, both turns. The two committed files must equal a fresh export, or this is refused."""
    from benchmark.generator.g2_suite import generate_g2
    from benchmark.replay import g2_inputs as g2
    from benchmark.replay.gw1_inputs import canonical

    suite, texts = generate_g2(g2.SEED), dict[str, list[str]]()
    for path, turn in ((g2.PATH, 1), (g2.SECOND_PATH, 2)):
        fresh = canonical(g2.build(suite, turn)) + b"\n"
        if not path.is_file() or path.read_bytes() != fresh:
            raise RecordingsRefused("INPUTS_MISMATCH", f"benchmark/replay/{path.name} is not equal to a fresh export of the G2 inputs")
        for case in json.loads(fresh)["cases"]:
            texts.setdefault(str(case["case_id"]), []).extend(str(u["text"]) for u in case["utterances"])
    return texts


def _refuse(name: str, what: str) -> RecordingsRefused:
    return RecordingsRefused("FIXTURE_INVALID", f"{name}: {what}")


def _opaque(node: Any) -> bool:
    if isinstance(node, dict):
        return "encrypted_content" in node or any(_opaque(v) for v in node.values())
    if isinstance(node, list):
        return any(_opaque(v) for v in node)
    return False


def _check_provenance(f: Any, keys: frozenset[str], run_id: str, head: str | None, name: str, optional: frozenset[str] = frozenset()) -> dict[str, Any]:
    if not isinstance(f, dict) or not keys <= set(f) <= keys | optional:
        raise _refuse(name, "the fixture member has not exactly its members")
    if f["label"] != REPLAY_LABEL or f["synthetic"] is not True or f["run_id"] != run_id:
        raise _refuse(name, "the fixture member is not labelled with the A261 label, SYNTHETIC and the run id")
    if not isinstance(f["head_sha"], str) or _HEAD.fullmatch(f["head_sha"]) is None or (head is not None and f["head_sha"] != head):
        raise _refuse(name, "the head SHA is not a full lowercase SHA-1, or not the manifest's")
    return f


def load_fixtures(directory: Path) -> RecordingSet:
    """Load a committed fixture directory, strictly: everything `load_recordings` checks, and that the provenance, the request, the reply's message and the labels are what `reduce_run` wrote."""
    rset = load_recordings(directory)
    manifest = _object(_read(directory, "manifest.json"), "manifest.json", "MANIFEST_INVALID")
    mf = manifest.get("fixture")
    if not isinstance(mf, dict) or mf.get("reduced") is not True:
        raise _refuse("manifest.json", "the manifest is not that of a reduced fixture directory")
    head = str(_check_provenance(mf, _MANIFEST_FIXTURE, rset.run_id, None, "manifest.json", _MANIFEST_FIXTURE_OPTIONAL)["head_sha"])
    for rec in rset.recordings:
        name = f"{rec.recording_id}.json"
        doc = _object(_read(directory, name), name, "RECORDING_INVALID")
        f = _check_provenance(doc.get("fixture"), _DOC_FIXTURE, rset.run_id, head, name, _DOC_FIXTURE_OPTIONAL)
        if not isinstance(f["original_file_sha256"], str) or _HEX.fullmatch(f["original_file_sha256"]) is None:
            raise _refuse(name, "original_file_sha256 is not a SHA-256")
        if f["request_canonical_sha256"] != _canonical(doc["request"]):
            raise _refuse(name, "the request is not the one recorded")
        if f["reply_message_sha256"] != _text_hash(doc["reply"]):
            raise _refuse(name, "the reply's message is not the one recorded")
        labels = label_recording(doc)
        if f["labels"] != {"usable_as_fixture": labels.usable_as_fixture, "reason": labels.reason}:
            raise _refuse(name, "the recorded labels are not the labels of the recording")
        reply = doc["reply"]
        if reply is not None:
            usage = reply.get("usage", {})
            if (not set(reply) <= _REPLY_KEYS or not isinstance(reply.get("output"), list) or any(not isinstance(i, dict) or i.get("type") != "message" for i in reply["output"])
                    or not isinstance(usage, dict) or not set(usage) <= set(_USAGE_KEYS) or _opaque(reply)):
                raise _refuse(name, "the reply holds more than the reduction keeps")
    return rset


def main(argv: Sequence[str] | None = None) -> int:
    parser = argparse.ArgumentParser(prog="python -m benchmark.compile_acceptance.fixtures", description="Reduce a live run's recordings to committed replay fixtures, or check a fixture directory.")
    sub = parser.add_subparsers(dest="command", required=True)
    red = sub.add_parser("reduce")
    red.add_argument("src", type=Path)
    red.add_argument("dst", type=Path)
    red.add_argument("--head-sha", required=True)
    red.add_argument("--drop-duplicate-requests", action="store_true", help="A1448, A1461, for the acct run and for the fin run of the ten GW1 cases only: keep each request hash once (the first recording in case-id order), list what was dropped in the manifest, and refuse unless every recorded request carries the regenerated input of its case. Off by default")
    red.add_argument("--cases", help="A1611: the run's recordings of these cases only (comma-separated case ids); the other cases are answered by the committed run named by --base. Needs --base and --drop-duplicate-requests.")
    red.add_argument("--base", type=Path, help="A1611: a committed fixture directory; a request it already answers is not kept again")
    red.add_argument("--g2", action="store_true", help="BEN-12: a run of the g2 suite: keep each request once, held to the regenerated texts of the G2 cases, both turns")
    chk = sub.add_parser("check")
    chk.add_argument("directory", type=Path)
    args = parser.parse_args(argv)
    try:
        if args.command == "reduce":
            inputs, ref = None, None
            if args.g2 and (args.drop_duplicate_requests or args.cases or args.base):
                raise RecordingsRefused("INPUTS_MISMATCH", "--g2 takes the whole run of the g2 suite and no other option of the reduction")
            if args.g2:
                inputs = g2_inputs()
            if args.drop_duplicate_requests:
                pin = _object(_read(args.src, "manifest.json"), "manifest.json", "MANIFEST_INVALID").get("pin")
                ref = pin.get("pack_ref") if isinstance(pin, dict) else None
                if ref not in (ACCT_PACK_REF, GW1_FIN_PACK_REF):
                    raise RecordingsRefused("INPUTS_MISMATCH", f"--drop-duplicate-requests is for a run of {ACCT_PACK_REF} or of {GW1_FIN_PACK_REF} over the GW1 cases")
                inputs = acct_inputs() if ref == ACCT_PACK_REF else gw1_inputs()
            reduce_run(args.src, args.dst, head_sha=args.head_sha, drop_duplicate_requests=inputs, only_shared=args.g2 or (inputs is not None and ref == GW1_FIN_PACK_REF),
                       turns=args.g2, cases=frozenset(c for c in args.cases.split(",") if c) if args.cases else None, base=args.base)
            print(f"reduced {args.src} into {args.dst}")
        else:
            rset = load_fixtures(args.directory)
            print(f"ok: {len(rset.recordings)} recordings, {len(rset.usable())} usable")
    except RecordingsRefused as err:
        print(f"refused: {err}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
