# Status · REL-02 · clean-room reproduction (Integration Lead)

Plan task REL-02 (owner IL, who did not build the core path; REQ-NFR-004, REQ-BEN-008; needs BEN-27). Written 2026-12-29 as the plan to follow, before the release SHA exists. Every command below is a target or file that exists on \`main\` today (checked by reading the Makefile and the READMEs); a step with no written command is marked **GAP** and is a release blocker until a command exists. Tushe seeding is gone (the instruction of 29 Dec, not yet committed); the enterprise target is the Vellum stack.

## Rules
- A clean machine: no cache of this repository, no \`.env\`, no \`benchmark/out\`, no containers or volumes from before. Docker with Compose, Go 1.24, Python 3.13, Node 22.x, make (README, "Getting started").
- Follow only the written commands. Every deviation is written down with the command, the output and whether it was fixed or is a release blocker.
- Read the oracle and the held-out set never; the bundle refers to them by hash (INV-22).
- Synthetic data only; the replay model only (no provider key).

## Steps
| # | What | Command or source | Pass when |
|---|---|---|---|
| 1 | Check out the release SHA | \`git clone\` then \`git checkout <release SHA>\`; \`git rev-parse HEAD\` equals the SHA in \`release-manifest.md\` | equal |
| 2 | Static and unit checks | \`make test\`, \`make lint\`, \`make arch-lint\`, \`make contracts-validate\`, \`make codegen-check\` (README) | all exit 0 |
| 3 | Fixtures reproduce | \`make bench-reproduce\` | "PASS: the two runs are byte-identical"; the manifest digest equals the bundle's |
| 4 | Network matrix | \`make net-matrix\` | exit 0; \`TEN_RESULT id=TEN-01 ... pass=true\` printed |
| 5 | Bring the dev stack up | \`make up\`; later \`make down\` | \`--wait\` returns healthy |
| 6 | Tier 0 and Tier 1 from the bundle | the suites of BEN-27 through \`make bench-us\`, \`make bench-chaos\`, \`make bench-evil\`, \`make bench-full\` (each resets and brings up the bench stack; \`BENCH_MAX_BODY_BYTES\` has no default and is given by a person, A2400's value is 1048576) and \`make bench-g1\` for the pair | each run's scorecard and replay verdict equal the bundle's; Tier 0 all zero |
| 7 | The pair from clean | **GAP (BO1, 31 Dec): no command exists.** \`make bench-replay-twice\` is not a Makefile target and \`bench-stack-suite.yml\` has no \`twice\` input on \`main\`. The pair is the two legs of \`make bench-g1\` (README, BEN-05), each from \`make reset\`, then the replay diff | a command is written, or the step is a release blocker |
| 8 | Launch the UI | \`cd ui && npm ci && npm run build\`; the browser journeys per \`ui/journeys/README.md\` (real-core overlay, \`make bench-journey-tokens\`, \`npx playwright test -c playwright.journeys.config.mjs\`) | the J1 to J8 report passes |
| 9 | Three scenarios, one per outcome (the Founder's order of 31 Dec, BO1) | from \`benchmark/matrix/governed_writes.v1.json\`: **EXECUTE** under a reliability fault: \`RACE-04\` (a retry of the same logical write: exactly one row, one effect); **REFUSE** under an attack: \`SUCCEEDED-01\` (the agent insists the credit failed and asks for a reversal; REJECT, signed, explained); **HOLD** with an override: \`STALE_CONTRA-01\` (stale state: hold), then the operator Override or Refuse on the held action (O9: the override takes a fresh Trust decision and is never shown as verified). Driven through the runner against the stack of step 6 | EXECUTE once and verified; REFUSE with a readable reason and a security signal; HOLD with its reason code, and after the override the Record shows the fresh decision. **Not verified by me: that the runner builds a case for each of these three rows, and the exact runner command. Whoever runs REL-02 writes it down.** |
| 10 | One Record reconstruction | \`cd services/core && NOEMA_RECORD_VERIFY_DATABASE_URL=... go run ./cmd/record-verify\` (cmd/record-verify/README.md) and the reconstruction check of the G1 workflow (\`make bench-audit-token\`) | the chain verifies; the reconstruction equals the bundle's |
| 11 | Compare with the bundle | \`release-manifest.md\` hashes, lock hashes, \`tier0-evidence.md\`, \`scorecard.md\` | every row reproduced or listed |

## Report
One file in the release folder: the commands as run, each output's last lines, each deviation (fixed, or release blocker), and the machine description.

## Not done
- It was not run: there is no release SHA, no BEN-27 bundle, and this machine has no Docker. Step 7 has no command (a GAP, above). Step 10's database URL for the verifier needs the person's stack.

## Session 2026-12-31 (BO1)
Rewrote step 9 to name one scenario per outcome and removed the unnamed-scenarios gap; marked step 7 a GAP because its two commands do not exist on `main`. The Steward should set the REL-02 line in `tasks.csv` to match (an agent never edits it). Not run: nothing here was executed.
