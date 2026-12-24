# TRU-RELEASE-2b · A2026 (DECISION_MADE members, SHADOW would-have decision) and A2029 (OIDC adapter)

State: Draft PR stacked on #1790 (and carries the merge of #1745's branch, `feat/G2-record-event-414`, record-event minors 4.8 to 4.14, so 4.15 is the next free minor). SYNTHETIC data. CI: read once after push (see the PR).

# Session 2026-12-24 · TRU-RELEASE-2b

## Done / not done
| Item | State | Evidence |
|---|---|---|
| A2026 contract: record-event.v4 minor 4.15, `DecisionMadePayload` (`write_needed`, `mode`) in v4/v5/v6, versions table, fixtures valid+invalid, regenerated Go/Python | done | `tools/contracts/test_tru_record_event_v415.py`; 983 contract tests OK; `generate.py --check` OK |
| Signed decision record untouched | done | sha256 pins of decision-record v1/v2/v3 in the contract test; `TestTheSignedDecisionRecordCarriesNeitherMember...` |
| Writer records `mode` (lowest of the steps) and `write_needed`; unknown never false | done | `trust/recorder/decision_mode_test.go` |
| SHADOW: decision recorded, no grant/reservation/binding/confirmation request; replay idempotent; downgrade replay refused; wrong tenant; crash; concurrency | done | same file; `cmd/core/shadow_composed_test.go` (real DB, target binary: no command reaches the target) |
| SHADOW is not a read at the orchestrator (Port maps it to UNKNOWN with the decision id) | done | `orchestrator/portadapters/trust/port_test.go` (red showed `Read:true`) |
| Completeness does not flag a SHADOW ALLOW as a lost write | done | `record/completeness/shadow_test.go` |
| Reconstruction view serves the DECISION_MADE payload | done | allow-list, binding, goldens regenerated; 4 existing tests edited to the new fact that DECISION_MADE has a payload (no assertion weakened) |
| A2029 adapter `edge/oidcidp` (ES256/RS256, mapping+directory behind interfaces, required `MaxAnswerAge` no default, fail closed) + bench provider `idptest` | done | `go test -race ./edge/oidcidp/...` incl. authtest conformance both algs |
| Composition: `realStandingSource` reads `NOEMA_IDP_*` and mounts the adapter | see below | |
| Adapter as the edge session Authenticator (`edge.Load`) | NOT done | the adapter implements it; mounting needs an env switch in `edge.Load` |
| Route- and grant-path tests with the adapter-backed source | NOT done | `standing_test.go` in oidcidp covers `standing.Real` approval then grant |
| CONFIRM with no ModeReader / decisions with no capability record no mode | by design | mode only when a capability was asked about |
| A2017 key custody wiring (needs #1777) | NOT done | write in RELEASE 4: grant issuance next to `authorizeSteps`; GOVERNED refusal only in `modes.CheckGoverned` |
| Customer-facing silence in SHADOW (orchestrator has no "shadow" end; UNKNOWN today) | NOT done | needs an orchestrator slice; flag to Architect |

## Overlap
#1745 stack (4.8 to 4.14) merged in; no open PR defines a DECISION_MADE payload. G2/HO also edit record-event versions: the next minor after theirs must renumber if they land another.

## Hand mutants (killed unless noted)
A1 steps issued in SHADOW; A2 highest mode recorded; A4 CONFIRM in SHADOW still makes request; A5 unknown becomes false; A6 lying refusal code is shadow; A7 replay after downgrade returns grants; A8 spent confirmation behind SHADOW goes on; A10 step with write_needed false accepted; A11 completeness exempts any mode; A12 port hands shadow as read; A13/A14 intake grant/shadow checks; A15 gate ignores caps; A16 adapter drops flag. A9 equivalent (mode is only computed when a write was needed). Oidcidp mutants: see PR body.

## Index rows to add
`edge/oidcidp` (REQ-SEC-001, REQ-TRU-017; A2029); `edge/oidcidp/idptest` (test helper); contracts README/INVENTORY rows are in this PR.

## Pre-work for next agent
Mount the adapter in `edge.Load`/`realStandingSource` behind all-or-none `NOEMA_IDP_*` (issuer, audience, alg, tenants, keys file, directory URL, credential file, claim names, group-role file, answer timeout, max answer age REQUIRED). Do not touch other agents' branches.
