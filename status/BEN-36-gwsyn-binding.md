# Status · BEN-36 gwsyn adapter binding

State: built, in review (draft). Does not merge until the decision record DEC-2026-12-28-gwsyn-adapter-binding (docs#466) has merged.

# Session 2026-12-28 · BEN-36 (soak writes, with EXE-15's tier gate)

## Audit (AGENTS §3a)

| done_when item (record §1, §3) | What `main` (`a27d88f95`) satisfied | Missing |
|---|---|---|
| each `gwsyn` write carries `adapter_binding` | none: `packs/benchmark/gwsyn_v1.json` had no `adapter_binding`; `packs/tests/test_gwsyn_pack.py` asserted none (BD-08, "no connector exists") | all three |
| manifest pin moves with the pack | pin `fc548397...` matched the old pack (`packs/benchmark/gwsyn/manifest.v1.json`) | move it |
| kit measures `gwsyn` on `GwsynTarget` | `benchmark/connector_kit/test_native_live.py` measured and printed records, wrote none; `qualify_gw1.py` reads only the fin and acct packs and skips an unbound write | a driver |
| tier gate refuses an unbound write | core: `compose_plansource_facts.go` (`AdapterExists` false with no binding), `execution/controller/tiergate.go` (`errTierUnbound`) | a pack-side check in the kit |

Overlap (§3b): open PRs touching `packs/benchmark`, `benchmark/connector_kit`, `adapters/gwsyn`: only [#1975](https://github.com/Noemai-org/noema/pull/1975) (`benchmark/connector_kit/test_surfaces.py`, a different file). [#1926](https://github.com/Noemai-org/noema/pull/1926) and [#1914](https://github.com/Noemai-org/noema/pull/1914) touch none of these paths. Cut from `origin/main`; not stacked.

## Session summary
- What changed: three `adapter_binding`s (`connector_ref` `gwsyn`, `command` = the capability id, which is the native connector's own command name in `adapters/gwsyn/binding.json`; `param_map` identity over each input schema); manifest pin moved to `51bb2af7...` (the value `tools/packcheck manifest` reported); new `benchmark/connector_kit/qualify_gwsyn.py`; `test_gwsyn_pack.py` BD-08 test restated; two READMEs corrected.
- Why: the soak's writes need a qualification record the tier gate can find; the gate names a record by (connector_ref, command) from `adapter_binding`.
- Risks: it adds a gate lookup to a write path that had none. A wrong name means no record is found and the gate refuses (fail closed); the tests show a record never matches another connector's capability.
- Tests added: `packs/tests/test_gwsyn_adapter_binding.py`; `benchmark/connector_kit/test_qualify_gwsyn.py` (REQ-CAP-002, REQ-EXE-010, INV-05, AGENT-08, AGENT-16).
- Red commit `f68cfc3a`: first failing assertion `no adapter_binding: the tier gate cannot name this capability's connector` (Binding), and `ImportError: cannot import name 'qualify_gwsyn'` (kit test).
- Measurement (SYNTHETIC, local, as a non-root user): reverse_failed_entry A (min A), place_hold A (min B), update_channel B (min B; `UNFENCED_OTHER_WRITERS`, the fencing probe is unsupported on that target). Unsigned, nothing posted.
- Conflicts raised: none. Debt: none.

## Hand mutants (each run; all caught)
1. Drop the binding on `place_hold`: `test_each_governed_write_is_bound...`, `test_only_the_three_writes_are_bound...`, `test_the_binding_names_no_finance_or_account_connector`, `gwsyn_writes` raises in four kit tests.
2. Bind `update_channel` to `fin_core_ledger`: the binding test, `Unbound` in the kit tests, `test_only_a_write_declares_a_path_and_only_to_the_native_connector`, and the neutrality word test.
3. Leave the pin stale: `test_the_committed_manifest_pins_the_committed_pack`.
4. Let a record qualify on the command alone (a fin record qualifies gwsyn): `test_a_finance_record_never_qualifies...`, `test_a_record_qualifies_only_the_capability_whose_binding_names_it`.
5. Accept a `sig`: `test_a_record_that_carries_a_signature_is_refused`. Import `post_record`: `test_the_driver_has_no_way_to_post`.

`test_a_descriptor_edit_that_does_not_move_the_pin_fails_the_manifest_check` passed on the red head (the edit changed no bytes of a pack without bindings) and is meaningful from the green head.

## Pre-work for the next agent
- Exact next step: after docs#466 merges and SEC-21 ([#1853](https://github.com/Noemai-org/noema/pull/1853)) settles, the signed post through the ops process for tenant `ten_gwsynbench` (not part of this PR; this driver cannot post).
- Open questions (EL): none. Files to read first: `benchmark/connector_kit/qualify_gwsyn.py`, the decision record. Do not touch: `services/core/execution/`.
