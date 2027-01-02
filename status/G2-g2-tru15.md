# G2 · g2-tru15 (29 Dec 2026)

Release branch folding  [#1610](https://github.com/Noemai-org/noema/pull/1610), per the Architect's order (A2378, A941): their bases had already merged or their work belongs to one family. Merge commits of each member branch onto current main; conflicts only in status logs (kept both sides) and where main already carried a later change (main's kept).

`CheckEvidence` refuses a `jti` outside `^[A-Za-z0-9_.:@-]{1,128}$`, the form migration 0213 gives `confirmation_answer.approval_jti`; two new rows in `TestEveryWrongApprovalIsRefusedWithItsCause`. Main's later versions of `confirm.go`, `policyfile.go` and `requirement_self_test.go` (the exported self name, the schema-bound age) are kept. `go test ./trust/confirm` passes; lint, neutrality and network guard clean. The refusal makes the core stricter, never more permissive. No hand mutant was run.

Attack pass: `git diff --stat origin/main...HEAD` read; the tests below run on PG17; hand mutants are named in the PR body only where they were run.
Not done: the other open items on #1610 (reviewer steps) stay with their owners.
