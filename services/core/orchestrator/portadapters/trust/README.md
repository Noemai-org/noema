# services/core/orchestrator/portadapters/trust

Date: 2026-12-06 · Status: built and composed in cmd/core; each intake adapter has its own section below

## What this is for

The adapters between the orchestrator and Trust (package `trustport`). The Trust intake (gates T1 to T15) asks small ports for the facts it needs; each adapter here answers one of them from a real source (the Record, Postgres as the tenant's own login, the verified pack). It also holds the Recorder adapter that writes the Decision Record and grants, the Planner, the route decider and the freeze row. Every adapter is its own PR and its own section below.

## Tasks and requirements

- TRU-02 – Gate order T1 to T15 with evaluation trace – Done per tasks.csv. TRU-13 – Basis binding – Done per tasks.csv. STM-01 – Investigation projection – Done per tasks.csv.
- TRU-07 – Confirmation contract – In progress (blocked=true). TRU-12 – Mode 2-compatible Trust interface – In progress. TRU-10 – Disposition and action decision linkage – In progress. TRU-08 – Policy publication... – In progress (blocked=true). All per tasks.csv.
- TRU-11 – Tenant rate limits – Backlog. TRU-14 – The TRUST_REFUSED Record event – Backlog (blocked=true). TRU-04 – Three-layer authority; ownership – In progress (blocked=true). EXP-01 – Template-only explanations – In progress (blocked=true). RES-02 is cited by the freeze row (not looked up in tasks.csv). All per tasks.csv.
- REQ-TRU-001..012, REQ-CTX-003, REQ-CTX-004, REQ-AUD-001, REQ-RCV-003, REQ-RES-002; INV-03, INV-11, INV-12, INV-16, INV-17, INV-19; EC-E16.

## What is done

- Files: `port.go` (the adapter of `intake`), `evidence.go`, `evidence_sealed.go`, `profiles.go`, `candidates.go`, `confirmations.go`, `dispatches.go`, `dispositions.go`, `intents.go`, `killswitch.go`, `rates.go`, `planner.go`, `recorder.go`, `recorder_facts.go`, `stepfacts.go`, `freeze_row.go`, `routedecider.go`, `routehandoff.go`, `routescopes.go`, `writerule.go`, `writes.go`, `clarify_history.go`, with a test file for most.
- `recorded_choice.go` (`ClarifyHistory.Chose`, A1969): whether a person's own recorded answer chose the reference of an intent version, read from the Record.
- Children: [`ownership`](ownership/README.md), [`reconciler`](reconciler/README.md), [`intakesources`](intakesources/README.md), [`ranker`](ranker/README.md), [`labeller`](labeller/README.md). Production wiring is in `cmd/core/compose_trust_wiring.go` and related `compose_*.go` files.

## What is not done

- TRU-23: `ConfirmationDeps.Standing` (optional) makes `ConfirmationPath.Status` show the approver's and the initiating principal's authority in force before it answers Given (`confirmations_standing.go`); a refusal is `intake.ConfirmationRefused` with `RefusalReason` APPROVER_NOT_ELIGIBLE, which the Recorder writes as the `refusal_reason` of SECURITY_EVENT CONFIRMATION_REFUSED. No production source is composed (`status/TRU-23.md`).
- The candidate Ranker and Labeller exist as children (`ranker/`, `labeller/`), but no non-test code outside them imports them and no composition step was found, so the Candidates adapter is not wired into `cmd/core`. The Reader's state was not re-checked (see the Candidates section at the end).
- Old open item: the sealed snapshot does not name its intent (a migration and contract change proposed in `status/TRU-07-evidence.md`).
- TRU-14 handoffs and TRUST_REFUSED event are Backlog per tasks.csv.
- `refusals.go` (`RefusalAdapter`, A2156) records a refusal with no admitted intent in one transaction with its count, and closes ended periods (`SweepDue`). If the count fails, the refusal is written on its own. `Port.Decide` uses it for a reference that names no intent and still returns the same error.

## Blockers and constraints

- Tier 1 paths per AGENTS.md section 11 include `trust/`, `contracts/`, `packs/`; this folder is `orchestrator/portadapters/trust`, which `.github/CODEOWNERS` does not list (only `/services/core/trust/` is), but a PR that touches Trust's own package is Tier 1.
- The Record comes first: if the append fails nothing is dispatched (EC-E16). No model in Trust (INV-01). A confirmation is spent only by the Writer and the database's single-use constraint (INV-17). Errors carry no tenant, evidence id or row text (AGENT-13). No setting has a code default (AGENT-16).
- No industry or country term in core (INV-14).

## What it needs

- Per-tenant `trust_rw` and `record_read` pools; the verified pack; the confirmation store (`../trustpg2`); settings such as `NOEMA_TRUST_DB_TIMEOUT_MS` set by the composition.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust (intake and decide) | the intake these adapters serve | [services/core/trust](../../../trust) |
| orchestrator | the package whose ports these adapters fill | [services/core/orchestrator](../..) |
| trustpack | pack-data adapters | [services/core/orchestrator/portadapters/trustpack](../trustpack) |
| trustpg | Postgres readers | [services/core/orchestrator/portadapters/trustpg](../trustpg) |
| trustpg2 | confirmation and clarification store | [services/core/orchestrator/portadapters/trustpg2](../trustpg2) |
| migrations | tables read and written | [services/core/migrations](../../../migrations) |
| packs | pack data | [packs](../../../../../packs) |
| cmd/core | composition root | [services/core/cmd/core](../../../cmd/core) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |
| `arch-lint.yml` workflow | CI check of the import boundaries (SoT section 51) | [.github/workflows/arch-lint.yml](../../../../../.github/workflows/arch-lint.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/portadapters/trust/`. Also `make test` (Makefile: `cd services/core && go test ./...`); CI runs the core tests with `-race` in `.github/workflows/core.yml`. Evidence database tests need PostgreSQL (`NOEMA_TEST_DATABASE_URL`, or a local server); the Candidates tests need none. Before pushing a migration, the lesson in AGENTS.md section 15 adds `cd services/core && go test -run TestEveryTenantTable ./platform/db`.

## Sources and gaps

- Read: old README, the former `README-candidates.md` (now folded in at the end, A973), file headers, `cmd/core` composition search.
- Contradictions found and corrected above: freeze permission and write rule are no longer missing.

## Earlier notes (kept from earlier sessions)

The adapters between the orchestrator and Trust (package `trustport`). Each adapter of the Trust intake (T7 to T15) is its own pull request in this package (ruling A329, interim). Add a section for yours below; do not rewrite another's.

### Rates: a person's hourly rate for a write (TRU-11, 24 Dec 2026; REQ-TRU-012; A648, A1675, A1726, A1968)

- **What it does.** Every write is held to the hourly rate that its capability's descriptor declares (`limits.rate_per_principal_per_hour`, pack data). Example: the pack declares five an hour, so a person's sixth write of that capability in the hour is REJECT `RATE_LIMITED`, with no grant. A read is never limited. A capability that declares no rate is not limited.
- **T11's check.** `Rates.Exceeded` counts the grants Trust issued to the principal for the capability in the last hour, on the database clock, as the tenant's own `trust_rw` login. The limit comes from the pack of the session's tenant (`TenantRateLimits.RateOf`, A1161). `cmd/core` passes its pack router, and `OnePackLimits` serves a single-pack composition. A limit or a count that cannot be read ends T11 in UNKNOWN; it is never "not over the rate".
- **The hard limit (A1675).** `RecorderAdapter.Record` takes `pg_advisory_xact_lock`, keyed by the tenant, the principal and the capability (`rateLockName`), in the transaction that issues the grants, before the Writer runs. It counts again after the Writer (`holdRates`, `withinRates`). Past the rate it rolls everything back with `ErrRateLimited`, and the intake answers the same REJECT `RATE_LIMITED` (`trust/intake/over_rate.go`). `RecorderConfig.RateLimits` is required.
- **A handoff is never blocked (A1968).** A step of the pack's handoff plan is not asked about at T11 and is neither locked nor counted at the grant issue. The Writer issues no grant for such a step without the ESCALATE disposition it follows. The same step recorded twice at once is one decision and one grant.
- **A retry is not a new write (A662, DEBT-59).** T11's count leaves out the grants of the decision stored for the asking evaluation's own input (the intent, its hash and the evidence snapshot, A186), so a retry of a stored ALLOW returns that ALLOW. The grant issue counts them all, so another grant of the same input is still refused past the rate.
- There is no tenant-wide limit (A648; OD-P-104 is open). The rate of an agent is BEN-39's (noema#1590).
- Tests: `recorder_rate_test.go` and `rates_tenant_test.go` (no database); `rates_test.go`, `recorder_rate_db_test.go` and `person_rate_db_test.go` (PostgreSQL); `trust/intake/rate_limited_test.go`; `cmd/core/wire_trust_rates_test.go`.

### PackProfiles (the `SourceProfiles` of the Evidence adapter; TRU-07, C2)

`PackProfiles` implements `SourceProfiles` over the pack's data. REQ-TRU-001, REQ-CTX-003, REQ-NFR-002; INV-14, INV-16, INV-23; AGENT-13, AGENT-16.

`NewPackProfiles(nodes, profiles)` takes the pack's `intent_nodes` and `trust_profiles` (decoded through the generated contract types) and `SourceRules(ctx, tenantID, intentNode)` answers the governing profile's `evidence_required` and `max_evidence_age_seconds` as a copy. No node, profile or source ID and no number is written in the code; the pack is the same for every tenant and `tenantID` is only checked to be a tenant.

| Case | Answer |
|---|---|
| Node with a profile | its rules, as a copy |
| Unknown node, empty node, node with no `trust_profile` | `ErrProfileNotFound` (never an empty rule set) |
| Zero value | `ErrConfig` |
| Tenant ID not of the shape `ten_...` | `ErrSession` |
| Context done | its own error |
| Build: no node; a node or profile with no ID or repeated; a node naming a missing profile; age limit below 1; no required source, an empty or a repeated one | `ErrProfilesData` (the whole pack, at the build) |

Errors name the rule, never a node, a profile or a source (AGENT-13). **Open:** a profile that requires no source is refused (safer reading; the schema allows it); the pack is decoded once by `trustpack.LoadPack` and once for this adapter unless EL exposes the two slices from `trustpack.Pack`.

**For the composition (EL):** `trustport.NewPackProfiles(doc.IntentNodes, doc.TrustProfiles)` with `doc` a `contracts.PackV1`; pass it to `NewEvidence`.

**Tests.** `profiles_test.go` (no database; every helper starts with `spr`), including the real the repository's pack file under `packs/` against an independent reader of the file.

### Evidence (the intake's T9 read; A329, C2)

`Evidence` implements `intake.Evidence`. REQ-TRU-001, REQ-TRU-002 (T9), REQ-TRU-003, REQ-CTX-003, REQ-CTX-004, REQ-NFR-002; INV-11, INV-16, INV-17, INV-19, INV-23; AGENT-13, AGENT-16.

`SnapshotFreshness(ctx, tenantID, snapshotID)` reads the sealed snapshot the orchestrator named, as the tenant's own `trust_rw` login, and returns per item the freshness the Decision Record keeps (evidence id, effective_at, source, age, effective limit, who set it) and the stored fact status. It reads what was sealed and verified. The freshness and the status are the stored columns and need no payload; the binding value (below) needs the payloads, read by the facts source.

**The two evidence values of the answer (A365, refined; A435).** The answer's `EvidenceSetHash` is the snapshot's OWN set hash (over the evidence IDs and payload hashes), as stored and as `intact` verifies it: the Decision Record and the grant keep it. The answer's `ConfirmationBindingEvidenceHash` is the CONTENT digest of the items (`snapshot.ContentHash`: sorted source, source record ID, FACTS DIGEST and the item's status, no evidence ID), which only the confirmation binding uses (the contract field is still named `evidence_set_hash`). An item's facts digest (`snapshot.FactsDigest`) is the digest of its MAPPED, NORMALIZED facts: `ItemFacts.Facts` (the Reconciler, `evidence/reconciler`) reads the item's stored payload as the tenant, verifies it against the item's payload hash, and applies the evidence mapping the Reconciler classifies with; there is no second mapping. The raw payload hash is not bound: two reads of unchanged evidence can differ in a volatile or unmapped field. A re-read of unchanged facts under new evidence IDs gives the same value; a changed mapped fact (the status the Reconciler gives the row, the entity or a field) or a changed item status gives another. Only what the pack's mapping maps is bound (the evidence the decision rests on); a payload field the mapping does not look at is not. Fail closed: an item with no source record ID, whose payload cannot be read or is not the sealed one (also a tampered one), that the mapping cannot use, or whose facts cannot be digested makes the snapshot unusable as evidence (`ErrSnapshotNotIntact`, the cause behind the fixed text); no payload is read for a snapshot that did not verify. `NewEvidence` takes the facts source (a missing one is `ErrConfig`).

| Step | Rule | Refusal |
|---|---|---|
| Wiring | reader, profile source and clock set; the reader has a login source and a timeout from configuration (`NOEMA_TRUST_DB_TIMEOUT_MS`); no default (AGENT-16) | `ErrConfig` |
| Call | tenant ID of the shape `ten_...`; context with a deadline | `ErrSession`, `ErrEvidenceNoDeadline` |
| Snapshot ID | `evs_` and 2 to 32 letters or digits, checked before the database is asked | `ErrSnapshotNotFound` |
| Read | one read-only, repeatable-read transaction of the tenant's own login, ended by rollback: the snapshot (`context_snapshot`), its items (`evidence_item`) and the latest intent of its correlation (`admitted_intent`) are one view. The database binds the tenant (row-level security); the queries also name it | `ErrSnapshotNotFound` (absent and another tenant's are one answer, in value and in text), `ErrSnapshotStore` (cause kept for `errors.Is`, text hidden) |
| Intact | the ids are sorted and unique; each id has exactly one item, of the snapshot's own correlation; `snapshot.SetHash` over the (id, payload hash) pairs equals the stored hash; the answer is for the tenant and snapshot asked | `ErrSnapshotNotIntact` |
| Items | every item has one of the eight fact statuses, a source, a source limit of at least 1 second, a read time not after the evaluation (no negative age) and an effective time | `ErrSnapshotNotIntact`, answer empty |
| Intent | the snapshot does not name its intent (see Open). It is attributed to the correlation's latest intent only if that intent was admitted no later than every item was read | `ErrSnapshotIntent` |
| Rules | the profile's `max_evidence_age_seconds` (at least 1) and `evidence_required`, asked for the tenant and the intent's node through `SourceProfiles` | `ErrSourceRules` |

**Freshness.** Age is whole seconds from `read_at` to the injected clock's now, rounded up, so `age > limit` is exactly "older than the limit" (the status function's rule). The limit is `min(source limit, profile cap)` (INV-23): `SOURCE` on a tie, `TRUST_PROFILE` when the profile is strictly stricter. `PROFILE_OVERRIDE` is never produced: no data carries a per-source override.

**RequiredUnavailable** is true when a source the profile requires has no item at all in the snapshot. An item with status UNAVAILABLE is reported by its status; T9 handles both.

**Errors** carry no tenant, evidence identifier or row text (AGENT-13). On any error the answer is empty and T9 ends UNKNOWN.

**For the composition (EL, `wire_trust.go`).** Give `SealedSnapshots` a `SnapshotLogins` that returns each tenant's own `trust_rw` pool (`*pgxpool.Pool` is a `SnapshotTx`) and refuses an unknown tenant, with `NOEMA_TRUST_DB_TIMEOUT_MS`; give `NewEvidence` the Reconciler as its `ItemFacts` (the same `reconciler.Reconciler` that `Reconciler` T10 uses, built over the Trust login's payload reader of `cmd/core`) and a `SourceProfiles` that reads the pack's trust profile by intent node (data, never code) and the system clock. There is no new setting.

**Open.**
- The sealed snapshot (`context_snapshot`, `CONTEXT_SNAPSHOT_SEALED`) records its correlation and not its intent. The intent rule above is the strictest one that needs no schema change; its residual is a version admitted between the intent read and the first evidence read, and it compares the database clock (`admitted_intent.created_at`) with the application clock (`read_at`). The fix is to record `intent_id@version` in the snapshot (a migration and a contract change, AGENT-15): proposed as a debt entry in `status/TRU-07-evidence.md`.
- The payload body is re-hashed against `payload_hash` by the facts source (`payloadread`) for the binding value; the nightly `evidence_verify` recompute covers items against snapshots.

**Tests.** `go test ./orchestrator/portadapters/trust/` from `services/core/`. `evidence_test.go` needs no database (a fake reader, a recording transaction). `evidence_db_test.go` needs PostgreSQL (`NOEMA_TEST_DATABASE_URL`, or a local server). Every helper of the Evidence tests starts with `evd` so that the other adapters' tests cannot collide with it. `evidence_intent_db_test.go` (DEBT-52) holds the intent read (`ORDER BY version DESC LIMIT 1` per correlation) to the database; `reconciler/readers_agree_db_test.go` asserts that this reader and the Reconciler's `Store` return the same sealed snapshot.

### Intents: the capability an intent asks for (A370, TRU-02)

`StoredIntents.Get` sets `intake.AdmittedIntent.RequestedCapability`: the value of the node's capability slot, read from the stored document with the pack. The slot is the one the pack declares as a Reference with `references: capability` (the core names no slot, INV-14). None present, or one that says ABSENT, is empty; a slot that is present and cannot be read as one capability (not a Reference, an empty or non-string value, a status that is not RESOLVED or ABSENT) is `ErrStoredIntent`, never "none"; the same value in two slots is that value, two different values are `ErrStoredIntent`. Whether the capability is registered or prohibited is T4's question (`trustpack.Capabilities.Requested`). `Verify` compares the field with the stored one. Tests: `intents_capability_test.go` (real PostgreSQL).

### Recorder (the intake's T15 write; TRU-12)

`RecorderAdapter` implements `intake.Recorder`: it writes the Decision Record, the grants and their events with `recorder.Writer` in one transaction it opens and commits. REQ-TRU-009, REQ-AUD-001; INV-03, INV-16, INV-17; EC-E16.

It serves every outcome (A456, interim, relayed, not yet committed): an ALLOW needs its plan hash and carries one grant per write step; a REJECT, CONFIRM or UNKNOWN has no plan hash and no step, so no grant (a step, a plan hash or a confirmation request on another outcome is refused before the transaction). A CONFIRM may carry the new confirmation request, which the Writer records with it and whose ID comes back as `ConfirmationRequestID`. The decision ID is returned for every outcome.

`SealedFacts` is the production `RecordFactSource`. It reads the evidence set hash from the SEALED SNAPSHOT of the evaluation (the snapshot named in the evaluation's own basis, read as the request's tenant through `SnapshotReader`), re-checks it is intact and of the evaluation's own correlation (equal, else `ErrSnapshotNotIntact`), takes the policy from the manifest-verified pack passed in (it must be a policy the evaluation used) and asks a `StepFactSource` for each step's target versions and freeze permission. A `RecordRequest` has no field that can set the evidence hash or a target version, and a test fails if one is added.

The confirmation spend is the writer's and the database's, not a second path in this adapter: the adapter only passes the confirmation event and plan hash on, and `recorder.Writer` and the database's single-use constraint spend it (INV-17).

**StepFactSource (EXP-01; A550, A556, A706, A710).** `SealedSteps` is the production `StepFactSource`. Its version part, `TargetVersions`, takes the one item of the sealed snapshot whose source the pack's evidence mapping declares in `target_versions` (`fin.map.v1@3`) and whose source record is the id of the step's target, requires it KNOWN, reads its payload as the snapshot's tenant through the payload port (verified against the item's hash), and takes the token the mapping names, only from a payload marked `complete`. No item, two items, an item that is not KNOWN, a payload that is not the sealed one, an incomplete read, no token, a snapshot that is not intact, or a target that is not a resource reference is `ErrStepVersion` with no version. The token is never read from the request (INV-17).

**The freeze row of a decision (RES-02, RES-04; REQ-RES-002, INV-20; 2026-12-23).** `freeze_pending.go`: when T10 finds a contradiction (cause CONTRADICTION) or a confirmed compensation (cause REVERSAL, A794) of the intent's target, the Writer appends `CONTRADICTION_FREEZE_SET` in the decision's own transaction, after `STATE_RECONCILED` and before `DECISION_MADE`. `PendingFreeze` holds the target with the lock `RecordFreezeCleared` takes, reads that target's freeze rows through its Record read login (`record_read_freezes_t`, migration 0125, DEBT-60), and writes nothing while a row of the same cause is open. After an operator cleared a compensation's freeze, a new row is written only when the content of the evidence differs from the content the cleared row names (`evidence_content_hash`, A1966); a content that is not known freezes again. If the Record cannot answer, or the freeze rows are not wired, the decision is not recorded and the evaluation ends in UNKNOWN. Example: a second question about the same contradicted payment records a second decision and no second row. Tests: `freeze_decision_db_test.go`, `cmd/core/compose_freeze_test.go`.

**Freeze permission (reconciled 2026-12-06).** `freeze_row.go` (RES-02) now holds the Record side of the freeze row, and `cmd/core/compose_recorder_facts.go` builds `NewFreezeRow` and `NewSealedSteps` from it. The text that stood here ("noema#958 open", "every write step is refused") is out of date; whether every case now yields a Permission is not re-checked. Tests: `stepfacts_test.go` (no database; every helper starts with `svf`; it loads the pack's real mapping).

### Writes (the intake's T3; STM-01 follow-up, ruling A342 relayed, not committed)

`Writes` implements `intake.Writes`. REQ-TRU-002, REQ-NFR-002; INV-01, INV-14. Built from two parts, each behind a consumer-side interface.

| Question | Source | Answer |
|---|---|---|
| `Enabled(tenant)` | `WritesSwitch`, the `*KillSwitch` of `NewKillSwitch` (the tenant's `tenant.kill_switch`, read as the tenant's own `trust_rw` login) | true only when the switch says true without an error; any error is false with that error |
| `NeedsWrite(intent)` | `WriteRule.MayWrite(intent node)`, the pack's answer as data (never a literal in core, INV-14) | the rule's answer; no node, no answer (`ErrNoWriteAnswer`), a failing rule and a done context are false with an error |

`NewWrites(sw, rule)` is `ErrConfig` without either part. **The pack rule (reconciled 2026-12-06).** `writerule.go` is the production `WriteRule` over the pack's `write_when` predicate, and `cmd/core/compose_writes.go` builds it with `NewPackWriteRule`. The earlier text saying the pack carried no field for it is out of date.

**Tests.** `writes_test.go`; `Enabled` runs on real PostgreSQL, `NeedsWrite` on a table-backed `WriteRule` double (a data double of the consumer-side port, not a failure mode).

### Candidates: the intake's T7 read (A329, C2; folded in from the former `README-candidates.md`, A973)

**Reconciled 2026-12-06 (A973).** The text below was written on 2026-11-18 and is kept as written, except that its status line is no longer current. Since then `ranker/` and `labeller/` exist as child packages (see their READMEs), but no non-test code outside them imports them and no composition step was found, so the adapter is still not wired into `cmd/core`. The claim that the candidates Reader is not built (`evidence/candidates_api` is `doc.go` only) was not re-checked in this pass. The adapter's own pull request was noema#741; whether it merged was not checked either.

Date: 2026-11-18 · Owner: Core Engineer 2 (C2) · Task: TRU-04 (closest row; branch TRU-07-intake-candidates) · Status: built, not yet merged (noema#741) · All data is SYNTHETIC.

**What it does.** `trustport.Candidates` implements `intake.Candidates`, the T7 read of the Trust intake (PERD 23.3, ruling A329). For an intent whose reference slot is not resolved it reads the candidates through the principal-scoped candidates read (`candidates-request.v2` and `candidates-response.v3`, REQ-CTX-006; every field is found by the `source_role` the pack gives it, A1108) as the session's tenant and principal, has them scored and labelled by two ports, and answers them with the pack's disambiguation data. It decides nothing: Trust sorts, floors and asks (INV-01).

**REQs.** REQ-CTX-006, REQ-AMB-002, REQ-AMB-003, REQ-AMB-004, REQ-TRU-002, REQ-TRU-003, REQ-NFR-002. **SoT.** INV-01, INV-11, INV-12, INV-14, INV-16, INV-21, AGENT-13, AGENT-16.

#### Parts (all passed to `NewCandidates`; none has a default)

| Part | What it is | Real one |
|---|---|---|
| `Intents` | the stored intent, as the adapter's tenant | `intentstore.Reader` |
| `Reader` | the candidates read, in the contract's types | not built: `evidence/candidates_api` is empty (`doc.go` only); the orchestrator area may not import `adapters` |
| `Ranker` | one score per candidate, basis points | not built: the ranking of REQ-AMB-003 is Python, in the model service |
| `Labeller` | `Display` and the askable attributes, from the pack's templates | not built (EL's); the pack now declares the options key, the display template and the attribute order on the investigate node (A555, noema#916) |
| `Nodes` | the pack's data by intent node: slot names, resource kind, raw bound, tolerances, `intake.Disambiguation` (floor in basis points) | the composition fills it from the pack |

Until `Reader`, `Ranker` and `Labeller` exist the adapter cannot be wired into `cmd/core`.

#### Rules, and what refuses

| Rule | Refusal |
|---|---|
| zero value, a missing part, pack data below a platform ceiling or floor, a bound over the contract's | `ErrConfig` |
| the context has a deadline | `ErrCandidatesDeadline` |
| tenant and principal are set and of the contract's shape (INV-12) | `ErrSession` |
| the session's tenant is the adapter's (INV-11) | `ErrCandidatesTenant` |
| the admitted intent, and the stored one, are the session's tenant and principal, and agree on ID, version, node and correlation; the document names exactly the session's principal | `ErrCandidatesIntent` (one answer for not found, not owned, store failure and unusable document, REQ-TRU-003) |
| the node has candidate data in the pack and its reference slot is not resolved | `ErrCandidatesNotNeeded` |
| the intent gives a time window of two UTC instants | `ErrCandidatesNoWindow`: nothing is read (REQ-AMB-002) |
| a slot that is not what its type says (an amount that is not a whole positive number, text that is too long) | `ErrCandidatesIntent` |
| the read fails | `ErrCandidatesRead`, the cause behind it |
| the answer is for this tenant and correlation, within the pack's raw bound, each candidate of the contract's shape and the pack's resource kind, none twice | `ErrBadAnswer`, the whole answer |
| one score per candidate, 0 to 10000; a label not empty, within the pack's digit run, with only listed attributes, never the resource's reference or the candidate id | `ErrBadAnswer`; a port that fails is `ErrCandidatesRank` |

**The search.** The request is the session's tenant and principal, the stored intent's correlation, the pack's resource kind, the intent's window widened by the pack's time tolerance, and, when the intent has an amount in a contract currency, the amount widened outward (rounded up) by the pack's tolerance. The customer's words are never in the query (REQ-CTX-007); only the ranker sees them, bounded to 64 characters.

**Error text.** Fixed. It never carries a row, another principal's ID, a word of the customer or the cause's text (AGENT-13); the cause is reachable with `errors.Is`. An error is never an empty list; an empty valid answer returns no candidates with the pack's data, and the intake turns it into ESCALATE.

**Names.** Everything is prefixed `Candidate` or `ErrCandidates` so that the other adapters of this package (Evidence, Reconciler, A329) do not collide.

#### Not here

No Record event (the intake records the decision). No ranking, no labelling, no pack reading. No DB test: the only database component is `intentstore.Reader`, tested in its package.

#### Tests

`go test -race ./orchestrator/portadapters/trust/` from `services/core/`. No database. The test world is a candidate reader that scopes its rows by the request's tenant and principal; its faults are a context that really expires and answers that really are out of contract.

### The plan's path (PLN-03)

`PlannerAdapter.Plan` returns, beside the plan and its hash, the path it took (`intake.PlanPath`): the graph's ID and version, the intent node, each step's node and the declared edges that admitted it. A root has no edge; a continuation's step names the edge from the step that has run. The path is not part of `plan.v1`, so the plan hash is unchanged. T15 passes it on, and `RecorderAdapter` gives it to the Writer, which records it as `PLAN_CREATED` (REQ-AG-003, A1956). An ALLOW with a write step and no path is `ErrRecordRequest`: nothing is recorded and nothing is granted.

Example: a plan of two steps, `a` then `b`, with the declared edge `b` depends on `a`, gives `Nodes: [a, b]` and one edge `{Step: 1, DependsOn: a, Node: b}`.
