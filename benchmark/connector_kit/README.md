# benchmark/connector_kit (BEN-38, REQ-TST-012)

`kit.qualify` drives a target through the `action-connector.v1` operations and returns an unsigned `connector-qualification-record.v1` body (tier A, B or C by A884) and what each probe saw. `kit.effective_tier` gives C for an expired or missing record.
`reference.ReferenceTarget` is an in-memory test double with one switch per defect. It is not the Vellum reference build and qualifies nothing.
Cross-account key probe (A885, from IL's `cross_account_reuse`): a key used on one account must not cause or hide an effect on another. A failure is reported as `NO_PAYLOAD_BINDING` (A939, tier C).

`live.LiveTarget` is the kit's `Target` over the running Vellum `mock_ledger` (runtime surface for the connector, bench surface for the harness). `test_live.py` is the self-test: it builds the mock and starts a throwaway PostgreSQL. It advances the mock's SYNTHETIC clock and uses its dispute hold and outside writer (A1017, A1031). Every probe holds except the in-flight horizon and finality, which are unmeasured: the mock answers `NOT_YET_KNOWN` for a held dispatch until it is released. The record is tier C (`NO_AUTHORITATIVE_ABSENCE`, `FINALITY_UNKNOWN`), and `live.explain` gives the reason for each. Without `go` and the PostgreSQL server binaries (`psql` among them; `NOEMA_PG_BIN` names their directory outside the Debian layout) it is skipped on a developer machine and fails in CI.

`python -m benchmark.connector_kit.live --out kit.json` writes that result as measured; the scorecard reads it with `--qualification kit.json` (A1112). There is no way to pass a tier.

No signing and no signature check. Run: `python -m unittest benchmark.connector_kit.test_kit benchmark.connector_kit.test_live`. SYNTHETIC.

## Measured, not declared (A996)
The key must still be honoured one second above the retry horizon, and a declared lag bound must hold after that long on the target's clock (`Target.advance_clock`); the record carries what was measured (`dedup_window_seconds` is the horizon plus one, or 0). A harness that cannot advance the clock leaves those guarantees, and authoritative absence, missing. A declaration can lower a result, never raise it. Another payload under a used key on the same account must be refused (`NO_PAYLOAD_BINDING`). Probe keys are new for each run; times are UTC.
## Measured probes (A1016, A1031)
A property counts only if it was measured; the connector's description can lower a result, never raise it. No attestation is accepted (the record has no member for one).

- **In-flight horizon.** Control: a held dispatch released at once lands and is seen. Then a second dispatch is held and the target's clock goes to 1, 2, 4, ... seconds. The record carries the first step at which the status confirms absence, and only if that dispatch then cannot land. A status that never moves leaves `NO_AUTHORITATIVE_ABSENCE` and the longest horizon the schema allows.
- **Finality.** That confirmed absence stays absent, and the control's effect stays found, across the larger of the declared dedup window and the retry horizon, plus one second. A declared `UNKNOWN` state keeps `FINALITY_UNKNOWN`. States the kit cannot produce are not watched.
- **Other writers.** The bench's own writer (`kit.BENCH_WRITER`) and each declared one: stale version refused after a write, every write refused on a held record. The bench's writer must first be seen to write an unheld record. Writers nobody named and the bench cannot play are not covered.

A control the target does not offer (clock, dispatch hold, record hold, outside writer) is `unsupported` and the property is missing. The HTTP adapter is `live.LiveTarget`, for `mock_ledger` only.

## Tier A is for synthetic targets only (A1042)

Pass `synthetic_target=True` only for a synthetic target; without it the tier is capped at B (`UNFENCED_OTHER_WRITERS`). Finality is probed for the absent and applied states alone, and fencing only against writers the bench can play. The limit is returned in `notes` and bound into `kit_run_sha256`: `connector-qualification-record.v1` has no member for it.

Since noema#1481 the live `mock_ledger` drops a held dispatch past its in-flight horizon, so every probe holds and the kit measures tier A on it (synthetic target only, A1042). The earlier tier C result (A1112) was measured before that change.

Tier-refusal scenario (A1183): `python -m benchmark.connector_kit.live --out FILE --partial-commit` measures tier C.

`python -m benchmark.connector_kit.qualify_gwsyn --out FILE` (BEN-36, DEC-2026-12-28-gwsyn-adapter-binding) measures the native `gwsyn` connector on `native_live.GwsynTarget`, one unsigned record per governed write of `packs/benchmark/gwsyn_v1.json`, filed under that write's `adapter_binding` (`gwsyn`, the capability's command). It takes no tier, posts nothing and has no ops argument; a record that carries `sig` is refused. Run as a non-root user with `go` and the PostgreSQL server binaries. SYNTHETIC.
