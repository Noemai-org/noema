# cmd/policypublisher

**What it does.** The bench-only policy publisher (BEN-03, ENV-04; REQ-TRU-005, REQ-OPS-003, REQ-TST-004; INV-09, INV-12, INV-22; rulings A791, A796, A799). SYNTHETIC. The benchmark runner holds no credential and cannot publish a policy; it asks this process, and this process runs `policypublish` (TRU-02) with its **own** credentials: a database login's DSN file and the `core-trust` key directory, both read-only mounts. No operator certificate is involved (A796). It never runs outside the bench profile and publishes no port.

**Route.** `POST /v1/bench/policy-publish` with `{"document_id", "run_id", "case_id"}` (the three are short identifiers; nothing else is accepted; a body over `NOEMA_POLICY_PUBLISHER_MAX_BODY_BYTES` or with an unknown field is refused). Answers: `{"result":"published"}` or `{"result":"already_published"}` (200) are the only ones that count; anything else is `refused` (400, 403, 405, 409) or `error` (502) with a fixed reason. No path, DSN, login, key or command output is ever in an answer. No other route exists.

**The allowlist (A796, A799).** One document: `NOEMA_POLICY_PUBLISHER_DOCUMENT_ID` (the bench: `fin.pol@3.2`); any other id is refused before anything runs. The pack file it publishes (`NOEMA_POLICY_PUBLISHER_PACK_FILE` in `NOEMA_POLICY_PUBLISHER_PACK_DIR`, read-only) is **pinned by SHA-256** (`NOEMA_POLICY_PUBLISHER_PACK_SHA256`): each request reads the file once, checks those bytes, writes exactly those bytes to a private directory (a tmpfs `/tmp`, removed afterwards) and gives the command that copy, so a file replaced on the host after the check cannot reach the command (Codex on noema#1121). A changed, oversize or missing file is refused (`pack_not_pinned`). The command's own answer must name the same policy, so a command that published another version is not reported as published.

**One publish per run ID (A799).** The first request of a run executes `policypublish` once, whatever its outcome (its one execution is spent before it starts). Later requests of the same run (the runner asks once per case) are answered `already_published` if that execution published, or `refused` / `run_already_tried` if it did not, and run nothing. State is in memory: a restart gives a run its one execution again, and `policypublish` is idempotent (`already_published`).

**SYNTHETIC header (A813, AGENT-25).** A request must carry `X-Noema-Synthetic: true` or nothing runs (403, `not_synthetic`); every answer carries it back, refusals and 404s included. The runner's client must send it and check it on the answer (BO's `benchmark/runner/policy.py`).

**Not in the production image (A813).** `policypublisher` is built into the `bench-tools` stage of `services/core/Dockerfile` (`docker build --target bench-tools services/core`), which is not the last stage, so the core's image never holds it; `tools/ci/test_core_image_has_no_publisher.py` pins that.

**Credentials.** The command runs with an empty environment; its DSN and keys are files (`--dsn-file`, `--key-dir`), never arguments. The settings below carry only paths and bounds.

| Setting (all required, no defaults, AGENT-16) | Meaning |
|---|---|
| `NOEMA_POLICY_PUBLISHER_LISTEN_ADDR` | `host:port`; the bench: its own interface, never published |
| `NOEMA_POLICY_PUBLISHER_DOCUMENT_ID`, `_TENANT` | the one approved document; the tenant it is published for |
| `NOEMA_POLICY_PUBLISHER_PACK_DIR`, `_PACK_FILE`, `_PACK_SHA256` | the pack, read-only, and its pinned hash (64 lowercase hex) |
| `NOEMA_POLICY_PUBLISHER_DSN_FILE`, `_KEY_DIR`, `_KEY_MAX_ACTIVE` | the helper's own login file, the `core-trust` key directory, the rotation overlap |
| `NOEMA_POLICY_PUBLISHER_BINARY` | absolute path of `policypublish` in the same image |
| `NOEMA_POLICY_PUBLISHER_RUN_TIMEOUT_MS`, `_HEADER_TIMEOUT_MS`, `_READ_TIMEOUT_MS`, `_MAX_BODY_BYTES` | operating limits of one run and of the listener |
| `NOEMA_POLICY_PUBLISHER_MAX_RUNS` | the most run IDs it remembers (A813): a full map refuses a new run (`run_limit`, 503) and never forgets an old one, which would give it a second execution |

**Not built here.** The 3.2 pack file and its hash (no `fin.pol@3.2` pack document exists in `packs/` yet; the hash is supplied when it does, never invented); a login with narrower database privileges than `trust_rw` (needs a migration, DEBT-63).

**Tests.** `go test -race ./cmd/policypublisher/` from `services/core/` (a fake runner; the exec path is tested with a script).
