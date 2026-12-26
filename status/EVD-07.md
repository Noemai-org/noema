# EVD-07 · N2 and N3, built generic, inside G1

The earlier sections of this file live on noema#1466's branch (`feat/EVD-07-source-reader`); this file starts on `main` with the section below.

# Session 2026-12-22 18:47 WAT · EVD-07 (design note for the generic evidence port, A1766; no code)

## 1. Purpose

A1766 rules that #1466's port (`SourceReader.Read(scope, Target, subject) -> one Answer`) cannot carry A1250 (one answer from the destination gives two evidence items; finality has no port of its own) or A1425 (an optional Versions port gives the version token). This note proposes the replacement port's shape, signatures only, for the Architect to read before any code (A1766 step 1). Until the new port merges, the adapter-typed ports on `main` stay unchanged. Nothing here sets a threshold, adds a dependency, or adds a case, complaint, escalation or routing feature. Task: EVD-07 (done when US-01 and US-06 run through the composed core with the generic N2 and N3, `/readyz` 200). PERD: REQ-CTX-001, REQ-CTX-002, REQ-CTX-004, REQ-CTX-008. SoT: INV-12, INV-14, INV-19, AGENT-04, AGENT-09.

## 2. Proposed port (package `platform/sourceread`, next to `roles.go` of A1108)

```go
// Scope is whose read this is, from the authenticated session only (INV-12, AGENT-10).
type Scope struct{ TenantID, PrincipalID string }

// Target is one read the pack declares: the pack's source id from a setting (the core names no source, A1250)
// and the resource kind of the subject reference `<kind>:<id>` (A1313).
type Target struct{ Source, ResourceKind string }

// Request asks one target about one subject and names every pack source the one answer must fill (A1250).
type Request struct {
	Target     Target
	SubjectRef string   // the whole reference `<kind>:<id>` (A1313)
	Fills      []string // pack source ids, one per expected Observation; len >= 1
}

// Provenance is the one set of bytes the target returned; every Observation of an Answer shares it.
type Provenance struct {
	RawHash    string // "sha256:" + 64 lower-case hex of the bytes received
	DataSource string
	Synthetic  bool   // AGENT-25
}

// Observation is one evidence item's worth of an answer.
type Observation struct {
	Source      string          // one of Request.Fills, each exactly once
	RecordRef   string          // must equal Request.SubjectRef (A1313)
	EffectiveAt time.Time       // the target's own time
	Final       bool            // the connector's own terminal judgement (A148, A1252 note 3); false is never KNOWN
	Complete    bool            // nothing truncated, paged or over size (A1252, SR note 5); false is never KNOWN
	Payload     json.RawMessage // one JSON object, passed on as the target gave it; no member added or invented (A1342)
}

// Answer carries one or more observations from one read (A1766 item 1).
type Answer struct {
	Provenance   Provenance
	Observations []Observation
}

// Reader is the port every evidence read goes through. A failure is a *ReadError, never an empty Answer.
type Reader interface {
	Read(ctx context.Context, scope Scope, req Request) (Answer, error)
}

// Versions is the optional capability of A1425: the target's own version token for one subject, opaque text.
type Versions interface {
	VersionToken(ctx context.Context, scope Scope, target Target, subjectRef string) (string, error)
}

// ReadFailure is the closed failure set; the core classifies on it, never on a string prefix of RawCode.
type ReadFailure string // UNAVAILABLE, TIMEOUT, RATE_LIMITED, NOT_FOUND, INVALID, UNAUTHORIZED, MALFORMED

type ReadError struct {
	Failure    ReadFailure
	RawCode    string        // diagnostic only (AGENT-13)
	RetryAfter time.Duration // recorded, never acted on by the reader
	RawHash    string        // set only when bytes arrived
}
```

**Versions: an explicit field, not a type assertion.** The evidence reader takes `Versions` as its own field, as `portread.Reader.Versions` and `entityread.Reader.Versions` already do on `main`. A type assertion on the `Reader` would switch the token on or off by the connector's Go type, a hidden switch the composition cannot see; an explicit nil field is visible in `cmd/core`, testable, and gives A1425's "port absent, output byte-identical" by construction.

| A1766 requirement | Where the signature meets it |
|---|---|
| An Answer carries one or more observations | `Answer.Observations`, matched one-to-one to `Request.Fills` |
| Versions is an optional capability | `Versions` is a separate interface; a nil field means no token |
| No case, complaint, escalation or routing feature (A1399, A1425) | the port has no case, queue, reason, priority or route type; it reads records about a subject and nothing else |
| Evidence packages import nothing from adapters (A1108, NEU-03) | the port lives in `platform/sourceread`; adapters implement it, evidence imports only it |

**Reader rules (checked in `evidence`, not trusted from the connector).** An error fails every item in `Fills` the same way (A1250: an unavailable destination read makes the finality item UNAVAILABLE too). A missing, extra or repeated `Source`, a `RecordRef` for another subject, or a payload that is not one JSON object makes every item of the answer MALFORMED (UNKNOWN). An item is KNOWN only when the read is OK and both `Final` and `Complete` are true (INV-19).

