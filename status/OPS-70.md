# Status · OPS-70 · main red on compose-scripts: the grantdrill job's image test did not know the bench-tools stage

## State
- Done in this pull request: `deploy/compose/test_grantdrill_job.py` accepts a Dockerfile with more than two stages as long as every `FROM` is pinned by digest, and its "no grantdrill or policypublish entrypoint" guard no longer matches the new bench-only command `policypublisher` (BEN-03, A796, A813).
- Red evidence: `compose-scripts` on `main` at `4ad4835` (run 46789778728), `test_the_image_still_starts_the_core_as_the_nonroot_user_from_the_pinned_bases`: `3 != 2`, then, once the count was right, `ENTRYPOINT ["/usr/local/bin/policypublisher"]` matched `policypublish`.
- Not weakened: two mutants fail the test as they should: the bench stage with the entrypoint `policypublish`, and the bench stage with its digest removed.

## Messages
None.

# Session 2026-12-02 · OPS-70

## Session summary
- What changed (PR links): see the pull request that carries this file.
- Why: main red on `compose-scripts` after noema#1121 added a third pinned stage and a new command to `services/core/Dockerfile` without updating SEC-09's image test.
- Risks, and how they are contained: a test changes, not the Dockerfile; every base must still be digest-pinned and the two commands that must never be an entrypoint still may not be.
- Tests added (REQ, INV, US or EC IDs): the existing test is made exact in two ways (REQ-SEC-005, INV-25). Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: none.
- Open questions (owner): none.
- Files to read first: `services/core/Dockerfile`, `deploy/compose/test_grantdrill_job.py`.
- Do not touch: the Dockerfile's bench-tools stage (IL's, BEN-03).
