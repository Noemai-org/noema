# EXE-16 · N4 capability binding and generic revalidation

State: In progress (started Fri 4 Dec 2026 on the Founder's order; merge is held until G1 passes, A849).

# Session 2026-12-04 WAT · EXE-16

## Session summary
- What changed: `services/core/execution/bridge/neutrality_ratchet_test.go` pins the four capability literals that remain in execution code (`dispatch.go`) and fails if a new one appears (hand mutant: a literal added to `site.go` fails it).
- Why: REQ-EXE-011 ends with "no capability id, parameter name or status literal appears in the execution code". The ratchet stops growth now; the build empties the pin.
- Findings that shape the build: (1) `capability-descriptor.v2` has **no `adapter_binding` member**; it arrives with v3 in CON-10 part 1 (Tue 8 Dec). (2) `revalidation_reads` is a list of names, with **no declared comparison**, so generic revalidation needs v3 too. (3) The hard-coded places are `execution/bridge/dispatch.go` (a four-case switch and per-capability input builders) and `execution/bridge/revalidate.go` (per-capability reads and the fact names `case_status`, `case_version`, `open_cases`, `existing_complaint_reference`).
- Risks, and how they are contained: no behaviour change; the build must keep the golden and G1 results identical (REQ-EXE-011). The PR is a draft and is not merged before G1 (A849).
- Tests added: the ratchet (REQ-EXE-011, INV-14). Regression cases: none. Debt entries: none. Conflicts raised: the instruction to start before G1 against A849 (see the PR body); the work stays unmerged until G1.

## Pre-work for the next agent
- Exact next step: when CON-10 part 1 merges, write red tests that bind by descriptor (an unmapped capability is not dispatched; a parameter outside `input_schema` is refused; a declared comparison decides revalidation), then replace the switch in `dispatch.go` and the per-capability reads in `revalidate.go` with the table built from descriptors, and empty the ratchet's pin to zero.
- Open questions (owner): the shape of `adapter_binding` and of a declared comparison (CON-10 owner; Architect to confirm).
- Files to read first: `services/core/execution/bridge/dispatch.go`, `revalidate.go`, `execution/registry/registry.go`, PERD REQ-EXE-011.
- Do not touch: the golden files, the controller's E7 semantics.

# Session 2026-12-08 13:50 WAT · EXE-16 (noema#1161: SR's P2, C1 as co-author under A1021)

## Session summary
- What changed (PR links): noema#1161. `binding.New` and `binding.FromDescriptor` refuse a `param_map` that sends two parameters to one connector parameter (`ErrDuplicateTarget`), checked in sorted order so the message names the same two parameters every run.
- Why: SR's P2 at `c5dc89f7`: `Resolve` writes `out[target] = v` while ranging a map, so with a duplicate target one of the two values was lost and which one reached the connector changed from run to run, and the grant's parameters hash might not cover the value sent (INV-17).
- Risks, and how they are contained: a descriptor that a pack already declares with a shared target is now refused when the table is built, so the pack does not bind at all (fail closed, REQ-EXE-011). No fintech descriptor declares one (checked by the existing descriptor tests passing).
- Tests added (REQ-EXE-011, INV-17): `TestTwoParametersMappedToOneTargetBindNothing` (also pins that a swap of two names is accepted), `TestADescriptorWhoseTwoParametersShareATargetBindsNothing`; red `880a80fd`, first failing assertion `binding_test.go:113` (`binding.New = <nil>; want ErrDuplicateTarget`).
- Regression cases added: the two above.
- Debt entries: none.
- Conflicts raised: none. Still open from SR and not mine here: a `governed_write` capability with no revalidation reads revalidates as unchanged (EL).

## Pre-work for the next agent
- Exact next step: EL, after G1: descriptor-driven bridge wiring and the golden-equivalence run.
- Open questions (owner): the `governed_write` capability with no revalidation reads (EL, Architect).
- Files to read first: `services/core/execution/binding/binding.go`.
- Do not touch: the golden files, the controller's E7 semantics.

# Session 2026-12-14 09:30 WAT · EXE-16

## Session summary
- What changed (PR links): the PR opened from `fix/EXE-16-packdoc-binding-test-1799000000`. `TestAV3AdapterBindingIsKeptNotRefused` counted the real pack's bindings as exactly the one the test adds. After #1510 the pack binds two capabilities of its own (A1229), so main's `tests (1)` failed at `packdoc_test.go:145` (run 49246302509). The test now reads the real pack's bindings first, expects those plus the one added, and checks that none of the real ones changed.
- Why: main red since the #1510 merge `fb6c65308`; `tests (1)` and the aggregate `core` job.
- Risks, and how they are contained: a test file only, no code change. The test is stricter, not weaker: it adds a check that the real pack's bindings are unchanged.
- Tests added (REQ-EXE-011): none new; one test corrected. Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR is not needed (test file, Tier 2); Founder approval and a green head.
- Open questions (owner): none.
- Files to read first: `services/core/platform/packdoc/packdoc_test.go`.
- Do not touch: the pack's bindings (A1229).
