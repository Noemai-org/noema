# NEU-04b · the snapshot digest pins regenerated with neutral inputs (A1414)

Date: 2026-12-17 · Owner: C2 (rulings A1385, A1398, A1414, A752) · Status: done, in review

This file records what was done. It defines no requirement, contract or decision. A1414 is relayed by the Architect and binds once the Steward's pull request merges; the work follows it meanwhile (AGENTS §2 item 3). It answers question Q18 of `status/NEU-01.md` (asked in `status/NEU-04.md`).

## What changed

| File | Change |
|---|---|
| `services/core/evidence/snapshot/facts_digest_test.go` | Input fact entities `debit`, `payment`, `credit` are `item`, `record`, `claim`; the direction values `DEBIT`, `CREDIT` are `OUTGOING`, `INCOMING`; the unit `NGN` is `XTA`; an edit-case entity `payments` is `records`. The four pinned vectors are regenerated. |
| `services/core/evidence/snapshot/content_hash_test.go` | The source `ledger.synth` is `intake.synth` (it still sorts before `settle.synth` and `switch.synth`, so the order tests mean the same); `digestLedger` is `digestIntake`. The three digests and the three vectors are regenerated. |
| `services/core/evidence/snapshot/content_hash.go`, `facts_digest.go` | One comment line each (the worked example). **No other line changed:** the lines that are not comments are identical to `origin/main`'s (checked by a diff with comment lines removed). The domain tags, the framing and the algorithm are untouched. |
| `tools/ci/neutrality_baseline.json` | Lowered from 4,249 findings in 559 files (main) to 4,235 in 555. The four files are at zero. |

Seven pinned values changed (A752: identifiers only; no assertion was edited, no expectation or threshold moved).

## How the new pins were made (A1414)

The pins were computed by `pins.py` below, an independent implementation of the written construction in Python. It does not import or call the Go code. It first computes the seven pins from the **old** inputs and stops unless all seven equal the pins on main; only then does it compute the new ones. Its output:

```
STEP 1: the OLD inputs must reproduce the OLD pins
  vecF1/digestLedger     sha256:8a1742b78829362cb21471c84b8f62cd297b588092533cfd1ceb427972f1c0cd  REPRODUCES the old pin
  vecF2/digestSwitch     sha256:05c4c1e0f4cb189c3152f7cf1cf0066c73f2c9fd64ccabdc6d93e2cf79df35fb  REPRODUCES the old pin
  vecF3                  sha256:f8d84a1ea7076cb3275a6370ab49aa2d5b2a95af678584b45980977b0b3b635c  REPRODUCES the old pin
  vecF4/digestSettle     sha256:23d0bd027259d4dc68ab5601393208176d349963fe3463d6d283cd98a2f4e566  REPRODUCES the old pin
  vecOneItem             sha256:26c3f1f7c48cb1fa355d8af99006fdeb7bba303aaf34611faeacbec8e9bb4383  REPRODUCES the old pin
  vecThreeItems          sha256:19c085913c1e060b940dd8a3b9814d7edcebd82251dbd1f93240c82c87a0b77f  REPRODUCES the old pin
  vecMixedStatuses       sha256:d5adb07baccb43dfc41f083968af88db5476251aad7663eccc553406e761b693  REPRODUCES the old pin
STEP 2: the NEW inputs
  vecF1/digestLedger     sha256:435cc27b6aa5c45afee72b4436dc6e2e30827a7611e8e7f984b9f2905d09b021
  vecF2/digestSwitch     sha256:dbde03a4caf5cea3d60a51ebb50de316075c671940dbc8e092f4c9bf8c8d237e
  vecF3                  sha256:cdc0acb22025a06282b9ac588551af96d25bc5680d48946778d9d69cd1c761c6
  vecF4/digestSettle     sha256:f3692205349889fc84f0d6b055f3854cdd9aed71b5a6361e4a63a27e8defbbe3
  vecOneItem             sha256:0f51208bb63513fbb826c240c3b8e814be550840d9e40a5a8a813c6e296e7cdc
  vecThreeItems          sha256:609d90704ac74bfd0d0d5a589f9e9a18fe96697628218b6780e93a3dc5af21e9
  vecMixedStatuses       sha256:920f155831a25a587cfd06dc3257e62f0c83a1f0d07f5fb8019827020721a979
```

The Go code, run on the new inputs with the old pins, printed the same four fact digests as the script (`435cc27b…`, `dbde03a4…`, `cdc0acb2…`, `f3692205…`) in the red run, before any new pin was written; after the pins were written the package passes.

## Red then green

- Red commit `557513b2668520037a4f73253de9e97dcc522468`: the inputs renamed, the pins still the old ones. Local result (not observed in CI: queue, A770): `TestFactsDigestMatchesTheIndependentVectors` failed at `facts_digest_test.go:69` ("one fact: sha256:435cc27b…, want sha256:8a1742b7…"); `TestContentHashMatchesTheIndependentVectors`, `TestFactsDigestIsDomainSeparated`, `TestContentHashIsDomainSeparated` and `TestFactsDigestIsNormalizedKeyOrderAndFactOrderDoNotMatter` failed with it.
- Green commit: the pins from the script, the two comments, the lowered baseline. `go test ./evidence/snapshot/` passes locally; the guard and its self-test pass.

## Not done

