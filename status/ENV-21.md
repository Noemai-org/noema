
# Session 2026-12-05 WAT · ENV-21 · IL · proxy routes (noema#1211)
- Read routes for the Vellum targets in `routes.vellum.json`, with `strip_prefix`; classified read-only in the oracle's request log.
- Open: write routes (CONFLICT block on noema#1211, owner B); Fineract TLS trust; Compose upstreams; `mock-record` and `fineract` fault targets (CON-10); P1 to P8 driver (needs EXE-15).

# Session 2026-12-05 · ENV-21 · IL · write routes and attempt log
- Vellum write routes classed "write"; strict query and path; GET /control/v1/attempts (A903). monetary_calls also counts a write that got no answer. Effects from target state: no counter reads it yet.
- Bench CA per upstream (HOSTILITY_PROXY_TLS_CA_<UPSTREAM>, /etc/hostility-proxy/ca). On the dev machine antivirus intercepts localhost TLS, so the Go TLS test was run under Linux.
# Session 2026-12-05 · ENV-21 · IL · A894 targets
- mock-record and connector-target in the loader; connector_ref resolved by HOSTILITY_PROXY_ENVIRONMENT_FILE (benchmark data). No environment record or route table for Fineract on this branch: #1211 carries the route table.

# Session 2026-12-05 · ENV-21 · IL · where each kind runs
- benchmark/environment/target_faults.py: split + rail driver (status_lag, contradictory_settlement). Five kinds are not runnable yet; the mock ones need a bench control from ENV-23/ENV-25.
# Session 2026-12-05 · ENV-21 · IL · crash driver
- Stacked on #1166 (feat/EXE-15-connector-runtime-tier-gate). Driver and its fake-runtime tests only. Next: a Compose Runtime once the core composes the write path.