## 3. How each ruling on `main` is carried

- **A1250.** The destination target is one `Request` with two `Fills` (the destination source and the finality source, both ids from settings); one read, two observations. Finality has no target of its own.
- **A1254.** "A timeout is itself the observation" stays the connector's judgement: the connector sets `Final` for its own terminal timeout state; the core adds no state list.
- **A1313.** `SubjectRef` and `RecordRef` are the whole `<kind>:<id>`; the reader refuses any other.
- **A1342 (and A1353's member).** `Payload` passes through unchanged: an optional member the target does not hold stays absent, so the remedy still fails closed. The port neither adds nor drops a member.
- **A1425.** `Versions` as above; the core checks only non-empty and equality; no answer means no token and no grant. G1's output stays byte-identical with the port absent.
- **A1400, A1402.** Neither touches the read port. The port carries no reason code, priority or route, so both stand unchanged.
- **A1108, A1184, NEU-03.** `SourceRole` stays the closed role enum in `platform/sourceread`; the candidate search (slice 3) returns values keyed by role, never by field name. No currency, amount or last-four field is in the port.
- **A1330, A1343, A1359.** `effectsource` and `entityread` already read generically on the GW1 path; one connector per tenant and the refusal of another tenant (A1343) stay in the connector. `entityread.Reading` is the one-observation case of `Answer`.

## 4. Migration plan (adapter-typed ports on `main` unchanged until the new port merges)

| Slice | Files that stop importing `adapters` | How |
|---|---|---|
| 1. Port and scope | `platform/sourceread` (new port, tests); `evidence/layer/classify.go`; `evidence/epochport/epochport.go`; `evidence/readseal/readseal.go` | `ReadError` and `Scope` move to the port; one bridge in the connector layer turns the existing adapter errors into `*sourceread.ReadError`. Type move only: G1 goldens byte-identical |
| 2. Transaction reads | `evidence/portread/reader.go` | the three per-transaction ports become one `Reader` with three `Target`s; destination fills two sources (A1250); `Versions` keeps A1425. Red first: the two-observation test and the G1 golden |
| 3. Candidate search | `evidence/candidates_api/reader.go` | a role-keyed search (A1108, A1184), coordinated with NEU-03's owner C1 (open question 3) |
| 4. Subject record lists | `evidence/portread/cases.go`, `evidence/portread/epoch.go`, `evidence/caseread/caseread.go`, `evidence/caseread/attachments.go` | only after NEU-08's audit classifies them (A1399); open question 1 |

Every slice is its own PR from `main`, Tier 1 (`evidence/`), red first where behaviour moves, with the neutrality baseline lowered in the same PR. US-01 and US-06 at `/readyz` 200 is asserted in slice 2. `evidence/standinsource` and `evidence/effectsource` import adapter subpackages under the A949, A1225 and A1330 exemptions; they are not in the nine and do not move unless the Architect says so (open question 2).

## 5. What #1466 and #1504 contribute, and what is dropped

- **#1466, kept:** `platform/sourceread` as the home, `Scope` and `Provenance` validation, the closed `ReadFailure` set, the connector-side bridge. **Dropped:** the one-answer `Read`, the `Candidate` struct with named domain fields (NEU-03), the `SOURCE:` raw-code prefix (`RawCode` is diagnostic only, so no prefix is needed), and `adapters.Topology` (the pack and settings already name sources, A1250).
- **#1504, kept:** the shape of a connector-layer source behind the port. **Not decided here (open questions 4 to 6):** the per-subject `Owns` check, "any PENDING row is not determinate" and correction rows. On `main`, `readseal` already checks that the stored intent names the session's principal, and `entityread` treats more than one row as MALFORMED; this note keeps `main`'s behaviour until the Architect rules.

## 6. Open questions for the Architect

1. Subject record lists and the epoch (slice 4): do the list reads move onto `Reader` as plain records about a subject (with `Complete`), or stay on the adapter-typed ports until NEU-08 reports? Default: stay.
2. Does A1766's "evidence packages import nothing from adapters" revoke the A949, A1225 and A1330 builder exemptions (`caseread`, `standinsource`, `effectsource`), moving the builders to the composition layer? Default: the exemptions stand.
3. Candidate search: in EVD-07 (slice 3) or in NEU-03 (C1)? Default: EVD-07 defines the role-keyed signature only; C1 moves the reader.
4. Does the core need a per-subject ownership answer from the connector (#1504's `Owns`), beyond `readseal`'s check of the stored intent? Default: no new check.
5. A connector rule "any non-final row makes the subject not final": the connector's own `Final` judgement, or pack data? Default: the connector's, as A1252 note 3 rules for terminal states.
6. Correction rows (#1504): allowed as extra records, or MALFORMED as `entityread` does on `main`? Default: MALFORMED.
7. `Payload` as `json.RawMessage` replaces `map[string]any` at the port (AGENTS §7, no `any`); `layer.Observation.Payload` stays as it is. Acceptable?

## Session summary
- What changed (PR links): this section only (the design note PR); no code.
- Why: A1766 step 1.
- Risks, and how they are contained: none to running code; nothing changes on `main` until the Architect reads this and a slice merges.
- Tests added: none. Regression cases added: none. Debt entries: none. Conflicts raised: none (open questions above).

## Pre-work for the next agent
- Exact next step: wait for the Architect's reading of this note (A1766). Then step 2: close #1466 and #1504 with a link to this PR, and cut slice 1 from `main`.
- Open questions (owner): section 6 (the Architect).
- Files to read first: `services/core/evidence/portread/reader.go`, `evidence/entityread/reader.go`, `evidence/layer/classify.go`, `platform/sourceread/roles.go`.
- Do not touch: the adapter-typed ports on `main` (A1766), migration files, `tools/ci/neutrality_baseline.json` outside a slice PR.

# Session 2026-12-23 06:40 WAT · EVD-07 (A1800: the Architect's reading of this note)

The Architect read this note and approved it (A1800, 23 Dec 2026, Interim until the Steward commits it). The answers to section 6, as relayed:

1. Subject record lists and the epoch stay on the adapter-typed ports until NEU-08's audit reports (A1399).
2. The A949, A1225 and A1330 exemptions stand. A1766's "import nothing from adapters" is the end state for the new port, not a revocation of today's exemptions. `standinsource` and `effectsource` do not move now. EL files an [OPEN] to revisit them after slice 2 merges: OD-P-253, docs#424 (draft). Each exemption is deleted in the same PR as the slice that removes the import, with the neutrality baseline lowered in that PR.
3. EVD-07 defines the role-keyed candidate-search signature only. C1 moves the reader under NEU-03.
4. No new per-subject ownership check. Keep `main`'s behaviour (`readseal` checks the stored intent names the session's principal).
5. The connector's own `Final` judgement.
6. MALFORMED.
7. `json.RawMessage` at the port: yes. AGENTS §7 bans `any` in domain code.

## Session summary
- What changed (PR links): this section only (#1606); `main` merged into the branch (no rebase). The [OPEN] entry is docs#424.
- Why: A1800 records the Architect's answers; the note's defaults in section 6 all stand.
- Risks, and how they are contained: none to running code; this is a status file.
- Tests added: none. Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: close #1466 and #1504 with a link to #1606 (EL), then open slice 1 from `main`, one PR per slice.
- After slice 2 merges: IL rebuilds #1464 on the slice (not before); EL revisits OD-P-253.
- Open questions (owner): none from section 6; A1800 is to be committed by the Steward.
- Do not touch: the adapter-typed ports on `main` (A1766), the A949, A1225 and A1330 exemptions outside the slice PR that removes their import, migration files.

# Session 2026-12-23 06:00 WAT · EVD-07 (slice 1: the port in platform/sourceread, noema#1635)

## Audit (AGENTS section 3a)

| done_when item | On `main` before this PR | Missing |
|---|---|---|
| US-01 and US-06 run through the composed core with the generic N2 and N3 | the adapter-typed ports (`evidence/portread`, `evidence/caseread`) run US-01 and US-06; no generic port exists | the port (this slice); `portread` onto it (slice 2, which asserts US-01, US-06 and `/readyz` 200) |
| `/readyz` 200 | not changed by this slice | slice 2 |

Overlap (section 3b): #1548 (CAP-01) edits `evidence/layer/classify.go`, `evidence/portread/reader.go` and `evidence/standinsource/adapter.go`; #1464 edits `adapters/case.go` (not edited here; the bridge is a new file). A1800 orders slice 1 from `main`, so this PR is not stacked; the one that merges second merges the other in (#1548's `HealthOf` then reads `sourceread.FailureInvalid` through `sourceread.ErrorOf`).

## Session summary
- What changed (PR links): noema#1635. `platform/sourceread/port.go` (the port of the approved note, with A1800's answers 5 to 7 applied); `adapters/sourceread_bridge.go` (the one bridge: `(*adapters.ReadError).PortError()`, main's TIMEOUT and 429/Retry-After mapping moved there unchanged); `evidence/layer/classify.go` and `evidence/readseal/readseal.go` off `adapters`; `portread.PortScoped` (two methods in `reader.go`, which already imported `adapters`) and the `standinsource` wiring line; the neutrality baseline lowered by those two files.
- Why: A1766 step 2 and A1800 ("open slice 1 from main, one PR per slice").
- Not moved, on purpose: `evidence/epochport/epochport.go`. It is the epoch path (it adapts `portread.Reader.NextEpoch`), and A1800 answer 1 keeps the epoch on the adapter-typed port until NEU-08 reports. Its baseline entry stays. `standinsource` and `effectsource` keep their exemptions (answer 2). No candidate search (answer 3); no ownership check added (answer 4).
- Risks, and how they are contained: a change in how an adapter error classifies would change evidence statuses. Contained by `classify_test.go` (main's table and its mutants), unchanged and green through the bridge, and by the bridge's own table.
- Tests added: `platform/sourceread/port_test.go` (REQ-CTX-001, REQ-CTX-002, INV-12, INV-19); `adapters/sourceread_bridge_test.go` (REQ-CTX-002, INV-19); `evidence/layer/classify_port_test.go` (REQ-CTX-002, INV-19); `evidence/portread/portscoped_test.go` (REQ-CTX-001, INV-12, INV-21).
- Regression cases added: none (no defect).
- Debt entries: none new. `PortScoped` and the bridge are transitional and are deleted in slice 2 (design note section 4).
- Conflicts raised: none.

## Adversarial QA (AGENTS section 12)
- Red: `0240172e5` (stub port bodies, bridge returning nil, `classify.go` as on `main`); locally 7 port tests, the bridge table and `TestClassifyErrorMapsEveryPortFailure` fail. Seen failing in CI at the red head: job `tests (2)` (id 158340547217) fails `TestClassifyErrorMapsEveryPortFailure` (evidence/layer) and seven tests of `platform/sourceread`, first among them `TestAnAnswerThatBreaksAReaderRuleIsMalformedAsAWhole`.
- Hand mutants, each caught by a test (27 run, run with `go test` on the affected packages): bridge Retry-After no longer rate-limits; TIMEOUT checked after Retry-After; RawHash dropped; no nil-receiver guard (panic); an unknown adapter failure read as unavailable; classify unauthorized as malformed; classify invalid as server error; BodyOf ignores the port's hash; Check without the RecordRef rule; repeated sources allowed; observation count unchecked; any JSON value as payload; payload not validated; provenance unchecked; hash not kept on MALFORMED; repeated fill allowed; no fills allowed; scope without principal; a failure added to the closed set; `ReadError.PortError` not itself; PortScoped drops the principal; PortScoped swaps the case-list tenant; readseal drops the case-list principal; readseal invents the transaction principal; EntityReads drops the principal. One mutant survived: removing `c == nil` in `ErrorOf`, because `errors.As` never leaves a matched interface nil; the dead check was removed (`1f9d29e97`).
- Boundary and fault cases: empty answer, empty fills, repeated fill, repeated source (a correction row), extra source, another subject, bare id, id with a colon, kind with a colon, null, array, string, two objects and truncated payloads; timeout, rate-limited (with and without Retry-After, and a 503 with one), malformed bytes, not found, refused credential, unknown failure, typed nil (bare, wrapped, joined); incomplete scope (no tenant, no principal) reads nothing.
- Try to break it: a connector that returns an empty `Answer` with no error fails `Check` (MALFORMED); one that invents a failure name classifies as MALFORMED (UNKNOWN), never KNOWN; a raw code no longer steers the core's class for a port-native error (only the bridge reads it, for main's adapters). Wrong tenant or identity: the scope is the session's, copied unchanged through the shim (portscoped and readseal tests).
- `git diff --stat origin/main...HEAD`: only the paths listed in the PR plan. gitleaks over `origin/main..HEAD`: no leaks. Neutrality guard green after `--write-baseline` (two entries removed, none raised); `--base-baseline` against `main` green. Arch-lint (`tools/lint/run.py`): OK. `hard_code` packcheck: OK.
- Local runs: `go vet ./...`; `go test` of `evidence/...`, `platform/...`, `adapters/...`, `orchestrator/...`, `cmd/...`, `execution/...`, `trust/...`, `understanding/...` green, with the local Postgres that `internal/testpg` starts.

## Pre-work for the next agent
- Exact next step: after SR reads this PR and it merges, slice 2 from `main`: `evidence/portread/reader.go` onto `sourceread.Reader` with three `Target`s (destination fills two sources, A1250) and `Versions` (A1425); red first with the two-observation test and the G1 golden; delete `PortScoped` and the bridge's last user there; lower `reader.go`'s baseline entry. Then close #1466 and #1504 with a link to #1606 (A1800), if not already done.
- Open questions (owner): merge order with #1548 (the Founder); whether `Provenance.Validate`'s synthetic-label rule (carried from `adapters.Provenance` on `main`) should live in the port or stay a connector rule (the Architect; carried as on `main` meanwhile).
- Files to read first: `platform/sourceread/port.go`, `adapters/sourceread_bridge.go`, `evidence/layer/classify.go`, `evidence/portread/reader.go`.
- Do not touch: `evidence/epochport`, `evidence/portread/cases.go`, `evidence/portread/epoch.go`, `evidence/caseread` (A1800 answer 1, until NEU-08 reports); migration files.

# Session 2026-12-24 15:50 WAT · EVD-07 (slices 2 and 3, Final and Complete enforced, the composed proof; noema#1744, noema#1756, noema#1757)

## Audit (AGENTS section 3a)

| done_when item | Before | Now |
|---|---|---|
| The generic evidence port, transaction reads (A1766, A1800) | the port and its checks (slice 1, noema#1635); `portread.Reader` still read the three adapter-typed ports | `evidence/portread/transaction.go` (`TransactionReader`) over `sourceread.Reader`; `adapters/synthetic_tushe/transaction_source.go` implements it; `evidence/standinsource/adapter.go` wires it |
| The generic evidence port, version token and record lists | `Versions` (A1425) typed on the adapters; the lists on the adapters' case port | the version read is `sourceread.Versions` (`portread/versions.go`, `cmd/core/compose_versions.go`). The case lists and the epoch are slice 4: **not moved** (A1800 answer 1) |
| US-01 through the composed core | orchestrator tests with doubles; the bench stack | `cmd/core/evd07_us01_composed_test.go`: `composeEvidenceAdapters` from the bench Compose settings, the real pack, PostgreSQL, the stand-in's and the case target's own binaries; every source KNOWN and sealed. The interpretation before it and Trust's decision after it are **not** in this test: only the bench stack runs the whole turn |
| US-06 through the composed core | `adapters/outcome_e2e/us06_test.go` (its own case reader) | `cmd/core/evd07_us06_composed_test.go`: `buildExecutionSide` and `completeVerifierSeam`, the target's own binary, the shared fault plan (its hold cut from 3500 ms to 200 ms, because the workflow test environment stops a 3 s block). Receipt OUTCOME_UNKNOWN, verdict ACHIEVED by the key, one create, one case |
| `/readyz` 200 | `cmd/core/compose_full_test.go` | the same test also requires that the tenant's evidence is read through the generic reader |
| Slice 3, the search signature | nothing | `platform/sourceread/search.go`; no connector implements it (A1800 answer 3) |

**The release order holds.** The two composed test files are in noema#1744, so the same assertions run at every step. They pass on the release branch `03665efbd` without this work, on noema#1744 alone (the old connector and the old reader), on noema#1744 with noema#1756 (the new connector side, not yet wired), and on noema#1757 (the generic reader). Only noema#1757 also asserts that the generic reader is the one that answers.

Overlap (section 3b): noema#1548 (CAP-01) edits `portread/reader.go` and `standinsource/adapter.go`; noema#1742 edits `portread/epoch.go`, `epochport` and `execution/bridge/revalidate.go` (this work changes two conditions there); `cmd/core/rcv04_g2_partial_test.go` is left as the base has it: US-06 binds its own grant to its mode setting in its own file, and does nothing where the stack already did.

**An ambiguity in the item itself.** `done_when` says "the generic N2 and N3". The plan (v1.55) defines N2 only as approval evidence (TRU-15) and N3 only as delegation fields (CON-09); neither is an evidence port. A1766 and A1800 order this task as the evidence port, and that is what is built. Whether the row means the port, or also those two, is for HO and the Architect; nothing here claims TRU-15 or CON-09.

## Who uses a reading, and what each does with one that is not final or not whole

| Consumer | Behaviour |
|---|---|
| `evidence/portread/transaction.go` | KNOWN needs Final, Complete and the source's own time. A `complete` member that is not a boolean, or that disagrees with the answer, is MALFORMED |
| `outcome/verifier/read.go` | **fixed**: a page both whole and with a next page was read as VERIFIED_ABSENT or ACHIEVED; now UNKNOWN |
| `execution/bridge` (`revalidate.go` twice, `orchestration.go`) | **fixed**: the same page was a whole list; now the read is not usable |
| `evidence/effectread` | **fixed**: FOUND with no record, or ABSENT with one, is malformed |
| `cmd/core/compose_original.go`, `compose_sealedfacts.go` | **fixed**: an item that is not KNOWN gives no magnitude and no sealed fact |
| `evidence/caseread` | hands the page on; the verifier judges it |
| `evidence/portread/cases.go`, `epoch.go`, `evidence/candidates_api`, `evidence/reconciler`, `trust/reconcile/mapping`, `intakesources/lists.go`, `explanation/factsource`, `effectsource.FindEffect`, `evidence/layer.AssignStatus` | already refuse it; not changed |
| `evidence/readseal` | seals the item with its status; UNKNOWN is Trust's to handle (T9) |
| `evidence/entityread` | **open**: its reading carries neither flag; KNOWN when exactly one row answers. A change alters GW1, so it is listed, not made |
| `effectsource` `Owned()` | **open**: a list with no completeness flag. An empty one refuses; one held row is taken as the only one |
| `outcome/effectverify/decide.go` | absence rests on `AsOf` and `InFlightUntil`, not on a flag; not changed |

Final stays the connector's own judgement (A1254, A1800 answer 5). A switch timeout is final by A1254 (the timeout is the observation).

## Session summary
- What changed (PR links): noema#1744 (the reader, the search signature, the fixes above), noema#1756 (the connector side; apart because `core-frozen-diff` refuses a connector and the core in one pull request), noema#1757 (the wiring, the composed tests, this file).
- Why: `done_when`; and a target that contradicts itself could prove an absence that was not true (INV-19).
- Risks, and how they are contained: a changed payload would change digests. The connector's tests pin the literal bytes, the recorded hostility exchanges replay unchanged, no golden or recording was edited, and a one-off run (not committed) of 40,000 random answers gave the same payload bytes, hashes, labels and statuses from the old and the new reader, except the one below.
- One deliberate difference: a switch record that says it is terminal and still pending is no longer final.
- Tests added (REQ-CTX-001, REQ-CTX-002, REQ-CTX-004, REQ-VER-001, REQ-EXE-005, REQ-EXE-006; INV-04, INV-07, INV-12, INV-19; US-01, US-06, EC-E01): `transaction_test.go`, `search_test.go`, `transaction_source_test.go`, the contradiction tests of the verifier, the bridge and `effectread`, `compose_notknown_test.go`, the two composed files.
- Regression cases added: the contradictory page (verifier, bridge). Debt entries: none. Conflicts raised: none.
- Neutrality baseline: `portread/doc.go` 1 and `portread/reader.go` 20 term entries removed; none raised. The `adapters` import of `reader.go`, `cases.go`, `epoch.go` and `epochport` stays until slice 4, so no exemption was deleted.

## Adversarial QA (AGENTS section 12)
- Red, noema#1744 `0ea84020e`, read in CI (run 51602420039): `tests (0)` fails ten tests of `evidence/portread` and `TestAPageThatIsWholeAndNamesANextOneIsUnknown` (`outcome/verifier`); `tests (1)` fails `evidence/effectread` and `TestAWholeListThatNamesANextPageProvesNothing` (`execution/bridge`); `tests (2)` fails two tests of `platform/sourceread` and two of `cmd/core`, and the three release tests named below.
- Red, noema#1756 `8df8cce85` and noema#1757 `f5333742f`: seen failing locally; their CI test jobs were still queued when this was written.
- Hand mutants: 33, all built and killed: 4 of the wiring (one of them, two sources swapped, only by the builder's own test in `standinsource`, not by the composed one), 10 of the reader, 8 of the connector, 4 of the search, 1 of the bridge, 1 of the verifier, 2 of `effectread`, 2 of `cmd/core`, 1 of the version read.
- Boundary and fault cases: an empty ledger, a cut list, a missing time, a clock that jumps back, a fraction and a number over 2^53-1, a target that stops answering in the middle of a read, a refused record, a repeated, missing or extra fill, another subject's record, a request for a source this connector does not have.
- Try to break it: a source that calls a pending value final; whole with a next page; another principal's intent, another tenant's session and another principal's transaction give nothing KNOWN (composed test).
- Not run here: the G1 and GW1 stack jobs (dispatched by hand only).

## Found on the way, not changed
- A source that cannot answer has no effective time, and `evidence/reconciler` refuses such an item, so `readseal` returns an error and seals nothing. Its own comment says the snapshot is sealed with the source marked unavailable. The base does the same (the composed test was run on it). It is the safe direction, but the turn ends in an error.
- `TestRCV04AG2Partial…`, `TestSTM04A5xx…` and `TestEXE10TheRunning…` in `cmd/core` fail on the release branch `03665efbd` itself. They are fixed on `feat/EXE-18-console-handoff` (`d46b10e90`, `5dd9f5803`) and are not fixed again here (a local merge of `5dd9f5803` into this branch passes all three and the EVD-07 tests): `tests (2)` of these pull requests stays red on those three until that branch is in the release.

## Pre-work for the next agent
- Exact next step: after noema#1744, #1756 and #1757 merge in that order, slice 4: the case lists and the epoch as pack-declared list roles (NEU-08 rows 28 and 29), then delete the exemptions with their imports.
- Open questions (owner): what "N2 and N3" means in this task's row (HO, the Architect); whether `entityread` and `Owned()` get a completeness flag (HO); the unavailable-source item above (HO).
- Files to read first: `platform/sourceread/port.go`, `evidence/portread/transaction.go`, `adapters/synthetic_tushe/transaction_source.go`.
- Do not touch: `evidence/portread/epoch.go`, `cases.go` and `evidence/epochport` until noema#1742 merges.

# Session 2026-12-25 10:00 WAT · EVD-07 (what this task claims, A2120)

## Audit
| `done_when`, as A2120 reads it | On `main` | On noema#1794 | Missing |
|---|---|---|---|
| US-01 and US-06 run through the composed core with A1766's generic evidence port | no | yes: the two composed tests of slice 3 | the merge |
| `/readyz` answers 200 | yes | yes, with the port wired | the merge |

## Session summary
- What changed: this note only. The row in the plan names "N2 and N3". N2 is approval evidence (TRU-15) and N3 is delegation fields (CON-09). **EVD-07 claims neither.** The Steward corrects the row by the change request `CR-2026-12-25-a2120` (docs#433).
- Why: ruling A2120, which answers the first open question of the session before.
- Risks, and how they are contained: none. The task claims less.
- Tests added (REQ, INV, US or EC IDs): none.
- Regression cases added: none.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: **the last slice, after noema#1794 merges; its owner is HO (A2120).** The case lists (`evidence/portread/cases.go`, `evidence/caseread`) and the epoch (`evidence/portread/epoch.go`, `evidence/epochport`) move from the adapter-typed ports onto the generic port, as list roles the pack declares (NEU-08 rows 28 and 29). Then the `adapters` import exemptions go, with the imports they excuse. It is no part of this task's `done_when`.
- Open questions (owner): whether `entityread` and `Owned()` get a completeness flag (HO); a source that cannot answer ends the turn in an error instead of a sealed "unavailable" item (HO).
- Files to read first: `platform/sourceread/port.go`, `evidence/portread/transaction.go`.
- Do not touch: the four files above before noema#1794 merges.

# Session 2026-12-26 10:40 WAT · EVD-07 (slice 4, 1 of 3: the core reads record lists through the generic port, noema#1872)

## Audit (AGENTS section 3a, 3b)
| What slice 4 needs (NEU-08 rows 28 and 29, A1399, A2120) | On noema#1794 | Missing |
|---|---|---|
| A list form of the generic port | no: `Reader` answers one subject with one record per source | this pull request: `platform/sourceread/list.go` |
| The lists and the epoch read through it | no: `evidence/portread/{cases,epoch}.go` take `adapters.Case` and `adapters.CaseRecords` | this pull request: `evidence/portread/lists.go` |
| The connector answers it, and holds Outcome's reads of the case system | no: `evidence/caseread` holds both | pull request 2, in `adapters/synthetic_tushe` (A1052) |
| The composition uses it, and the typed readers and exemptions go | no | pull request 3 |

Three pull requests, because `core-frozen-diff` refuses a connector and the core in one change, as it did for slice 2. Overlap: no open branch edits these files; the branch is cut from noema#1794, whose epoch reads the pack's finished statuses (A2035).

"Roles the pack declares" is met with what a pack holds today: the list's source is one of its evidence descriptors, and the settings name which, with the kind each list is recorded under (A1250). No contract field is added.

## Session summary
- What changed: `ListRequest`, `Listed`, `List` and `Lister` in `platform/sourceread`; `ListReader` in `evidence/portread`. Nothing uses them yet.
- Why: the core must not know what a case or a complaint is (INV-14).
- Risks, and how they are contained: evidence that differs by one byte changes a hash, and a different epoch changes an idempotency key. `TestTheGenericReaderRecordsAndNamesWhatTheTypedOneDoes` drives both readers over the same generated histories and compares every recorded item, its sealed bytes and the epoch (20,000 histories run by hand; the default count in CI).
- Two answers are stricter than the typed reader's, both only for an answer no connector of ours gives: a merged second list needs a sound hash and one label on every page, not only a sound digest of them; and a time that reads as the zero instant is no time.
- Tests added: `lists_test.go`, `lists_parity_test.go`, `list_test.go` (REQ-CTX-001, REQ-CTX-007, INV-12, INV-19, INV-21, AGENT-16, EC-E16).
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## Adversarial QA (AGENTS section 12)
- Hand mutants: 46 on `lists.go`, all caught. The first run left 11 alive, so boundary tests were added and two checks that could never matter were removed; two mutants that did not compile were rewritten.
- Boundary and fault cases: empty, cut, over the limit by one byte, a repeated id, another tenant, principal or subject, a row that is null, a list, two objects or a fraction, a failed and a timed-out read, a refused record at each of the two items.
- Try to break it: the connector's word is data. It cannot widen the scope, hide a cut page, or name an epoch from a list that is not whole.

## Pre-work for the next agent
- Exact next step: pull request 2, the connector.
- Open questions (owner): none new.
- Files to read first: `evidence/portread/lists.go`.
- Do not touch: `evidence/portread/{cases,epoch}.go`, until pull request 3 removes them.

# Session 2026-12-26 11:10 WAT · EVD-07 (slice 4, 2 of 3: the connector lists its cases and answers Outcome's reads)

## Session summary
- What changed: `adapters/synthetic_tushe.CaseLists` answers the generic list port with the cases about a subject and the complaints on a case. `adapters/synthetic_tushe/targets` holds Outcome's two reads of the case system, moved here from `evidence/caseread` (A1052) with their logic and their tests unchanged but for the type names. Nothing uses them yet.
- Why a package of its own: Execution imports `synthetic_tushe`, and the import lint refuses a path from Execution to Outcome (BD-05). The first commit of this pull request had them together; the lint caught it before anything used them.
- Why: what a case and a complaint are called, and which of their fields matter, belongs to the connector (INV-14).
- Risks, and how they are contained: a changed row is a changed digest, so the tests write the rows out in full. The connector judges nothing: a record of another tenant, with no id or with an unreadable time is passed on, and the core refuses the list.
- Tests added: `case_lists_test.go` (REQ-CTX-001, INV-12, INV-19, AGENT-25). `targets/case_test.go` and `targets/attachment_test.go` are the ones of `evidence/caseread` (REQ-VER-001, INV-04, INV-07, INV-12, INV-19, AGENT-13).
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Adversarial QA (AGENTS section 12)
- Hand mutants: 17 on `case_lists.go`, all caught. The two moved readers were compared with the originals line by line: only the names of the types differ.
- Try to break it: two lists under one source and one kind are refused, because which was asked for cannot be told; a request for another source or kind reads nothing.

## Pre-work for the next agent
- Exact next step: pull request 3, the switch in the composition, which removes `evidence/caseread`, the typed readers and the two exemptions.
- Open questions (owner): none new.
- Files to read first: `adapters/synthetic_tushe/case_lists.go`.
- Do not touch: `evidence/caseread`, until pull request 3 removes it.

# Session 2026-12-26 11:55 WAT · EVD-07 (slice 4, 3 of 3: the switch)

## Audit before building

| What the slice asks for | On the base (noema#1873) | Built here |
|---|---|---|
| Evidence, the Interpreter's epoch and Outcome read the case system through the connector | no: `cmd/core` built the typed readers through `evidence/caseread` | `standinsource.OpenRecords` gives the generic list port and Outcome's two readers |
| The typed readers go | no | `evidence/caseread`, `portread.Reader`, `PortScoped`, `ReadCases` and the typed `NextEpoch` are deleted |
| The import exemptions go | two for `evidence/caseread`, four baselined imports | two removed, one added for the builder's new package path; the four baselined imports of `portread` and `epochport` are gone |

Overlap: noema#1846 (G2) adds the constant `MatterColumn` to `portread/cases.go`, which this change deletes, and reads the stored rows by it. The rows are unchanged, so the meanings agree: whichever merges second keeps the constant in `matterreason.go`. noema#1817 and noema#1822 (G2) touch `readseal.go`, `portread/reader.go` and `compose_verifier.go` in other lines.

## Session summary
- What changed: see the table. `readseal`'s port method is now `ReadLists`.
- Why: the evidence layer and the core no longer know what a case or a complaint is (INV-14, A1399).
- Risks, and how they are contained: the bytes sealed as evidence and the epoch must not change. The parity test of noema#1872 compared both readers on 20,000 generated histories before the typed one was deleted. The typed reader's own tests now run against the generic reader over the real connector.
- **Two changes of behaviour, both stricter.** (1) The epoch setup needs `NOEMA_EVIDENCE_SOURCE_CASE` and `NOEMA_EVIDENCE_CASE_KIND`; without them the Interpreter is a named gap, where it used to read a list nobody had named (AGENT-16). `deploy/compose/bench-stack.yml` sets both already. (2) A case list and a complaint list configured with the same source and the same kind are refused when the adapter is built; the composition then names the source settings.
- Tests added: `TestTheListTheEpochIsReadFromIsNamedBySettings` (red first), `standinsource/records_test.go`, `TestTwoListsUnderOneNameAreRefused` (REQ-CTX-001, REQ-VER-001, INV-04, INV-19, AGENT-13, AGENT-16).
- Tests changed: the typed reader's tests build the generic reader. "No case port" and "no records port" are one case now, "no list source", because the reader has one source. The epoch in a row is compared as the number the connector wrote. With no setting, six are named and not four. The parity test goes with the reader it compared against, and `PortScoped`'s equality test with `PortScoped`.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## Adversarial QA (AGENTS section 12)
- Hand mutants: 20 on the builder and 8 on the epoch setup, all caught (two of the 20 by the compiler). One on the epoch setup lived at first, because the test server echoed the subject it was asked for; it now names its own.
- Try to break it: a token file or a URL that cannot be used is an error with no value in it; a list nobody named is never read; the four reads are GETs.

## Pre-work for the next agent
- Exact next step: none for EVD-07 once this merges. The candidate search (`candidates_api`) and `execution/bridge` are the last two typed imports; the first is NEU-03.
- Open questions (owner): none new.
- Files to read first: `evidence/standinsource/adapter.go`.
- Do not touch: nothing held.

# Session 2026-12-26 20:00 WAT · EVD-07 (EXE-05's readers by archetype, met by slice 4)

## Session summary
- What changed: release C brings EXE-05 (A1949), which finds each write's reader by the archetype the pack binds and adds the reader of logged references. Slice 4 had moved the two older readers out of `evidence/caseread`. Both hold: the verifier picks by archetype, and all three readers are in `adapters/synthetic_tushe/targets`, given by `standinsource.RecordSystem`.
- Taken out: `EnvVerifierRecordCapability` and `packOutcomes.readers`, which A1949 replaced. `evidence/caseread` stays removed.
- Tests: EXE-05's reader tests moved with the reader, and its composition tests build from the record system. No assertion is weakened: the reader of an opened target is now checked against the real type, not a stub.
- Neutrality: the baseline only falls.
- Debt entries: none. Conflicts raised: none.
