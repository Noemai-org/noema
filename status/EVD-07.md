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
