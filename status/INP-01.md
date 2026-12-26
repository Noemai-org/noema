# Status · INP-01 · conversation continuity (design note)

Updated 2026-11-26 (EL's CHANGES NEEDED at `e10b29b9` answered, then A712 applied; the sessions are at the end) · Author: Core Engineer 2 (C2) · State: DESIGN NOTE ONLY. No code, no test, no contract change in this change. The decisions in it come from the Architect's rulings A320, A404, A666, A680 and A712 (below). Points 1 to 5 are ruled; the safer defaults of points 6 and 7 stand (A712: "The other safer defaults stand"). The slot-inheritance proposal (once design 8) was **rejected by A712** (OD-P-125) and is removed.

## Task card

- **Task:** INP-01. **Owner:** C2 + AG. **Week/date in `tasks.csv`:** 5 / 2026-11-18. **Needs:** UND-04 (the Interpreter and its port adapter: #661 and the core Interpreter are merged).
- **Done when (plan):** the PUS-08 case passes; only the latest version is used by the decision.
- **PERD REQ:** REQ-INP-004 (conversation continuity), REQ-INT-004 (versioning and supersession); dependency REQ-AMB-006. **SoT:** the Intent Object versioning in SoT §43.1 (as REQ-INT-004 cites it), INV-03, INV-17 (no stale grant).
- **Tests the PERD names:** US-11, EC-C03, EC-C01, EC-C02, PUS-08, and a property test for REQ-INT-004.
- **Allowlist (proposed):** `services/core/orchestrator/` (the turn routing for a follow-up), `services/core/understanding/` (version N+1 and `supersedes`), `services/core/understanding/intentstore` or the admitted-intent store (the optimistic lock), the edge's conversation route (`cmd/core/conversations.go`), their READMEs and this file. Nothing in `contracts/`, trust, execution or outcome internals; where those must change, the change is a separate task.

## What the requirements say

- **REQ-INP-004.** A follow-up (a clarification answer, a contradiction or a new request) is bound to the open investigation by `conversation_ref`, and is accepted only if the authenticated principal equals the investigation's principal. Understanding compiles the turn **in the context of the open Intent Object** and emits version N+1 with `supersedes`. A principal mismatch is treated as not found and raises a security event. An investigation in a terminal state starts a new one that links the old one `[REC]`. Audit event: `INVESTIGATION_RESUMED`. Acceptance: a resumed decision uses only evidence read after the resume (US-11).
- **REQ-INT-004.** Every change of meaning produces a new version with `supersedes`. Admitted versions are immutable. Only the latest admitted version may be evaluated. Version N+1 voids any decision, grant or confirmation tied to N (`INTENT_SUPERSEDED`). A concurrent supersession of the same version is resolved by optimistic locking on `(intent_id, version)`; the loser is recompiled. Audit: `INTENT_ADMITTED` (N+1) and `GRANT_VOIDED` (reason `INTENT_SUPERSEDED`). Acceptance: no grant is spent whose `intent_hash` is not the latest admitted version's hash; the Record links every version.
- **PUS-08.** "It was 50k, not 20k": the flag `CONTRADICTS_PRIOR_TURN` is raised, a new version supersedes the old, candidates are recomputed, and the decision uses only the latest version.

## What is on `main` today (re-read 23 Nov 2026 at `cca1ff55`; first read at `af7b6fde`, 17 Nov)

| Piece | State |
|---|---|
| Version storage | `migrations/0026_admitted_intent.sql`: primary key `(tenant_id, intent_id, version)`, a check that version 1 has no `supersedes` and a later version has one, and a foreign key from `prev_version` to the same intent. So the store already **refuses a gap and a second version N+1 with the same key**: the optimistic lock of REQ-INT-004 exists as a constraint. |
| Contract | `intent-object` carries `supersedes: <intent_id>@<version>` (`CommonV1IntentRef`). The enum comment says SUPERSEDED status was removed: supersession is the link, not a status. |
| Canonical input | `conversation_ref` is an optional field typed `inv_` + 2..32 letters/digits (`InvestigationId`). The Interpreter port (#661, merged) builds the canonical input and does not set `conversation_ref` (checked in `portadapters/interpreter/port.go`): today every turn is a first turn. |
| `conversation_ref` value and the ids | `conversation_ref` is the same value as `investigation_id`: `inv_` + the ULID of the first turn's correlation id (A234, `cmd/core/conversations.go`). Three ids must not be confused. (a) The **chain correlation id** is the first turn's, stored on the investigation; every version of an intent carries it (`0026`: `UNIQUE (tenant_id, correlation_id, version)`, the foreign key to the previous version includes `correlation_id`, and the stored document's `correlation_id` must equal the column), so a follow-up's N+1 **must carry the chain's id, not a new one**. (b) The **request id** of each turn is minted by the Gateway on the authenticated path (A598, A581); it never comes from a client header or body, and it is the log and Record-event request id only. (c) A caller's `traceparent` is untrusted data (dropped in REC-02 slice 1, #944); it is never an identity. `conversation_ref` is a lookup key under the verified session's tenant and principal, **never an identity** by itself. |
| Record vocabulary | `INVESTIGATION_RESUMED` is in `record-event` v1 and v2. `INTENT_SUPERSEDED` exists as a void reason in `execution/controller` and in the grant-void reason enum. `INVESTIGATION_RESUMED` is only in the vocabulary: no code writes it yet. |
| Model service | The pack (`packs/fintech_v1.json`) already lists `CONTRADICTS_PRIOR_TURN` as a proposable flag with its yes/no question, and the compiler's tests use it. **The compile request has no field that carries the prior intent** (no `prior_intent` anywhere in the Go, Python or contract sources), so the model cannot see what was said before. Per A404 it stays that way. |
| Not built | The edge route for a follow-up turn on an existing conversation; the lookup of the open investigation by `conversation_ref` and principal; the compile call "in the context of the open Intent Object" (decision 6: the new turn is compiled alone); the write of N+1 with `supersedes` under the chain's correlation id; the `INVESTIGATION_RESUMED` event. **No void is built or needed at admit** (decision 4: A404, D8): N's grant is refused at spend and execute by the controller's existing E3 check, which test 5 proves on the real controller. |

## Proposed design

**1. Binding (edge).** A follow-up arrives as a turn with `conversation_ref` set. The edge resolves it, in one transaction, to the open investigation and its latest admitted intent **under the verified session's tenant and principal**. No row, a row of another principal, or a row of another tenant gives the same answer, "not found", and a security event (REQ-INP-004; no oracle for which). The principal is taken only from the session (INV-12), never from the turn.

**2. Terminal state.** If the investigation is in a terminal state, the turn starts a new investigation whose first Record event links the old one `[REC]`. **Ruled (A320, A404):** a terminal-state follow-up is refused and the customer is asked for a new request, until a decision record says otherwise.

**3. Compile (no contract change).** **Ruled (A320, A404): no `prior_intent` contract change.** The compile request keeps its present shape. The first version of this note proposed one optional member, `prior_intent`; that proposal is withdrawn. The rulings do not say how Understanding compiles "in the context of the open Intent Object" (REQ-INP-004) without such a member. Decision 6 takes the safer default, the only path found that needs no contract change: the core compiles the follow-up turn alone, and the gate compares it with N (design 5). It is not completed from N: see "Slots the follow-up does not name" below. This default stands (A712).

**Slots the follow-up does not name (A712).** A follow-up such as PUS-08's "It was 50k, not 20k" compiled alone names an amount and nothing else, which EL's finding at `e10b29b9` pointed out. **A712 rules on it: "Design 8 (slot inheritance) is rejected. N+1 is compiled alone, and missing slots are asked through SLOT clarification, which is on `main` since #926."** So N+1 does not inherit N's slots. A slot the follow-up does not name is unresolved in N+1, which is the ordinary state of an intent with a missing slot, and the core asks the customer for it with a SLOT-mode clarification (`clarification.v1`, `mode: "SLOT"`: A582, additive, `candidate_set_id`, its version and `options` not required and `options` empty; the question text from pack templates in plain language, SYNTHETIC; A593 completes it). A563 already makes Trust ask the customer (CLARIFY) before any candidates are read when a time window is missing. A591 sets the answer path: the answer is ordinary untrusted text through the normal intake and schema gate (INV-02, AGENT-09); it only supplies a slot value, and **A743 rules where that value goes: an answered SLOT value joins the intent as Intent Object v(N+1) with `supersedes` (AMB-03), and the gate re-runs**; it references its clarification, same session and principal, used once, refused when expired. The PUS-08 acceptance ("candidates are recomputed, the decision uses only the latest version") is therefore reached by compiling N+1 alone plus the clarification: only the latest admitted version is evaluated (REQ-INT-004), and candidates are read only once the slots are resolved. This note adds no rule here. Which missing slots raise a card is the pack's and Trust's (A563 names the time window), and how an answered SLOT value becomes part of an intent version is not stated beyond A591's "it only supplies a slot value"; test 3 shows whether PUS-08 reaches the card and the later read, and if A591 is not enough the build stops and asks the Architect.

**4. Supersession.** The compiler's proposal for the turn becomes version N+1 with `supersedes = <intent_id>@N`, written through the existing admitted-intent store, **under the chain's correlation id (decision 7)**. A concurrent supersession of the same version is resolved by optimistic locking on `(intent_id, version)`, and the loser is recompiled (REQ-INT-004, exactly as the PERD states it). Admitted versions are never updated. The first version of this note added a rule that the loser recompiles once and that a second loss is a refusal with a retryable code; **that rule is removed: the PERD does not state it and no ruling gives it** (nothing here invents a retry count or a code).

**5. Contradiction flag.** **Ruled (A320, A404): the contradiction rule is deterministic in the gate, and the model's flag is advisory.** `CONTRADICTS_PRIOR_TURN` is decided by the gate: it is accepted only if the pack lists it and the slot values of N+1 differ from N in a slot N had resolved (INV-02). The model's yes/no, where the model can see anything of the prior turn, adds a signal and decides nothing.

**6. Voiding.** **Ruled (A320, A404): no eager void (Founders' Block D, D8: lazy refusal at spend and execute).** Admitting N+1 does not rewrite or void N's decision, grant or confirmation. A grant minted under N is refused when it is spent or executed, because its `intent_hash` is not the latest admitted version's (REQ-INT-004 acceptance; PERD §28.2 E4: execution voids). The first version of this note voided N's grants in the admit transaction; that step is removed. The refusal at spend is to be confirmed by a test against the real controller, not assumed.

**7. Evidence after the resume.** US-11 requires that a resumed decision uses only evidence read after the resume. The Evidence port already reads per investigation; the design needs the snapshot to carry the intent version it was read for, so a snapshot read under N cannot be reused for N+1. Whether the existing `evidence_snapshot_id` and `intent_hash` pair in the decision key (`migrations/0027_decision_input_key.sql`) already enforces this is **not verified**; the first test of the task checks it.

## Tests first (each names its ID)

1. A follow-up with the right principal, right tenant and an open investigation, compiled alone (decision 6: the prior turn is not in the compile request), stores N+1 with `supersedes` (REQ-INP-004, REQ-INT-004, US-11).
2. A follow-up with another principal, another tenant and an unknown `conversation_ref` give byte-identical "not found" bodies and a security event for the first two (REQ-INP-004, EC-C03).
3. PUS-08 end to end over the real store: 20k then "50k, not 20k" gives N+1 (compiled alone), the flag, a SLOT clarification for a slot the follow-up does not name, recomputed candidates once the slots are resolved, and the decision input names N+1 only.
4. Two concurrent follow-ups on N: exactly one N+1 is stored, and the loser is recompiled (REQ-INT-004; real Postgres, EC-C01/EC-C02).
5. A grant minted under N is refused at spend and execute once N+1 is admitted (lazy void, D8; reason `INTENT_SUPERSEDED`), and nothing is rewritten at admit time (REQ-INT-004, INV-03, INV-17; Record events asserted: `INTENT_ADMITTED`, `INVESTIGATION_RESUMED` and the void the controller writes at execution).
6. Property (REQ-INT-004): for any sequence of follow-ups, the stored versions of an intent are 1..K without gaps, each with `supersedes` to its predecessor, and exactly one is the latest.
7. A follow-up on a terminal investigation is refused and the customer is asked for a new request (A320, A404).
8. Evidence read before the resume is not used by the decision of N+1 (US-11).
9. A follow-up inserts N+1 under the chain's correlation id (the first turn's, not the request id), and `Latest` returns it (decision 7, `0026`, REQ-INT-004).

Faults: the store insert failing after the compile (nothing admitted, nothing voided), and the model service down (the follow-up fails closed with the open intent unchanged). Both come from the real store and a stopped service, not mocks.

## Decisions (A666 takes the safer default for each point; none adds a threshold, a dependency or a contract change)

A666 (interim, `DEC-2026-11-25-architect-rulings-a657-a667`): for each of C2's open questions, take C2's stated safer default; it is final unless it adds a threshold, a dependency or a contract change. Points 1 to 5 were already answered by A320 and A404 and are restated as decisions. Points 6 and 7 are the two the reviews added (6 by the Steward's refresh, 7 from EL's finding); A666 covered only the five original points, and A712 says "The other safer defaults stand". A proposed point 8 (slot inheritance) was **rejected by A712** (OD-P-125) and is removed.

1. **Terminal-state follow-up:** refused; the customer is asked for a new request, until a decision record says otherwise (A320, A404).
2. **A contract change for `prior_intent`:** none (A320, A404). The compile request keeps its present shape.
3. **Contradiction rule:** deterministic in the gate; the model's flag is advisory (A320, A404). The exact rule in design 5 (the pack lists the flag and the slot values of N+1 differ from N in a slot N had resolved) is **the author's proposal under that ruling**, to be confirmed by the first red tests, not text the ruling gives.
4. **Who voids:** nobody at admit time (D8, A404). A grant minted under N is refused at spend and execute. REQ-INT-004's wording ("version N+1 voids any decision, grant or confirmation tied to N") is unchanged; A404 and D8 are the authority for reading it lazily. **A680** (`DEC-2026-11-25-architect-rulings-a673-a684`) answers whether the PERD needs a rewording: "The Steward drafts a REQ-INT-004 rewording like A312's." A712 repeats it; the draft is PERD v1.30 (Proposed, `CR-2026-11-25-A680-perd-v1.30-int-004-lazy-void`, OD-P-126); until the Architect and the Founders approve it, the rulings govern, and this note does not edit the PERD. Nothing here depends on the wording, because the controller's E3 check (`controller.go:77-82`, the grant's `IntentHash` against `LatestIntentHash`) already refuses. The first red test proves it on the real controller (test 5).
5. **Rate and size of a conversation:** no cap (A404).
6. **How the compile call gets the prior turn (safer default taken; it stands, A712):** compile the new turn alone, with no contract change; the gate compares N and N+1. Slots the follow-up does not name are asked through a SLOT clarification (A712), not copied from N. The model sees nothing of the prior turn, so there is nothing to mask or to be injected through it. Nothing is added: no threshold, no dependency, no contract member.
7. **How N+1 carries the chain id (safer default taken; it stands, A712; from EL's finding 1 at `3eecf0a2`):** the core writes the investigation's chain correlation id into the canonical input and the Intent Object of a follow-up; the request id stays the log and Record-event request id. No migration. **If the first red test shows this needs a migration or a contract change, the build stops and says so** (a migration is Tier 1 and needs an independent read, A463).

SR's asks for the build stand: any prior-turn text given to a model is masked (no account number, no digit run over four); tenant, principal and `conversation_ref` are written by the core from the session and never taken from the compile response; any new migration is Tier 1.

## Pre-work for the next agent

- Exact next step: points 1 to 5 are ruled (A320, A404, A666); the safer defaults of points 6 and 7 stand (A712); slot inheritance is rejected (A712, OD-P-125). No contract task is needed. Start with test 5 (the real controller refuses a grant minted under N once N+1 is admitted), test 6 (the property over stored versions) and test 9 (N+1 under the chain's correlation id, `Latest` returns it), as one red PR; then tests 2 and 4; read the whole red run, then implement.
- Files to read first: `migrations/0026_admitted_intent.sql`, `migrations/0027_decision_input_key.sql`, `cmd/core/conversations.go`, `understanding/interpreter/interpreter.go`, `orchestrator/portadapters/interpreter/port.go` (#661), `execution/controller/controller.go` (lines 70 to 110), PERD REQ-INP-004, REQ-INT-004, PUS-08. A680's draft wording of REQ-INT-004 (PERD v1.30, Proposed; OD-P-126) is not a blocker: the rulings govern until it is approved. For the SLOT clarification: `clarification.v1` (`mode: "SLOT"`, #926), A563, A582, A591, A593.
- Do not touch: `contracts/` (without the AGENT-15 steps), trust and outcome internals, the frozen `benchmark/decisions/`.

## Session 2026-11-17 · C2

- What changed: this file only (docs, `status/`). Debt entries: none. Conflicts raised: none.
- Why: the Founder's order for an INP-01 design note. I did not verify the decision-key claim in point 7 or the controller's spend check; both are named as the first things the tests check.

## Session 2026-11-23 · Repo Steward (refresh)

- What changed: this file only (docs, `status/`). The five open points are marked answered with their source (A320 and A404, `DEC-2026-11-18-architect-rulings-a317-a328` and `DEC-2026-11-20-architect-rulings-a358-a453`; D8 of Block D). The design is corrected to match: the `prior_intent` member is withdrawn (design 3); the invented retry rule is removed (design 4: the loser is recompiled, exactly as REQ-INT-004 says); the void at admit time is removed in favour of the lazy refusal at spend and execute (design 6, test 5); the terminal-state refusal is a ruling (design 2, test 7). The facts table is re-read at `cca1ff55` (#661 merged; no `prior_intent` anywhere). A new open point 6 asks how the compile call gets the prior turn.
- Not changed: C2's other claims, which were not re-verified (the decision-key claim in design 7 stays "not verified").
- Debt entries: none. Conflicts raised: none.

## Session 2026-11-25 · C2 (A666)

- What changed: this file only (docs, `status/`). The correlation-id statement is corrected (three ids, the chain id and the Gateway's request id are different things; a follow-up's N+1 carries the chain id; `traceparent` is untrusted; `conversation_ref` is a lookup key, not an identity). The open-points section is now a decisions section: points 1 to 5 restated, point 6 and the new point 7 decided on the safer default (EL's finding 1), the exact contradiction rule marked as the author's proposal (EL's note 3), and REQ-INT-004's lazy reading tied to A404 and D8 (EL's finding 2). #685 is closed (superseded by #944).
- Tests added: none (note only; red-first does not apply to a note-only change). Debt entries: none. Conflicts raised: none. Docs-only, SYNTHETIC examples only (none added).
- Open for the Steward: whether PERD REQ-INT-004 needs a rewording like A312's.

## Session 2026-11-26 · C2 (EL's CHANGES NEEDED at `e10b29b9`)

- What changed: this file only (docs, `status/`). `main` merged into the branch first (no rebase, no force-push; the note had ridden in on #975 and been removed from `main` by `25151755`, so the merge keeps this branch's file).
  - (Superseded by A712, see the later section of this day: design 8 and decision 8 were rejected and removed.) EL's new finding 1: design 8 and decision 8 added (the core copies N's RESOLVED, already-gated slots into N+1 for every slot the new turn does not name; marked as the author's proposed safer default awaiting the Architect, with the "N+1 is a partial intent" alternative and why it is not preferred); tests 9 (chain id, decision 7) and 10 (slot inheritance, four cases) added; design 5 and decision 3 now say the comparison is on the slots the new turn names.
  - EL's note 2: design 3 aligned with decision 6; test 1 reworded (compiled alone); the "Not built" row no longer lists a void at admit; the header names A680.
  - EL's earlier finding: design 4 says "under the chain's correlation id (decision 7)".
  - The question for the Steward is replaced by a pointer to A680 (quoted exactly) and the Steward's draft, PERD v1.30 (Proposed).
  - (Superseded by A712: points 6 and 7 stand, point 8 was rejected.) Points 6, 7 and 8 are marked "safer default taken, for the Architect to confirm": A666 covered only the five original points.
- Rulings read before editing: A320 and A404 (INP-01), A666, A680 (and A688 on the v1.30 approval), A312 (the model for A680). A698 (pack version) was read and is not touched: this note changes no pack and no contract.
- Tests added: none (note only). Debt entries: none. Conflicts raised: none. Docs-only, SYNTHETIC examples only (none added).
- Open (owner Architect; answered by A712: points 6 and 7 stand, point 8 rejected): confirm points 6, 7 and 8. SR's read of design 6 and design 8 is advisable before code, not a merge gate for a note.

## Session 2026-11-26 (later) · C2 (A712)

- What changed: this file only (docs, `status/`). A712 (`DEC-2026-11-26-architect-rulings-a704-a720`) rejects design 8: design 8, decision 8 and test 10 are removed, and the new paragraph "Slots the follow-up does not name (A712)" says N+1 is compiled alone and the missing slots are asked through a SLOT-mode clarification (#926; A563, A582, A591, A593), and how that answers EL's finding that N+1 has an amount and nothing else. Design 5 and decision 3 are back to the wording of A320 and A404 plus the author's-proposal mark (EL's note 3). Test 3 and test 9 are adjusted. The header names A712 and OD-P-125 (design 8 rejected); decision 4 names OD-P-126 (the REQ-INT-004 rewording). Everything done for EL's other items stands. The earlier session section of 26 Nov describes the design 8 edit as it was; A712 supersedes it.
- Tests added: none (note only). Debt entries: none. Conflicts raised: none. Docs-only, SYNTHETIC examples only (none added).
- Closed by A743 (`DEC-2026-11-27-architect-rulings-a738-a747`, 27 Nov 2026): an answered SLOT value joins the intent as Intent Object v(N+1) with `supersedes` (AMB-03), and the gate re-runs. The first red PR for INP-01 code builds from that and from A591's answer path.

## Session 2026-11-27 · C2 (A743)

- What changed: this file only (docs, `status/`). A743 answers the one point the note left open: an answered SLOT value joins the intent as Intent Object v(N+1) with `supersedes` (AMB-03), and the gate re-runs. The paragraph "Slots the follow-up does not name (A712)" and the 26 Nov session's open point now say so; nothing else changed. No behaviour is added (note only).
- Tests added: none. Debt entries: none. Conflicts raised: none.
- Pre-work for the next agent: the first red PR for INP-01 code starts from tests 5 (real controller, lazy void), 6 (property over stored versions), the chain-id test and the SLOT-answer case of A743 (the answer becomes v(N+1) with `supersedes` and the gate re-runs; a refused answer leaves N unchanged). Files to read first: `migrations/0026_admitted_intent.sql`, `understanding/intentstore`, `clarification.v1` (mode SLOT), A591 and A743. Do not touch: `contracts/` without the AGENT-15 steps.

## Session 2026-11-28 · C2 (slice 1, noema#1053)
- **Built:** `interpreter.Input.Prior` (the latest admitted version of the investigation, read by the caller as the session's tenant and principal). With a `Prior` the Interpreter checks it before calling the model service (the session's tenant, the chain's correlation id, a version the store can hold, a stored document that names the session's principal and says the same intent id and version as its columns; else `ErrInput`, nothing recorded) and then writes the identity of the new version itself: the prior's intent id, its version plus one, and `supersedes` = `<intent_id>@<prior version>`, over whatever the model wrote (INV-02). The gate then checks the link's form and the correlation id as before; the store's key refuses a second N+1 (the optimistic lock). No `Prior`: unchanged (a first turn). This is A743's "an answered SLOT value joins the intent as v(N+1) with supersedes" and design points 3 and 4.
- **Red first, read whole:** `7a9e3e8c1`. **Hand mutants:** 8 killed after one added case (document identity not checked survived until the "another intent" and "another version" documents were added).
- **Not done (the rest of INP-01, in this order):** (2) the edge lookup of the open investigation by `conversation_ref` and principal, "not found" and the security event for another principal or tenant (REQ-INP-004, EC-C03; `cmd/core/conversations.go`); (3) the deterministic `CONTRADICTS_PRIOR_TURN` comparison of N+1 with N in the gate (design 5); (4) the `INVESTIGATION_RESUMED` Record event; (5) a terminal investigation is refused and the customer asked for a new request (A320, A404); (6) PUS-08 end to end over a real store, US-11 evidence after the resume, and the concurrent-follow-up test on real Postgres (CI only: `pgsodium` is not available to a local run). Slices 2 to 6 touch `cmd/core` and the orchestrator and need EL's read.

## Session 2026-11-28 (later) · C2 (slice 3, noema#1074, STACKED ON noema#1053)
- **Built:** the contradiction flag of a follow-up is the core's (design point 5; A320, A404, A712). `interpreter.Config.ContradictionFlag` names the pack's flag (the core names none, INV-14; empty: no rule, the model's flags stand; the composition passes the pack's `CONTRADICTS_PRIOR_TURN`, which the pack lists as proposable). With a `Prior` and a flag configured, `withContradiction` makes the flag present in the saved intent exactly when a slot the prior had **resolved** now holds a **different value**, and absent otherwise, whatever the model said (advisory). Compared members: `value`, `unit`, `window` and `resolved_ref` (a resource only when both turns resolved it), and a Party's `surface_form`; confidence and the words a time was said in are not compared. A slot left out, a value that is null now, a slot the prior had not resolved and a slot of another type are not contradictions (A712: missing slots are asked for). Other flags are kept as given (a duplicate among them is left for the gate to refuse: nothing is repaired); the list comes back sorted.
- **Red first:** `bd05fe36b`; local red recorded in the PR comment. **Hand mutants:** 11 killed after four survivors got tests (duplicates are not repaired now, so that mutant is gone).
- **Not done:** composing the flag name from the pack in `cmd/core` (EL); slices 2, 4, 5 and 6 of the list above.

# Session 2026-12-24 · INP-01 · G2

## Audit (done_when, as rewritten by the change request; ruling A1973)

| Item | What the base (noema#1680's branch) satisfied | What this adds | What is missing |
|---|---|---|---|
| PUS-08 passes with a plain-text follow-up on the same conversation | The Interpreter takes a prior version; no route reached it | `POST /v1/conversations` with `conversation_ref`: version N+1, linked, `INVESTIGATION_RESUMED`, evaluated alone (`cmd/core/followups.go`; `TestINP01PUS08AContradictionIsReresolvedAndDecidedOnTheLatestVersion`) | The stack run on a real model service |
| Text or an option answer, never both | The messages route took an option only | One of the two; both, or none, is a 400 and nothing runs (`TestINP01AMessageIsTextOrAnOption`) | Nothing |
| A text may answer the question about a missing part | 503 | The words are compiled and only the asked slot is taken (`cmd/core/answer_slot.go`; `TestINP01ATextAnswersTheQuestionAboutAMissingPart`); a text without it is refused and the question stays | See Limits 1 |
| Only the latest version is decided on, and no grant of an earlier one is spent | Checked before the dispatch, not in the spend's own transaction | The spend reads the newest version under the lock (`execution/ledger/spend.go`; `TestINP01AGrantForAnEarlierVersionIsNotSpent`), so a follow-up and a dispatch cannot both win | Nothing |
| A write in flight is never changed; a finished or dispatched investigation gives a linked new one | Nothing (A320, A404 refused it; A1973 replaces that) | `TestINP01AFollowUpAfterAWriteOrTheEndOpensALinkedInvestigation` | Nothing |
| The person must own the investigation | The resolver | Another person's, another tenant's and an unknown one get one same answer; a security event is raised | Nothing |

Migrations: none here (0085 is in noema#1666). Overlap: `runwrite.go` and `activities.go` are untouched here; `inputgateway/`, `compose_surfaces.go` and `wire_understanding.go` are small edits.

## Session summary
- What changed (new pull request, stacked on noema#1680): the files above, `inputgateway/follow.go`, `cmd/core/messages_followup.go`, `orchestrator/runfollowup.go`, `trust/intake/contradiction.go`.
- Why: A1973; DEBT-102 (the messages route and the plain-text follow-up) is closed by noema#1670 and this change together.
- Risks, and how they are contained: a person's later words could change a decided request. The grant of an earlier version cannot be spent, and nothing already dispatched is touched.
- Tests added: `cmd/core/followups_test.go`, `answer_resume_moved_test.go`, `inputgateway/follow_test.go`, `execution/ledger/spend_policy_test.go`, `understanding/intentstore/store_moved_test.go` (REQ-INP-004, REQ-INT-004, PUS-08, US-11, INV-03, INV-07, INV-12, INV-16).
- Regression cases added: the tests above; the PUS-08 benchmark case is the benchmark's own.
- Debt entries: none. Conflicts raised: none (A1973 replaces the "refused after the end" of A320 and A404).

## QA
- Red: `84989686d` (`followups_test.go:38: status 400`), `bbbbea167` (the grant of an earlier version was spent), `9d9d18d34` (`followups_test.go:339: 503`). Green: `b5d754543`, `5ec1dcecd`, `57f7b41e8`, `fbf43ce22`. Local runs; not seen in CI.
- Real PostgreSQL. Two follow-ups and an answer at once make one version; that test, the replay, the refusal during a run and the grant test also ran 3 times with `-race`.
- Hand mutants: killed, one by one: another person bound; a spent grant ignored; a run in flight taken; no late lapse; a superseded spend allowed; other flags settled too; a slot put over a held one; an answer saved after a move; a lost answer reported as a failure; a linked investigation not named; a refusal starts a turn. One survivor is equivalent: "a slot text with no value" is refused by the handler that takes the value.
- Limits: (1) the model service compiles the answer's words alone, so a bare number may give no slot: the person gets a 400 and the question stays. (2) `linked_investigation_id` in the reply has no contract definition yet. (3) A follow-up after dormancy records `INVESTIGATION_RESUMED` twice: the state's own and the version's.

## Pre-work for the next agent
- Exact next step: the stored answer on the event stream (EDG-02).
- Open questions (owner): should the compile request carry which slot was asked (Architect, contract); a definition for `linked_investigation_id` (contracts owner).
- Files to read first: `services/core/cmd/core/followups.go`, `answer_slot.go`.
- Do not touch: `execution/ledger/spend.go`'s order (lock, then the newest version, then the spend).

# Session 2026-12-25 01:20 WAT · INP-01

- Found by an adversarial read and fixed, failing test first: a tenant whose packs state no clarification times got a permanent 503 for every follow-up. It is now taken; a question that waits there all the same is still refused (`cmd/core/followups_notimes_test.go`).

# Session 2026-12-25 15:02 WAT · INP-01 · G2 · EL's findings on noema#1789

## Session summary
- What changed (noema#1830): an answer reads its own tenant's investigation, by name as well as by row security (`2f35cc466`, `ff6d6d399`). A grant whose investigation has no stored intent is not spent (`583c38887`, `705013e91`). This was taken out for a time (`c94ed6bc0`) on a wrong reading of A1053: its test files are in the test harnesses `obs04_e2e` and `outcome_e2e`, which the check does not count as connectors (A1169). It is back.
- Why: EL's adversarial review of 25 Dec 2026.
- Tests: each red was its own commit, seen failing first, locally. Hand mutants were caught.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read of noema#1830.
- Files to read first: the green commit above.

# Session 2026-12-26 13:00 WAT · INP-01 · G2 · a follow-up of a tenant with several packs

## Session summary
- What was wrong: the messages route takes no pack. For a tenant bound to two packs the gateway then refused every follow-up with 400.
- What changed (noema#1830): the follow-up runs in the pack that holds the conversation's own admitted intent (`cmd/core/followups_pack.go`). It is never read from the message or chosen by a model (INV-02, INV-12).
- Known limit: a first message that was not understood has no admitted intent, so on such a tenant it still cannot be followed up. The person asks again.
- Risks, and how they are contained: another person's conversation answers as one that does not exist, as before.
- Tests added (A1361; REQ-INP-003, REQ-INP-004, REQ-INT-001): `followups_pack_test.go`, `inputgateway/packref_test.go`. The red was its own commit, seen failing first, locally.
- Debt entries: none. Conflicts raised: none.

### Adversarial QA
- Hand mutants, four, each killed: a pack the body declares is overruled; a missing conversation is let through, in the gateway and in the composition; an ended conversation is not followed.

## Pre-work for the next agent
- Exact next step: SR's read of noema#1830.
- Files to read first: `cmd/core/followups_pack.go`.
