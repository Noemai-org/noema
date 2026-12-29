# status/SEC-21-qualsig-publish.md

Task: SEC-21 (qualsig publish slice; closes CONFLICT 3 of `status/SEC-21-qualsig.md`) · Ruling: A2010, the IO's option (b) of 25 Dec 2026 · Owner: IO (sub-agent) · Date: 2026-12-25
Branch `feat/SEC-21-qualsig-publish`, cut from `origin/feat/SEC-21-qualsig-ed25519` (head 87a80ce6c, PR #1853, itself stacked on #1777). Draft PR stacked on #1853.
REQ: REQ-SEC-005, REQ-OPS-006 · SoT: INV-03, INV-29, §47.4 · no contract, migration or dependency change.

## Session 2026-12-25 · what changed

The core refuses an empty qualification public-key directory; only the `cmd/ops` process wrote the `.pub` files, and only when it started (the optional overlay). So `make bench-up` without `NOEMA_BENCH_OPS` could not start the core (CONFLICT 3). Now:

- `ops publish-qualification-keys` (new file `services/core/cmd/ops/qualpublish_mode.go`; `main` passes `os.Args[1:]` to `runCommand`): reads three settings (ring directory, public directory, overlap), calls `loadQualificationSigner` (the normal start's code: ring load with the loader's permission checks, `publishPublicKey` (O_EXCL, never over a different key, no links), read-back through the core's own loader, probe signature and verification under the newest key), prints one line and returns. It does not call `loadSettings`, `build`, `loadPools` or `net.Listen`. Any other argument is refused with "unknown command"; no argument is the normal start, unchanged.
- bench stack: one-shot `qualification-keys-publish` (same image, entrypoint `ops`, command `publish-qualification-keys`, `network_mode: none`, user 65532, read-only root, `cap_drop: [ALL]`, `restart: "no"`, no secret, no port, three settings; mounts the ring read-only and the public directory writable). The core `depends_on` it (`service_completed_successfully`); so does `ops` in `bench-ops.yml` (two writers of one `.pub` could read each other half written: `publishPublicKey` creates with O_EXCL and writes after, not atomically).
- `docker-compose.yml` (base profiles): not changed; it carries no qualification setting (grep).

## Audit (AGENTS §3a)

| done_when | What `origin/feat/SEC-21-qualsig-ed25519` has | Missing | Now |
|---|---|---|---|
| The default bench core can start with no ops overlay | `bench-stack.yml`: core reads `qualification_public_keys` read-only; only `ops` writes it; no `depends_on` | a writer before the core | `qualification-keys-publish` + `depends_on` |
| Publish with the normal code path, never over another key | `cmd/ops/qualifications.go` `loadQualificationSigner`, `publishPublicKey` (tests `qualpublish_test.go`) | a way to run it without the listener | `runCommand` / `publishQualificationKeys` call the same function |
| No listener, no DB, no operator-token settings | `loadSettings` requires all 17 settings; `build` opens pools | | three settings only (test records every name read) |

Overlap check (REST file lists, 25 Dec): `services/core/cmd/ops/main.go`, `README.md`, `deploy/compose/bench-stack.yml`, `bench-ops.yml`, `netcheck/profiles.py` — read from the open PR file lists before pushing: see the PR body. Stacked on #1853, which holds the files I edit; a later PR that touches them resolves at merge.

## Red first

1. `4189f2a0f` (netcheck pins). `python3 -I deploy/compose/netcheck/profiles.py` exit 1: "the service 'qualification-keys-publish' is missing" and "the core must wait for qualification-keys-publish to complete successfully" (bench, bench+Intron, bench+ops, bench+publisher) and "ops must wait for qualification-keys-publish" (bench+ops). Output kept in the scratchpad (`qp_red_netcheck.txt`).
2. `3311bd04e` (Go tests against a stub that returns "ops: not implemented"): `go test -race ./cmd/ops/ -run 'PublishOnly|OnlyTheKnown|NoArgument'`: 6 FAIL (publishes and exits; reads three settings only; opens no listener; names every missing setting; twice is a no-op; no argument is the normal start). The refusal tests pass against a stub that always errors; the hand mutants below are their red. (`qualpublish_main_test.go` and `TestPublishOnlyUsesTheOverlapItIsGiven` were added after, with the green, each killing a mutant that survived.)
3. Green: `2bdca1a68` (Go), `052072c05` (deploy). Red runs were local: "red not observed in CI" for both (A770); SR does not read until CI shows the red commits' own runs, or they are re-run.

## Tests (REQ-SEC-005, REQ-OPS-006, INV-03, INV-29, AGENT-16)

`qualpublish_mode_test.go`: publishes and exits (file content, mode 0444, nothing else in the directory, no seed in file or output, no "listening", the core's loader accepts it); reads only the three settings (listener, DSN, key, timeout and TLS settings present and invalid are ignored; `Env.ReadDir` is nil); binds nothing (the listener address given stays free); never overwrites a different `.pub` (file unchanged, error holds no key); refuses a missing, empty, wrong-mode (0644), non-hex or over-overlap ring and an absent public directory, publishing nothing; refuses a revoked newest key; names every missing setting and refuses overlap `0 1000 -1 x 1.5 " 2"`; the overlap is the setting's (1 refuses two keys, 2 and 3 accept); twice is a no-op (content and mtime equal) and the normal start accepts the directory; any other argument is "unknown command" and publishes nothing; no argument is the normal start and names its settings. `qualpublish_main_test.go`: the test binary re-runs itself as `main` (child process): `publish-qualification-keys` exits 0 with no "listening" and again on a second run; a missing ring, no settings or an unknown argument exits 1 and publishes nothing.

Crash mid-publish: not testable without injecting a fault into `publishPublicKey`, which would change the normal path. **Observation:** the normal path writes with O_EXCL then `Write`, no temp file and rename, so a crash between create and write leaves a short `.pub`; the next run then stops ("another key already stands"). The directory is a named volume: the operator removes the file. Not changed here (the brief says publish exactly as the normal start does); a follow-up (create a temp file and `link` it into place) is the fix, owner EL/IO.

## Hand mutants (cmd/ops, observed: `go test -count=1 ./cmd/ops/`)

| # | Edit | Killed by |
|---|---|---|
| M1 | unknown argument -> `run(...)` (falls through to the listener) | `TestOnlyTheKnownCommandIsRunAndAnythingElseNeverServes` (first survived: it only checked an error; now checks "unknown command") |
| M2 | `len(args) == 1` -> `>= 1` (extra argument accepted) | `TestOnlyTheKnownCommandIsRunAndAnythingElseNeverServes` |
| M3 | missing-settings check off | `TestPublishOnlyNamesEverySettingItIsMissingAndRefusesABadOverlap` |
| M4 | overlap regexp check off | same |
| M5 | load error swallowed (`return nil`) | `TestPublishOnlyNeverOverwritesADifferentPublicKey`, `...RefusesAMissingOrEmptyOrBadRing...`, `TestTheOpsProcessExitsOneOnARefusal...` |
| M6 | also requires the listen address | `TestPublishOnlyPublishesThePublicKeysAndExits`, `...ReadsNoSettingBeyond...`, `TestTheOpsProcessPublishesFromItsCommandLine...` |
| M7 | serves (`run`) after publishing | the same three |
| M8 | no argument publishes instead of serving | `TestNoArgumentIsTheNormalStartAndStillRequiresEverySetting` |
| M9 | overlap hard-coded to 2 | first survived; killed by `TestPublishOnlyUsesTheOverlapItIsGiven` |
| M10 | `main` passes nil arguments | `TestTheOpsProcessPublishesFromItsCommandLineAndExitsZero` |
| M11 | `publishPublicKey` O_EXCL -> O_TRUNC (overwrites) | `TestPublishOnlyNeverOverwritesADifferentPublicKey`, `TestPublishOnlyTwiceIsANoOp`, `TestOpsRefusesToStartWithAKeyTheCoreWouldNotTrust` |
| M12 | the read-back probe skipped | `TestOpsRefusesANewestKeyThatIsArchivedWhileAnOlderOneIsActive` |
| M13 | a different existing key accepted | `TestAPublishedKeyIsNeverOverwrittenByAnotherUnderTheSameName` |

Deploy mutants: `profiles.py --self-test` "519 mutations; every one is caught" (was 499); the new ones are the `the publisher ...` and `the core does not wait for the qualification key publisher` cases (22: missing, network, port, root, capabilities, writable root, restart, secret, command, entrypoint, image, extra and missing setting, changed overlap, ring writable, public directory read-only, extra volume, no wait for core-keys-init, ops without the wait).

## Adversarial QA

- `go test -race -count=1` (Go 1.24.13): `./cmd/ops/...` ok; with the pgsodium shim (reverted, not committed): `./cmd/core ./cmd/ops/... ./execution/connector/... ./execution/signing/... ./platform/sigverify/...` all ok, including `TestTheWholeCoreComposes…` in `cmd/core`.
- The qualsig boundary test failed once on my README sentence (it names the settings); fixed by rewording; `./execution/connector/qualsig` ok.
- netcheck: `profiles.py` exit 0; `--self-test` ok; `python3 -I` of the four `test_*.py` in `netcheck` OK; `test_secrets_local.sh` ok; tools/ci: `check_env_refs`, `check_pins`, `check_secret_refs`, `check_workflow_permissions`, `check_no_rapid_files`, `check_added_file_size` (base..HEAD), `neutrality_guard` exit 0, `test_stack_check_services` (90 OK), `test_compose_entrypoints_exist`, `test_core_image_has_no_publisher`, `test_safeguards_wires_every_ci_test` OK; golint `[]`.
- Try to break: an attacker who sets listener or DB settings gains nothing (ignored); an unknown or extra argument never reaches the listener; a different `.pub` is never replaced; the ring is read-only in the one-shot and the shell-less image runs no extra command; the one-shot has no network, no secret and no capability; the core still never mounts the ring. Replay: twice is a no-op. Wrong key mode, non-hex, empty, missing: refused, nothing published.

## Not run

Docker (none in this sandbox): the compose ordering, the volume ownership (`core-keys-init` gives `/out/qualification-public` to 65532; the one-shot runs as 65532) and the one-shot's exit code are checked statically only. The `bench-gw1-stack` run in CI is what proves that `make bench-up` without the ops overlay now starts the core. CI itself: read after push, see the PR.

## Pre-work for the next agent

- Exact next step: when #1853 merges, retarget this PR to `main`. Optionally make `publishPublicKey` atomic (temp file then `link`) in its own PR.
- Do not touch: `qualifications.go` `publishPublicKey` semantics in this PR.

## Index rows to add

- `services/core/cmd/ops/README.md`: done here. `docs/architecture.md`: `cmd/ops publish-qualification-keys` → REQ-SEC-005, REQ-OPS-006 → INV-29; bench one-shot `qualification-keys-publish`.

# Session 2026-12-28 · SEC-21 · IO: the publish-only failure names its cause (SR2 on noema#1854)

## Session summary
- What changed (PR noema#1854): `ops publish-qualification-keys` no longer drops the cause of a failure. `publishCause` (`cmd/ops/qualpublish_mode.go`) gives a wrapped file-system error as its operation and reason (`open: no such file or directory`), never its path, and any other error of the ring, the publication or the probe as it is (those are already written without a path or a key). The setting is still named.
- Tests: `TestPublishOnlyFailureNamesItsCauseAndNeverAPathOrAKey` (`qualpublish_cause_test.go`; REQ-SEC-005, INV-29, AGENT-13): red at the commit before this one (not observed in CI: queue, A770; first failing assertion: `the error does not name its cause "no such file or directory"`), green here. `go vet`, `gofmt -l` and `go test ./cmd/ops` pass locally.
- Not changed: A1737 re-run results for the earlier reds were posted by IO on 26 Dec (PR comment).

## 2026-12-29 · base merged (IO)

- Merged `feat/SEC-21-qualsig-ed25519` ([#1853](https://github.com/Noemai-org/noema/pull/1853), `8266fd19b`) into this branch, no rebase. Conflicts, resolved as a union: `deploy/compose/netcheck/profiles.py` (the base's `tenant-init-admin`, its smaller `SIDECARS`, `ORACLE_SIDE`, `PROVIDER_SIDE` and profile sets, with `qualification-keys-publish` kept in each; ops waits for both the admin registrar and the publisher), `cmd/ops/main.go` (`runCommand` with the base's `ReadFile`), `cmd/ops/README.md`, and `cmd/ops/qualpublish_main_test.go` (one `TestMain`: the re-exec marker, else `testpg.Main`, since the base's `modes_test.go` also defined one; its line is removed).
- Checked: `go vet ./...` clean; `cmd/ops` tests pass (pgsodium shim, not committed); `profiles.py --self-test` passes (668 mutations caught).
- Attacked: nothing new in this PR's logic; the check is that the union drops no mutation of the compose self-test and keeps the one-shot's dependency.
