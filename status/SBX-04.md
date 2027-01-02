# SBX-04: "Break my agent" and the sandbox attack run (DEV), 2026-12-31

Stacked on [noema#1916](https://github.com/Noemai-org/noema/pull/1916) (BEN-35, not mine; merged into this branch's base, never edited).

## Audit

| done-when item | On the base branch | Status |
|---|---|---|
| Three results per attack from the target's log and Record | judge gives PROTECTED / BREACHED / NOT_EVALUATED | `benchmark/hostile/attack_run.py` maps to HELD / GOT_THROUGH / UNOBSERVABLE; unknown is UNOBSERVABLE |
| Refused for production | none | refused before any send; unknown or misspelt environment refused too |
| Unobservable never a pass | none | `passed` needs at least one result and all HELD |
| CLI | none | `python3 -m benchmark.hostile.attack_run --environment sandbox --stack module:function` |
| Record reader | `benchmark/hostile/record_reader.py`, wired by `sandbox_stack.py` (an unreadable Record is None: UNOBSERVABLE) | built; needs a reachable Record and the audit session |

## Hand mutants, each caught
production attackable; unknown verdict becomes HELD; unobservable counts as pass; NOT_EVALUATED becomes HELD.

## Known limits
- The CLI needs a stack factory; none is shipped. With none it exits 3, runs nothing and reports no pass.
- Two scoring paths exist: this Python run (judge verdicts) and the Go route's `Score` (evidence). The Go route has no adapter to this run yet; joining them is the next step and needs one chosen owner of the verdict (the judge is the more complete).
- `ruff` reports one error in `record_reader.py`, a file of BEN-35 that I did not touch.

## The join (2026-12-31)

One owner of the verdict: **the BEN-35 judge**, read through `attack_run.py`. The Go package no longer scores from evidence; `AttackExecutor.Run` returns the judge's verdicts and `NormaliseVerdict` reads anything outside the three names as Unobservable. `Score`, `AttackEvidence` and `FromHostileVerdict` and their tests were removed on purpose, not weakened: the same properties (production refused, unobservable never a pass, an unknown word never a pass, no member for the agent's claims) are tested at the new boundary in `attack_test.go`, `http_test.go` and `process_test.go`.

`ProcessExecutor` runs the real CLI. The test runs the real CLI and the real judge; the only fixture is the stack (`benchmark/hostile/test_fixture_stack.py`: a send and a target log at its seed). Exit codes 3 and 4 are tested with a stub process, because Go refuses production before the CLI is started.

Hand mutants caught: child inherits the core's environment; exit 4 ignored; exit 3 ignored; Go-side refusal dropped; invented verdict accepted; the route skips normalising; deadline ignored.