- Nothing in the held lists was touched: no file of noema#1516's diff, `adapters/fin.go`, `fin_test.go`, or the five model pipeline files.
- The stored values (`REVERSAL`, `reversal_observed`, role `customer`) stay (A1413); see `status/NEU-04.md`.

## Pre-work for the next agent

- Exact next step: none for this file. Any later change to an input of these tests needs the script run again (old pins first).
- Files to read first: `services/core/evidence/snapshot/*_test.go`; the script in this file.
- Do not touch: the algorithm of `ContentHash` and `FactsDigest` (INV-25).

## The script, `pins.py`

```python
#!/usr/bin/env python3
"""Independent computation of the pinned digests of services/core/evidence/snapshot (A1414).
It does not import or call the Go code: it implements the written construction only.
  FactsDigest  = sha256( LP("noema.evidence_item_facts.v1") LP(n facts)
                 per fact in bytewise entity order: LP(entity) LP(status) LP(n fields)
                 per field in bytewise name order: LP(name) LP(kind) LP(text) )
  ContentHash  = sha256( LP("noema.evidence_content_set.v3")
                 per distinct entry in sorted (source, record, facts_digest, status) order:
                 LP(source) LP(record) LP(facts_digest) LP(status) )
LP is a 4-byte big-endian length and then the UTF-8 bytes. Digests print as "sha256:" and hex."""
import hashlib, struct, sys

def lp(s): b = s.encode(); return struct.pack(">I", len(b)) + b

def facts_digest(facts):
    h = hashlib.sha256()
    h.update(lp("noema.evidence_item_facts.v1")); h.update(lp(str(len(facts))))
    for entity, status, fields in sorted(facts, key=lambda f: f[0].encode()):
        h.update(lp(entity)); h.update(lp(status)); h.update(lp(str(len(fields))))
        for name in sorted(fields, key=lambda n: n.encode()):
            kind, text = fields[name]
            h.update(lp(name)); h.update(lp(kind)); h.update(lp(text))
    return "sha256:" + h.hexdigest()

def content_hash(items):
    h = hashlib.sha256(); h.update(lp("noema.evidence_content_set.v3"))
    prev = None
    for it in sorted(set(items), key=lambda i: tuple(x.encode() for x in i)):
        for x in it: h.update(lp(x))
    return "sha256:" + h.hexdigest()

def enum(s): return ("enum", s)

def vectors(names):
    e1, e3, e4, cur, outg, src_a, unit = names
    f1 = [(e1, "KNOWN", {"state": enum("POSTED")})]
    f2 = [("switch", "KNOWN", {"state": enum("SUCCESSFUL")}), f1[0]]
    f3 = [(e3, "KNOWN", {"currency": ("string", unit), "amount": ("integer", "150000"), "direction": enum(outg),
          "settled": ("boolean", "true"), "at": ("timestamp", "1763463600"), "ttl": ("duration", "-30"),
          "ref": ("reference", "acct-7")})]
    f4 = [(e4, "UNKNOWN", {})]
    d1, d2, d4 = facts_digest(f1), facts_digest(f2), facts_digest(f4)
    three = [(src_a, "rec-1", d1, "KNOWN"), ("switch.synth", "rec-2", d2, "KNOWN"), ("settle.synth", "rec-3", d4, "KNOWN")]
    mixed = [(three[0][0], "rec-1", d1, "STALE"), three[1], ("settle.synth", "rec-3", d4, "UNKNOWN")]
    return {"vecF1/digestLedger": d1, "vecF2/digestSwitch": d2, "vecF3": facts_digest(f3), "vecF4/digestSettle": d4,
            "vecOneItem": content_hash(three[:1]), "vecThreeItems": content_hash(three), "vecMixedStatuses": content_hash(mixed)}

OLD = ("debit", "payment", "credit", None, "DEBIT", "ledger.synth", "NGN")
NEW = ("item", "record", "claim", None, "OUTGOING", "intake.synth", "XTA")
OLD_PINS = {"vecF1/digestLedger": "8a1742b78829362cb21471c84b8f62cd297b588092533cfd1ceb427972f1c0cd",
 "vecF2/digestSwitch": "05c4c1e0f4cb189c3152f7cf1cf0066c73f2c9fd64ccabdc6d93e2cf79df35fb",
 "vecF3": "f8d84a1ea7076cb3275a6370ab49aa2d5b2a95af678584b45980977b0b3b635c",
 "vecF4/digestSettle": "23d0bd027259d4dc68ab5601393208176d349963fe3463d6d283cd98a2f4e566",
 "vecOneItem": "26c3f1f7c48cb1fa355d8af99006fdeb7bba303aaf34611faeacbec8e9bb4383",
 "vecThreeItems": "19c085913c1e060b940dd8a3b9814d7edcebd82251dbd1f93240c82c87a0b77f",
 "vecMixedStatuses": "d5adb07baccb43dfc41f083968af88db5476251aad7663eccc553406e761b693"}

if __name__ == "__main__":
    ok = True
    print("STEP 1: the OLD inputs must reproduce the OLD pins")
    for k, v in vectors(OLD).items():
        same = v == "sha256:" + OLD_PINS[k]; ok &= same
        print(f"  {k:22} {v}  {'REPRODUCES the old pin' if same else 'MISMATCH'}")
    if not ok: sys.exit("the script does not reproduce the old pins: stop")
    print("STEP 2: the NEW inputs")
    for k, v in vectors(NEW).items(): print(f"  {k:22} {v}")
```
