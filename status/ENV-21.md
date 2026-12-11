
# Session 2026-12-05 WAT · ENV-21 · IL · proxy routes (noema#1211)
- Read routes for the Vellum targets in `routes.vellum.json`, with `strip_prefix`; classified read-only in the oracle's request log.
- Open: write routes (CONFLICT block on noema#1211, owner B); Fineract TLS trust; Compose upstreams; `mock-record` and `fineract` fault targets (CON-10); P1 to P8 driver (needs EXE-15).

# Session 2026-12-05 · ENV-21 · IL · write routes and attempt log
- Vellum write routes classed "write"; strict query and path; GET /control/v1/attempts (A903). monetary_calls also counts a write that got no answer. Effects from target state: no counter reads it yet.
- Bench CA per upstream (HOSTILITY_PROXY_TLS_CA_<UPSTREAM>, /etc/hostility-proxy/ca). On the dev machine antivirus intercepts localhost TLS, so the Go TLS test was run under Linux.
