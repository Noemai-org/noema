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
| a failed read, or any other answer | UNKNOWN | no |

Nothing is decided inside the settle window. The input has no receipt, acknowledgement or write response, and the package imports no execution, trust, adapter or database package. It adds no verdict, reason or enum value.

Not built (OUT-06 slices 2 and 3): the read port and the verifier calling `Decide`, the `VERIFICATION_READ` and `VERDICT` events, the post-remedy watch, incidents and exposure release.

Tests: `go test ./outcome/effectverify`.