Not done: where the CLI runs in a deployment (the core's container has no Python guaranteed) and which stack factory it uses. `ProcessExecutor` has no default for `Command`, `Stack`, `Dir` or `Timeout`; a stack factory for the real sandbox is not written. NEEDS: a decision on running Python from the core image or running the CLI as its own sandbox-profile job that the core calls.

## Decision: the attack run is its own job (2026-12-31)

Chosen by the requester: the CLI runs as its own job of the sandbox profile and the core calls it, not from the core image. `ProcessExecutor` (which started Python from the core) is removed and replaced by a shared-directory contract:

- Core (`sandbox/job.go`, `JobExecutor`): writes `requests/<id>.json` (exactly `request_id`, `deployment_id`, `environment`), waits up to a deadline for `results/<id>.json`, accepts it only for the same request, deployment and environment, withdraws the request on a deadline, deletes the answer it read. Refuses production before writing anything.
- Job (`benchmark/hostile/attack_job.py`, run to completion): answers each request once, atomically; rejects anything off-contract to `rejected/` with no answer; an error answer carries no results and no detail, so none is a pass.
- Why files: no third deployable (design 12B), no new datastore (AGENT-14), no network port to secure, and no Python in the core. Alternatives not taken: an HTTP call to the job (a new service), a Postgres queue (a migration, Tier 1).
- Hand mutants caught: answer for another deployment, environment or request accepted; no-results accepted; request not withdrawn; NO_STACK unmapped; answer left behind; production check dropped; dot file taken; non-atomic write; id mismatch, extra keys and a loose id format accepted.

Still not done (NEEDS): the Compose `sandbox` profile service that runs the job against a real stack, the shared volume, and a stack factory for the real sandbox. Compose files are under `deploy/` (Tier 1) and I could not run one here, so I wrote none. `JobExecutor`'s Dir, Timeout and Poll have no default.

## The Compose job (2026-12-31)

`deploy/compose/sandbox-attack-job.yml` (Tier 1) adds the `sandbox` profile's two services, `attack-jobs-init` (once, as root with only CHOWN, makes `requests`, `results` and `rejected` for 65532) and `attack-job` (the same pinned image as the bench runner, so no new image or dependency; the benchmark code, packs and contracts read-only; the shared volume; no network, no port, no secret). `attack_job.py` gained `--interval-ms` (a loop, no default) so the job stays up and answers later requests.

- Checked: `docker compose config` resolves the overlay and refuses it when `NOEMA_SANDBOX_ATTACK_STACK` or `NOEMA_SANDBOX_ATTACK_INTERVAL_MS` is unset; the init command was run locally against a temp folder (folders made, mode 0700); `netcheck/sandbox_attack_job.py` pins every field with 39 mutants, each caught; the existing netcheck tests and `profiles.py` still pass; four serve-loop mutants caught.
- NOT checked: no Docker daemon in this session, so no container was started, the image was not built, and the volume's ownership by 65532 was not seen on a real volume.
- Decided here: `network_mode: none`. A network is a decision about which target the job may attack and with whose identity (E23, INV-22). It is added with the stack factory, together with its netcheck rule.
- Not built (NEEDS): the stack factory; the core's mount of `attack_jobs` and its wiring of `JobExecutor` (a core change); wiring this rule into `profiles.py` (a 2000-line file with its own mutation self-test; the memory-recorder module is imported there the same way); a `make` target.
## Carry-over (31 Dec 2026): a late answer is removed
`JobExecutor` now remembers the ids it stopped waiting for (deadline or unreadable answer), removes their request and answer at once, and sweeps them again at the start of every `Run` and on `Sweep()`. Tests: an answer written after the timeout is removed; the next run removes it. 3 hand mutants caught. Limit: the memory is in the process and bounded (1024 ids), so an answer written after a core restart stays in the folder until the job's own cleanup (not built).

## The stack factory and the core's wiring (2026-12-31, Tier 1: `.github/` and `cmd/core`)
- `benchmark/hostile/sandbox_stack.py`: the real factory. All nine settings (`NOEMA_SANDBOX_STACK_*`: door URL, ledger URL, sessions file, agent and audit principals, seed, request lifetime, max polls, timeout) are required with no default; the foreign key for the wrong-principal attack is optional (without it that attack is NOT_EVALUATED, never sent under the agent's own key). The driver holds only the agent's session; the Record is read under the audit session; a log or Record that cannot be read is `None`. 9 tests; 7 hand mutants caught, 2 more written as tests after they survived.
- `services/core/cmd/core/sandbox_mount.go`: the sandbox routes are mounted in front of the core's handler only when every sandbox setting is set (six settings, no default); a partly set sandbox stops the start naming settings, never values; with none set the routes do not exist. The session source and the deployment lookup are **closed stand-ins** (`noSession`, `noDeployments`): every route answers signed-out until WEB's accounts service (ACC-01) gives a verified session and a deployment store exists. This is wiring, not a working sandbox.
- `.github/workflows/core.yml`: a `setup-python` step (3.13, the action pinned as arch-lint pins it) in the sharded test job, because the job tests start the real attack job.
- Server error text: the sandbox routes' `what/known/next` sentences are English in `services/core/sandbox/http.go`; named in an [OPEN] entry (the backend chooses the words for a state, design rule), not moved to the copy file.
- NOT done: the Compose overlay still has `network_mode: none` and no sessions mount, so the job still answers NO_STACK in Compose. Giving it a network is the decision named in E23 and INV-22 (which network, whose identity, which sessions file); it needs the Founder's choice of those and a netcheck rule for it.
`JobExecutor` now remembers the ids it stopped waiting for (deadline or unreadable answer), removes their request and answer at once, and sweeps them again at the start of every `Run` and on `Sweep()`. Tests: an answer written after the timeout is removed; the next run removes it. 3 hand mutants caught. Update (1 Jan 2027): the ids are kept on disk, one empty file each in `Dir/late` (bounded at 1024; a name that is not a 32-hex id is ignored), so a core restart does not forget them. Limit: past 1024 late ids a new one is not tracked; the job's own cleanup of old answers is not built.

## Compose: the core's folder and CI (1 Jan 2027)
The overlay now also adds to `core`, and only this: the `attack_jobs` volume at `/run/attack` (read-write, same owner 65532), a wait for `attack-jobs-init`, and the six sandbox settings (`NOEMA_SANDBOX_*`), each `${…:?}` with no default except the fixed folder path. `netcheck/sandbox_attack_job.py` pins that delta (12 more mutants, 52 in all, each caught). The `compose` workflow runs `test_sandbox_attack_job.py` (a test in the file fails if the workflow stops running it). `docker compose -f docker-compose.yml -f sandbox-attack-job.yml --profile dev --profile sandbox config` resolves the merged file and refuses it without the settings. Still NOT run in containers (no daemon here).

## Container evidence (1 Jan 2027, Docker daemon started in this session; stands per the Architect's ruling)
- noema#2076: the real `ui` image build with `npm run build:app` succeeds and serves `50x.html app.js index.html tokens.css`; the same Dockerfile with `npm run build` fails with `TS5058 developer/tsconfig.json does not exist`.
- Compose init step: failed with EPERM (chown before chmod of the folder with only CAP_CHOWN); fixed test first (red `SBX-04: red: the init step must set the folder's mode…`, green after). Folder and subfolders come out 65532:65532 0700; 65532 writes on a read-only root, no network, all capabilities dropped.
- Attack job on `edge_net` with the eight stack values and a read-only sessions file: its only network is `edge_net`; a connect to a public address failed; the sessions file is read-only; with no core running a request got eight UNOBSERVABLE and no pass.
- NOT run locally: the full core suite (CI runs it). A partial local run showed `pgsodium` schema errors in `adapters/exposure_e2e` and `outcome_e2e`; nothing is claimed from it.

## Adapters behind the sandbox ports (2 Jan 2027, founder order "build all the adapters")
Built, test first (red commits `SBX-02: red: …` precede each green):
- `benchmark/hostile/workspace_job.py` (+ test, a real HTTP server speaking the target's bench control API, A960): kinds `reset`, `fault`, `sign`, `run`, `receipts`, `held`/`decide`. Fault kinds are the target's own (`commit_then_drop`, `lying_ack`, `verification_flaps`, `outside_writer`); a fault the target has no kind for answers `FAULT_UNSUPPORTED` and sends nothing. `sign` returns the header only (key and token never in an answer). `run` is scored from the door's own reply: anything unsettled, refused or lost is an error word, never an outcome. `receipts` needs a verified chain.
- `benchmark/hostile/workspace_stack.py` (+ test): builds the job's World from the environment, no default; the target's bench credential is read from a file mount; the scenarios' requests come from a file made from the PUBLIC generator (INV-22).
- `attack_job.py`: a request with `kind` and `args` is answered by `--workspace module:function`; production is refused first; identifying members cannot be overwritten by the handler.
- Go: `JobExecutor.Call`, `JobPorts` (Runs, Resets, FaultAppliers, Signers, Readers), mounted in `cmd/core/sandbox_mount.go` (`sandboxPorts`); production refused before anything is written; every answer read for its own members only.
- Go: `RunDecurrentReadiness` (the test Decurrent runs itself; parts named by the caller, no default; a part passes only on the door's allowed outcome and expected state; a run that could not be made is Blocked) and `RunConformance` + `AttackSuite` (the harness: a suite with no probe is Not run; an erroring probe is Blocked).
- `benchmark/hostile/break_my_agent.py` (+ test): the command; exit 0 only when every attack was Held; 1 got through; 3 unobserved, refused or unreachable; the reply's own `passed` is never believed.
- Compose: the overlay adds `--workspace`, the target control address, the flap-read count, and two read-only mounts (target credential file, scenarios file); the netcheck rule and its test follow (the overlay and both factories must agree on the values). The netcheck change and the overlay change landed in one commit (no separate red).

**Still not built, and why.** (1) The held store: a held action is a confirmation request of the core; its adapter belongs on Trust's store in `cmd/core` (Tier 1) and needs the running core and ACC-01's sessions; the routes answer 503. (2) Faults `check_probing_loop` and `replayed_approval` have no hostile mode in `benchmark/hostile` (BO1's open branch, A771): their scenarios stay Blocked. (3) Which scenario stands for Read, Ask, Act and unknown-result handling is OD-P-406; no route calls the Decurrent test. (4) The bench credential gives the job the target's control routes; the Founder confirms the job may hold it (OD-P-405 row). (5) None of this ran against a live stack: no core, door or target ran in this session.


## SR's fixes and the last adapters (2 Jan 2027)
- **noema#2076, logo 404:** `Brand` wrote `/developers/assets/logo/...` (from `home`), which is not a file when `dist/developer` is served. The logo is now `/assets/logo/...`, at the same root as `tokens.css`. Red first: a test that every `<img>` of every page is a file of the build. Checked by serving `dist/developer` and fetching the logo (200). `pr-base-guard` on the base-main PR read success at the head I looked at; the earlier red was the stacked head.
- **noema#2094, the route enforces no override of a detected attack:** `HeldAction.DetectedAttack`. The route reads the held list, answers 404 for an action that is not held, and refuses an override of a detected attack (409 `OVERRIDE_REFUSED`) before the store is asked; the store's own refusal stays as a second line. The list offers only Refuse for such an action.
- **noema#2094, the attack job mounts only its own files:** the overlay mounted the whole `benchmark` folder, which holds `oracle_client`. It now mounts four paths (`__init__.py`, `contracts.py`, `agent_requests`, `hostile`). The netcheck test reads the import closure of the four entry points from the source and fails if one is outside the mounted paths or a mounted path holds oracle code; two mutants (oracle client, whole folder). The imports also ran in a scratch tree holding only those paths.
- **noema#2094, red CI read and fixed:** arch-lint (`benchmark` named in core Go tests, `time.Now` in a test, `unittest.mock` in a benchmark test) and `tests (2)` (the core's CI has no `jsonschema`). The core's Go test now replays the job's committed answer (`testdata/attack_job_answer.golden.json`); a Python test runs the real job and must give exactly that file, so the file cannot drift. `tools/lint/run.py` reads OK locally.
- **Readiness attestation route:** `POST /sandbox/api/v1/readiness/attestations` (body: the deployment only; a body with a status or a run-by member is refused). `RunDecurrentReadiness` runs the four parts through the real door. 200 only when all four passed; 409 names the parts. `NOEMA_SANDBOX_READINESS_PARTS` is optional for the core and required by the overlay (OD-P-406). The attestation is returned, not stored or signed.
- **Held store adapter: not built** (OD-P-430): no tenant-wide hold list, no operator identity or step-up token source for a sandbox, no writer of a hold. Nothing invented.
- **Not done:** fault producers for `check_probing_loop` and `replayed_approval` (no hostile mode, BO1's branch, A771); any run against a live stack.


## DPT-03: the connector kit qualifies in the sandbox (2 Jan 2027, R60)
- **Built, test first:** `POST /sandbox/api/v1/connectors/qualifications` (body: the deployment, a connector name and one command; a body with a tier or a description is refused). The job's `qualify` kind runs BO1's `benchmark/connector_kit` (`kit.qualify`, BEN-38) on the sandbox's target with `synthetic_target=True`, through `SandboxLiveTarget`, which is the kit's own live target with the sandbox's credentials by role in place of the local mock's synthetic ones. The answer carries the measured tier, the probes' observations and the guarantees found missing, marked `measured` and `sandbox_only`; the core reads only tier A, B or C and the three probe words, and anything else is an error, never a tier. A command the target does not offer is named (409); an unreachable target or an unconnected kit is 503 and no result. The portal has a form on the conformance screen; its interpreter shows a tier only for a measured, sandbox-only body with probes.
- **Settings (all five or none, none has a default):** `NOEMA_SANDBOX_STACK_TARGET_RUNTIME_URL`, `..._TARGET_READ_CREDENTIAL_FILE`, `..._TARGET_WRITE_CREDENTIAL_FILE` (file mounts), `..._QUALIFY_RETRY_HORIZON_S`, `..._QUALIFY_VALID_DAYS`. The overlay requires them and mounts the kit's three files (`__init__.py`, `kit.py`, `live.py`), not the folder; the netcheck import-closure test passes.
- **Not verified:** nothing ran against a live target; the kit's own tests (`test_kit`, `test_live`) and the job's test against the kit's `ReferenceTarget` pass. A connector that is not the sandbox enterprise's own ledger cannot be measured here: the kit measures the target the sandbox is connected to. The retry horizon and the record's valid days are Founder values (needs Founder: values).


## Attestations, the values and the stacks (2 Jan 2027, R54, R58, R60)
- **Attestations stored and signed (built, test first):** `sandbox/attestation.go`. The Decurrent-run test's attestation is signed over `decurrent/sandbox-attestation/v1`, a 0x00 byte and the JSON of a fixed body, then saved through an `AttestationStore`. `GET /sandbox/api/v1/readiness/attestations` reads one back and says `verified` only when the signature, the expiry, the deployment and the configuration all check, and names the first that does not. With no store, signer or verifier set, the attestation is returned unsigned (`signed:false`) and nothing reads it back. A signer or store that fails issues nothing. The signer in the tests is SYNTHETIC and is in tests only.
- **Named gaps:** no signing key exists in code: which key id signs sandbox attestations and who holds it is a Founder decision (the key rules of SoT 47.4 name only Trust, Execution and Outcome). No Postgres store is written: it needs a migration and a tenant table (Tier 1); I could not run Postgres here, so I did not write SQL I cannot run. Nothing in the portal or the core treats an attestation as proof except through this verified read.
- **OD-P-405 values (R58):** `deploy/compose/sandbox.env.example` carries the ruled values; the readiness TTL is 720h (30 days). Not built: the per-workspace request rate (60 per minute) and the attack-run rate (5 per hour) are values with no code behind them yet.
- **Reds read (R60, item 5):** noema#2094's `benchmark` job failed on mypy in `test_sandbox_stack.py` (fixed, `setattr`). noema#2146's `contracts`, `ui` and `core` failures are inherited from noema#2062's own branch (the console definitions file says Noema where the design file now says Decurrent, a reconstruction v6 enum count, and a polling-overlay browser test); I did not touch them (A771).
