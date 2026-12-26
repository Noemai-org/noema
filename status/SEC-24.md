# Status · SEC-24 · the managed key service (IO design agent)

Updated 2026-12-24. All data is SYNTHETIC. State: phase one (design note) in review. No code, no dependency, no key.

## Audit (AGENTS §3a): done-when against `main`

| Done-when item (Architect's order, A1897, interim) | What `main` satisfies | Missing |
|---|---|---|
| Design note: per-power key, no export, rotation keeps old signatures verifiable, fail closed | nothing on `main`: `docs/security/key-management.md`, `trust/custody`, `trust/grants/trustkey`, `platform/sigverify/keydir`, `Signer` are only in noema#1625 (open); `record/anchor` library is on `main` (no command, no status read) | `docs/design/managed-key-service.md` (this PR) |
| Provider comparison with sources, one recommendation | none | in the note §5; the provider pages were read as search summaries only (hosts not reachable), marked |
| Build on the existing Signer and Verifier; no second interface | `grants.Signer` only in #1625; SEC-21 has no branch or PR | delta: `Sign(ctx, msg)` (note §1.2) |
| GOVERNED refusal in the existing mode check | `modes.CheckGoverned` only in #1622/#1628/#1637 (open) | delta to `GovernedBasis` and `CheckGoverned` (note §1.4) |
| Rotation drill with posted evidence | `cmd/grantdrill` only in #1625 | PR 6 of the build plan; evidence format in note §3.3; NOT RUN |

## Overlap check (§3b)

This PR adds `docs/design/managed-key-service.md` and this file only. No open PR touches them (PR file lists searched by path: none under `docs/design/managed-key-service.md`). `docs/design/operator-role.md` is in #1637's stack and is not touched.

## Index rows to add

- `docs/architecture.md` (or the docs index): `docs/design/managed-key-service.md` | SEC-24 design note | REQ-SEC-005, REQ-AUD-006, SoT §47.4.

## Adversarial QA (what I actually ran)

- Read, not assumed: signer.go, ed25519.go, trustkey.go, custody.go, keydir, sigverify rules, execution/signing, chain.go lock-then-sign order, modes decide/gate/evidence/refusal on #1637's head, REC-07 README, PERD §27.1, REQ-AUD-001/006/007, SoT v1.18 §47.4 and §51.
- Not run: no test, no build (docs only). Provider facts: web-search summaries only; `docs.aws.amazon.com`, `aws.amazon.com`, `docs.cloud.google.com` did not resolve from this session.

## Pre-work for the next agent

- Exact next step: Founder/Architect answers (note §8), then PR 1 (measure canonical sizes, `Sign(ctx)`), stacked on #1625.
- Do not touch: #1625, #1637 branches.
