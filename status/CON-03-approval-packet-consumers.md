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

# Session 2026-12-29 · CON-03 (the approval route reads a stored packet through Verify)

## Session summary
- What changed: `services/core/cmd/core/approval_packet_route.go` no longer decodes major 2 only. `packetView` calls `approvalpacket.Verify(text, storedHash, tenant)` (built in [#2044](https://github.com/Noemai-org/noema/pull/2044)), then picks the members out of the verified text. A stored packet of major 2, 3 or 4 is served as `approval-packet-view.v2`; an unknown major, a hash that is not the text's, non-canonical text and another tenant's packet are refused. Branch `feat/CON-03-approval-route-verify`, stacked on [#2042](https://github.com/Noemai-org/noema/pull/2042) (which sits on [#2041](https://github.com/Noemai-org/noema/pull/2041), on [#2036](https://github.com/Noemai-org/noema/pull/2036)); [#2044](https://github.com/Noemai-org/noema/pull/2044)'s branch is merged in (merge commit, no conflicts).
- Why: A2224(b); REQ-TRU-015, REQ-TRU-017, REQ-SEC-004; INV-25, INV-12. The follow-up named in this file's pre-work.
- Behaviour kept: a packet with no value (version 3 or 4, non-monetary) is refused (INTERNAL_SAFETY_BLOCK), because `approval-packet-view.v2` requires `value`. Showing it needs a view version without a required value (AGENT-15): not built here, not invented. The refusal is tested.
- The route test's fixture moved from the version 1 packet to the version 2 packet: the route never stored a version 1 packet, and `Verify` (rightly) does not read major 1.
- Tests added: `approval_packet_route_verify_test.go` (stored v2, v3, v4 served; unknown majors 1.0, 5.0, 4.1x, empty refused; hash mismatch; spaced text under its own hash; another tenant at every major; no value). Red commit `188f30489` (unknown major and non-canonical text served 200), green `dff0c62ef`. Red run locally (no CI observation: queue, A770).
- Debt entries: none. Conflicts raised: none.

## Adversarial QA
```
KILLED  M1 Verify result ignored (hash, schema and tenant tests fail)
KILLED  M2 value-nil refusal removed (TestAPacketWithNoValueIsNeverShownByTheViewThatRequiresOne)
KILLED  M3 tenant error mapped to the generic refusal (the one not-found tests fail)
KILLED  M4 request-id match removed (TestAStoredPacketThatIsNotTheContractsIsNeverShown)
```
Tried and refused: relabelled major, spaced (non-canonical) text under its own SHA-256, text changed under the old hash, wrong tenant at v2/v3/v4, missing value. Replay and clock skew: the route reads no clock and writes nothing. Concurrency: a pure read.

## Pre-work for the next agent
- Exact next step: a view version that can show a packet with no value (needs a ruling and an AGENT-15 bump); until then the route refuses it.
- Do not touch: `contracts/schemas/approval-packet.v3.json`.

# Session 2026-12-29 · CON-03 (one Go copy of the shared digit guard)

## Session summary
- What changed: `trust/approvalpacket/digitguard.go` no longer holds its own `sharedDigitRun` and `isJoin`; `v4Text` calls `payloadguard.SharedRun` (from [#2046](https://github.com/Noemai-org/noema/pull/2046)'s branch, merged in with a merge commit; no conflicts). The copy is deleted (about 38 lines). Branch `feat/CON-03-digit-guard-single-copy`, stacked on `feat/CON-03-approval-route-verify`; it also carries [#2044](https://github.com/Noemai-org/noema/pull/2044) and [#2046](https://github.com/Noemai-org/noema/pull/2046) through that merge.
- Import boundary: `trust/approvalpacket` and `trust/recorder` already import `record/payloadguard` (`Mask`, `SharedRun`'s own sibling), so the edge exists before this change; no new import edge. No boundary test in the tree refuses it (`go vet`, `go build` and the package tests pass).
- Tests: none removed or weakened. The approvalpacket tests (including `TestBuildGivesTheSharedDigitRunVerdictOnPackText`, the committed vectors) now run through `SharedRun`; payloadguard's own vectors test (6000 seeded strings against the Python guard) is unchanged.
- No red commit: a refactor with no behaviour change (AGENTS section 4); the existing tests are the proof.

## Adversarial QA
```
KILLED  D1 SharedRun's ten-digit rule moved to eleven (3 tests fail across the two packages)
KILLED  D2 v4Text reduced to Mask only (TestVersionFourBuildHoldsTheCommaRuleOfTheSharedDigitGuard, TestVerifyRefusesAVersionFourPacketWithTenDigitsJoinedByCommas)
```
Limit: the 304 vectors are not killed by D2 alone (they pass with Mask only); the comma rule tests are the ones that pin the second rule through this caller.

## Pre-work for the next agent
- Exact next step: none for this change. Other Go copies of the guard (grep `0x2212`): `platform/redaction/separators_test.go` is a test of the separator set, not a copy.

# Session 2026-12-30 · CON-03 (IO, red cleared)

arch-lint was red at head d3450eafb: [threshold-literal] verify.go passed the majors 2, 3 and 4 as numeric literals in decision code. Verify now reads the major from the schema_version text (strconv.Atoi of the matched digits, an unreadable one is ErrPacketMajor). The digit guard copy was already single here.
