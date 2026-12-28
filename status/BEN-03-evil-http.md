# BEN-03 · the model service reaches the evil provider over http (A812)

Updated 2026-12-01. All data is SYNTHETIC. Owner: C2. Order: A812 (committed in `DEC-2026-12-01-architect-rulings-a808-a813`): "The harness config accepts `http://` for the evil provider only when `NOEMA_PROFILE` is `bench` or `test`. It is refused in `demo`, `dev` and `ci`. A synthetic credential file is required. C2 builds it red-first, and IL sets `NOEMA_MODEL_HARNESS_CONFIG` and `NOEMA_PROFILE` in the bench compose." The request came from IL on #1094.

## Task card
- Task: BEN-03 (model-service half) · REQ-TST-004, REQ-TST-006 · SoT: INV-29, AGENT-13, AGENT-16 · Needs: none.
- Allowlist: `services/model/noema_model/harness/{config.py,assemble.py,README.md}`, `services/model/noema_model/providers/llm/{profile.py,transport.py}`, `services/model/tests/test_http_evil_provider.py`, this file.
- Acceptance: an `http://` provider endpoint loads only in `bench` and `test`; it takes a credential file that must be SYNTHETIC; the live transport sends plain http only in those profiles; `https://` is unchanged; `model_cost.model_app` reads the harness config (confirmed: `create_app` assembles it from `NOEMA_MODEL_HARNESS_CONFIG`).

## State
- Built: the profile gate in the loader (`load_harness_config(raw, profile=...)`), the credential-file-only and synthetic-credential rules (`SYNTHETIC-[A-Z0-9_-]{1,64}`, never quoted), `UrllibTransport(allow_http=...)` and its wiring from the same profile check in the assembly. 41 tests; red `14003f39` (14 failed on assertions; CI red not observed: queue); the whole model suite 3871 passed, `mypy --strict` clean; 8 hand mutants run, 8 killed.
- Reading taken (AGENT-20): "for the evil provider only" cannot name the evil provider (REQ-TST-006: no code path knows it is evil), so the rule is the scheme plus the profile plus a synthetic credential. A real key can never reach a cleartext endpoint, in any profile.
- Not done (IL's): `NOEMA_MODEL_HARNESS_CONFIG` and `NOEMA_PROFILE` in the bench compose, one harness config per mode, the mounted synthetic credential file, the compose service per mode and the workflow matrix.

## Pre-work for the next agent
- IL: mount a credential file whose content is `SYNTHETIC-` plus the mode name (upper case), one harness config per mode with `"endpoint": "http://evil-provider-<mode>:8090/v1"` and a `credential_file`; set `NOEMA_PROFILE: bench`.
- Do not touch: the `https://` check for any non-bench profile.
