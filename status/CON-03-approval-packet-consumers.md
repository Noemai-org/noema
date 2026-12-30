# Session 2026-12-29 · CON-03 · approval-packet consumers move to version 4 (A2224(b), A2381)

## Audit (AGENTS 3a, 3b)
| done when | what the base branch satisfies | missing |
|---|---|---|
| producers move to approval-packet.v4 | `contracts/schemas/approval-packet.v4.json` and its models (branch `feat/CON-03-digit-guard-approval-packet`, [#2035](https://github.com/Noemai-org/noema/pull/2035)) | `approvalpacket.BuildNonMonetary` and `recorder/packet.go` still produced version 3 |
| readers accept every stored major | none: only `cmd/core/approval_packet_route.go` reads a stored packet, and it decodes version 2 only | `approvalpacket.Verify` (majors 2, 3, 4) |
| the hash of a stored v3 packet is byte-stable | none pinned | `version_pin_test.go` (literal text and hash, taken from the v3 build before any change) |

Overlap (3b): paths are `trust/approvalpacket/*` and `trust/recorder/packet.go`, `confirmation_spend_test.go`; the open PR list touching them is checked with `git diff origin/main...origin/<branch>`; the new files (`verify.go`, `digitguard.go`, tests) cannot collide. Not touched: `cmd/core/approval_packet_route.go` (still decodes version 2 only; a version 3 or 4 packet is not servable there, as before; a follow-up should call `approvalpacket.Verify`).

## Plan (written before the code)
1. Pin: a literal version 3 text and its hash, passing on the unchanged build (commit 1).
2. Red: the non-monetary packet is version 4; `Verify`; wrong tenant; mixed or unknown major; ten digits joined by commas (commits 2, 3).
3. Green: `BuildNonMonetary` gives `ApprovalPacketV4`; `Hash` and `sealPacket` take V4; `Verify`; the comma rule in Go (commit 4).

## Adversarial QA
Hand mutants, each run against `go test ./trust/approvalpacket`:
```
KILLED   M1 tenant check removed (TestVerifyRefusesAWrongTenantOnEveryMajor)
KILLED   M2 hash check removed (TestVerifyRefusesAMixOfMajors)
KILLED   M3 version 4 read under version 3's type
KILLED   M4 version 4 text guard removed from Verify
KILLED   M5 version 4 text guard removed from BuildNonMonetary
KILLED   M6 comma join removed from the second rule
KILLED   M7 major 5 accepted
KILLED   M8 canonical-form check removed
KILLED   M9 ten digits became eleven
KILLED   M10 BuildNonMonetary still labels 3.0
KILLED   M11 major 2 dropped
EQUIVALENT M12 empty tenant allowed (a packet with an empty tenant does not decode)
```
Attacks written as tests: a v3 packet relabelled 4.0 and a v4 relabelled 3.0 under the original hash; unknown majors 0.1, 1.0, 5.0, 30.0; no or non-string version; not JSON; empty text; wrong and empty tenant on v3 and v4; a changed text under the old hash; malformed and upper-case hash; non-canonical (spaced) text under its own SHA-256; Arabic-Indic digits and comma-joined ten digits in a v4 packet; the same text is a valid v3 (read under its own shape). Replay, clock skew: not in play (`Verify` reads no clock). Concurrency: pure functions.
Local: `go vet`, `gofmt -l`, `go test ./trust/recorder ./trust/approvalpacket ./trust/confirm` (recorder with the local pgsodium shim, not committed) and `go test ./cmd/core -run Packet` pass.

## Pre-work for the next agent
- Exact next step: `cmd/core/approval_packet_route.go` calls `approvalpacket.Verify` and projects by major (it decodes version 2 only today). Owner: whoever has that file ([#2042](https://github.com/Noemai-org/noema/pull/2042) touches the approval route).
- Do not touch: `contracts/schemas/approval-packet.v3.json`.

# Session 2026-12-30 · CON-03 (IO, red cleared)

arch-lint was red at head 93e6e3e2c: [threshold-literal] digitguard.go held a second Go copy of the shared digit guard with numeric literals, and verify.go passed the majors 2, 3 and 4 as literals (REQ-OPS-003). Now: one copy (payloadguard.SharedRun, byte-identical to the file on the clarification producer branch, so it merges without a conflict) and Verify reads the major from the schema_version text. Attacks tried: the verify and approvalpacket tests unchanged and green; the shared-run vectors (1221 lines) pass.
