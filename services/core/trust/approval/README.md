# trust/approval

Verifies the separate approval token (aud `approver`) that Trust reads an approver's evidence from (TRU-15; REQ-TRU-009; INV-12, INV-25; A828.4, A832).

- Returns `confirm.VerifiedApproval` (the approver, tenant, decision, packet hash, binding hash, login time, factors and once-only id), read from the verified token only.
- ES256 only, either signature form (low-S or high-S, A2138 (4)), strict base64, header members `alg`, `kid`, `typ` only, issuer and audience exact, lifetime and skew from configuration. No number in the code (AGENT-16).
- One error, `ErrInvalid`, for every refusal.
- The claim names are a proposal to IL (the bench token issuer, A828.4). They must be agreed before either side merges (AGENT-15).
- Not wired: `confirm.Resolve` does not call it yet, the once-only `jti` column (A832) is not added, and the pack's evidence policy values are the Founders' (OD-P-150). See `status/TRU-15.md`.

Tests: `cd services/core && go test ./trust/approval`.
