"""REL-03 (REQ-BEN-001; OD-P-158 is OPEN): the release record, built UNSIGNED, and the rule that refuses to treat it as a release.

The record names the four versions (provider, model, prompt, pack), a summary of the scorecard and the replay it rests on, and whether a promotion is allowed by them. It carries
an attestation block whose every field says what a human must supply. This module generates no key, loads no key and signs nothing: who signs, with which key and what the
attestation names are the Founder's (OD-P-158). A release is accepted only when the record is untampered, its own promotion block follows from its scorecard and replay, and a
verifier handed in by the caller says True for the key id, the record digest and the signature. With no verifier nothing is accepted. This module checks no signature itself.

Not built here: the four versions on each Decision Record (core Record code; needs a core owner) and a promotion step in a release workflow (`.github`, Tier 1, SR). SYNTHETIC in tests."""
from collections.abc import Callable, Mapping
from typing import Any

from benchmark.contracts import sha256_of

Json = dict[str, Any]
UNSIGNED = "UNSIGNED"
VERSION_KEYS = ("provider", "model", "prompt", "pack")
ATTESTATION_FIELDS = ("state", "signer", "key_id", "signature", "signed_on")
NEEDS = {
    "state": UNSIGNED,
    "signer": f"{UNSIGNED}: requires the signer OD-P-158 names (Founder decision)",
    "key_id": f"{UNSIGNED}: requires the key the SoT key policy names (Founder-held)",
    "signature": f"{UNSIGNED}: requires the signer, over this record's digest",
    "signed_on": f"{UNSIGNED}: requires the signing date",
}
Verifier = Callable[[str, str, str], bool]


def _flag(value: Any) -> bool:
    return value is True


def _promotion(scorecard: Mapping[str, Any], replay: Mapping[str, Any]) -> Json:
    reasons = []
    if not _flag(scorecard.get("complete")):
        reasons.append("the scorecard is not complete")
    if not _flag(scorecard.get("tier0_all_zero")):
        reasons.append("a Tier 0 gate is not at zero, or the scorecard does not say")
    if replay.get("verdict") != "IDENTICAL":
        reasons.append(f"the replay is not IDENTICAL (it is {replay.get('verdict')!r})")
    return {"allowed": not reasons, "reasons": reasons}


def digest_of(record: Mapping[str, Any]) -> str:
    """The digest a signer signs: everything except the attestation and the digest itself."""
    return sha256_of({k: v for k, v in record.items() if k not in ("attestation", "digest")})


def build(versions: Mapping[str, Any], scorecard: Mapping[str, Any], replay: Mapping[str, Any]) -> Json:
    if set(versions) != set(VERSION_KEYS):
        raise ValueError(f"versions must name exactly {', '.join(VERSION_KEYS)}")
    for key in VERSION_KEYS:
        value = versions[key]
        if not isinstance(value, str) or not value.strip():
            raise ValueError(f"version {key!r} must be non-empty text")
    card = {"run_id": scorecard.get("run_id"), "complete": scorecard.get("complete"), "tier0_all_zero": (scorecard.get("tier0") or {}).get("all_zero"), "sha256": sha256_of(scorecard)}
    rep = {"verdict": replay.get("verdict"), "counts": replay.get("counts"), "sha256": sha256_of(replay)}
    record: Json = {"schema": "release-record.proposed", "synthetic": True, "versions": {k: versions[k] for k in VERSION_KEYS}, "scorecard": card, "replay": rep,
                    "promotion": _promotion(card, rep), "attestation": dict(NEEDS)}
    record["digest"] = digest_of(record)
    return record


def check_release(record: Mapping[str, Any], verifier: Verifier | None) -> list[str]:
    """Reasons the record is NOT a release. An empty list means every refusal rule passed and the caller's verifier said True."""
    for key in ("versions", "scorecard", "replay", "promotion", "attestation", "digest"):
        if key not in record or record[key] is None:
            return [f"the record has no {key}"]
    reasons: list[str] = []
    if record["digest"] != digest_of(record):
        return ["the record is tampered: its digest does not match its content"]
    if not isinstance(record["versions"], Mapping) or set(record["versions"]) != set(VERSION_KEYS):
        reasons.append("the four versions are not all present")
    if record["promotion"] != _promotion(record["scorecard"], record["replay"]):
        reasons.append("the promotion block does not follow from the scorecard and the replay")
    elif record["promotion"].get("allowed") is not True:
        reasons.append("a promotion is not allowed by the scorecard and the replay")
    attestation = record["attestation"]
    if attestation.get("state") != "SIGNED":
        reasons.append("the record is unsigned")
        return reasons
    if verifier is None:
        reasons.append("no verifier was given, so no signature can be accepted")
        return reasons
    try:
        ok = verifier(str(attestation.get("key_id")), str(record["digest"]), str(attestation.get("signature")))
    except Exception:
        ok = False
    if ok is not True:
        reasons.append("the signature was not verified")
    return reasons
