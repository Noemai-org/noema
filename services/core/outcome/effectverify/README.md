# effectverify

What a connector's `find_effect` answer means for a verdict (OUT-06, slice 1). Implements REQ-VER-006 and REQ-VER-008 (slice 1 of OUT-06); INV-04, INV-19, INV-37, INV-38.

| Answer | Verdict | Absence proven |
|---|---|---|
| FOUND, predicate true | ACHIEVED | no |
| FOUND, predicate false | NOT_ACHIEVED | no |
| FOUND, predicate not evaluable | UNKNOWN | no |
| ABSENT_AUTHORITATIVE | NOT_ACHIEVED (VERIFIED_ABSENT) | yes |
| NOT_YET_KNOWN before the watch deadline | PENDING_EXTERNAL | no |
| NOT_YET_KNOWN at or after it, or no usable deadline | UNKNOWN | no |
| a failed read | UNKNOWN: `READS_EXHAUSTED` (unavailable or unclassified), `MALFORMED_READ` or `READ_REFUSED` (as the read was classified) | no |
| any other answer | UNKNOWN (`MALFORMED_READ`) | no |
| FOUND or ABSENT_AUTHORITATIVE read from before the settle window ended | treated as NOT_YET_KNOWN (the two rows above) | no |
| ABSENT_AUTHORITATIVE read at or before the in-flight horizon (A945) | treated as NOT_YET_KNOWN (the two rows above) | no |

With no settle time there is no verdict (`ErrNoSettleTime`, fail closed), and an ABSENT_AUTHORITATIVE answer with no in-flight horizon is no verdict either (`ErrNoInFlightHorizon`). Nothing is decided inside the settle window. The input has no receipt, acknowledgement or write response, and the package imports no execution, trust, adapter or database package. It adds no verdict, reason or enum value.

`Decision.Answer` (slice 2, A1091) is the find_effect answer Outcome believes, the one a finding on the Record states: ABSENT_AUTHORITATIVE only when `AbsenceProven`; FOUND when a usable read after the settle window found the effect, whatever the predicate said; NOT_YET_KNOWN when the read was not yet knowledge; empty for a failed, undated, future or stale read and for an answer of another kind. `outcome/effectfinding` writes it.

Not built (OUT-06 slice 3): the post-remedy watch, incidents and exposure release. The read port and the `VERIFICATION_READ` finding are built in [effectfinding](../effectfinding/README.md); no `VERDICT` event is written by it.

Tests: `go test ./outcome/effectverify`.

**The read's own instant (SR on noema#1186).** `Finding.AsOf` is read. A FOUND or ABSENT_AUTHORITATIVE answer counts only when `AsOf` is present and not later than `Now` (otherwise UNKNOWN, MALFORMED_READ), and, when the pack declares a freshness limit (`Input.MaxAge`, pack data; zero declares none), not older than it (otherwise UNKNOWN, INCOMPLETE_READ). A read from before the end of the settle window could not have seen the settled write: it is NOT_YET_KNOWN (PENDING_EXTERNAL until the watch deadline, UNKNOWN after it). A stale or undated read therefore cannot give ACHIEVED and cannot prove an absence (INV-04, INV-37, INV-38). The caller takes `AsOf` from the connector's `find_effect` answer and `MaxAge` from the pack; this package invents neither.

**The in-flight horizon (A945, A1013; INV-37).** `Input.InFlightUntil` is the dispatch time plus the connector's `absence_conditions.in_flight_horizon_seconds` (its qualification record or describe answer), computed by the caller as `SettleUntil` is; this package invents none. An absence is proven only by a read strictly after it: a read at the horizon or before it could miss an original write that is still in flight, so it is NOT_YET_KNOWN and proves nothing. Equal timestamps count as a trip. Only an absence needs the horizon; FOUND and NOT_YET_KNOWN ignore it. The other two conditions of A945 (the finding's record time before the decision; no contrary finding between it and dispatch) belong to the finding store and the slot release, not to this decision.
