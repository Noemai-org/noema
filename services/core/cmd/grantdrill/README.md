# services/core/cmd/grantdrill

Date: 2026-12-06 · Status: built drill command with tests; a Compose job runs it

## What this is for

Proves that rotating Trust's Ed25519 grant key (HMAC until SEC-20) does not reject a valid grant or accept a forged one. `grantdrill --work DIR` (an existing, empty directory) makes two synthetic seeds, writes the three states an operator goes through (old key; new and old; new alone with the old key in the archive of retired public keys), opens each as the core does (`trust/custody` for the signer, `platform/sigverify/keydir` for the verifier), issues a grant every 30 simulated seconds for 90 simulated minutes, and verifies each live grant at every tick plus a set of forgeries. Time is simulated (offsets from a fixed epoch).

## Tasks and requirements

- SEC-09 – Key management drill: HMAC key rotation with two active keys – In progress, blocked=true (tasks.csv)
- PERD: REQ-SEC-005. SoT: INV-03, INV-25.

## What is done

- `main.go` and `drill.go`; output is counts only, never a key, grant or signature. Exit 0: no valid grant rejected, no forged grant accepted, and the control detected its mistake. Exit 1: any count above 0, too few checks, or the control saw nothing. Exit 2: could not run.
- The control runs the unsafe rule once (old key retired the moment the new one joins) and requires valid grants to be rejected, so the drill can fail.
- `drill_test.go` makes the run go wrong four ways; `main_unix_test.go` runs it on a real directory; `cleanup_test.go`.
- Built into the core image (Dockerfile); `compose.yml` job `grantdrill` and `deploy/compose/test_grantdrill_job.py` exercise it.

## What is not done

The grant TTL, overlap and tick are the drill's own constants, not the deployment's configuration. It runs the loader and key ring, not a live core or the container mounts.

## Blockers and constraints

All keys and grants SYNTHETIC. Reads key files through the checked reader (mode 0400, owner). No threshold changed here (AGENT-16). Not a protected CODEOWNERS path.

## What it needs

SEC-09 review; the Compose job (IL, noema#692 per the old README).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `trust/custody`, `platform/sigverify/keydir` | the loaders under drill | [custody](../../trust/custody/) |
| `platform/crypto` | HMAC key ring | [crypto](../../platform/crypto/) |
| Compose job | runs the binary in the stack's image | [deploy/compose](../../../../deploy/compose/) |
| CI | `compose` workflow job `grantdrill`; `core` workflow | [compose.yml](../../../../.github/workflows/compose.yml), [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./cmd/grantdrill/...`.

## Sources and gaps

Read: `main.go` header, old README, Dockerfile, workflow grep. Not run: tests or the drill.
