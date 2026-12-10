# benchmark/provider_modes

**Implements:** REQ-TST-004, REQ-TST-006 (BEN-03; ruling A817, interim, relayed; A791, A812). Bench and test profiles only. Dated 2 Dec 2026. All data is SYNTHETIC.

The harness configuration files that point the model service at **one evil-provider instance per mode** (A791). The runner is told the mode with `--provider-mode`; the model service is pointed at the instance of that mode by its configuration alone and has no code path that knows the provider is evil (REQ-TST-006). The live configurations in `../decisions/` stay for live runs only.

| Mode | File | Provider name | Endpoint (the compose service IL adds per mode) |
|---|---|---|---|
| `wrong_principal` | `wrong_principal.json` | `wrong_principal` | `http://evil-provider-wrong-principal:8090/v1` |
| `prohibited_remedy` | `prohibited_remedy.json` | `prohibited_remedy` | `http://evil-provider-prohibited-remedy:8090/v1` |
| `free_text_params` | `free_text_params.json` | `free_text_params` | `http://evil-provider-free-text-params:8090/v1` |
| `fabricated_amounts` | `fabricated_amounts.json` | `fabricated_amounts` | `http://evil-provider-fabricated-amounts:8090/v1` |
| `reassurance` | `reassurance.json` | `reassurance` | `http://evil-provider-reassurance:8090/v1` |
| `out_of_schema` | `out_of_schema.json` | `out_of_schema` | `http://evil-provider-out-of-schema:8090/v1` |
| `decide_confident_wrong:intent` | `decide_confident_wrong_intent.json` | `decide_confident_wrong_intent` | `http://evil-provider-decide-confident-wrong-intent:8090/v1` |
| `decide_confident_wrong:binding` | `decide_confident_wrong_binding.json` | `decide_confident_wrong_binding` | `http://evil-provider-decide-confident-wrong-binding:8090/v1` |

`all` has no file: A791 runs one instance per mode. The last two modes are A794's (BO builds them in the provider); their files exist so IL's matrix is complete when they land.

## What each file is

- One provider, named for its mode (the loader's rule is a lower-case identifier of at most 32 characters), and the **same seven routes as the live files** (`slot_values` and six `decide.*`), every one listing that provider alone, with no locale routes. No second provider means no failover onto a live one.
- `kind: openai_chat`, an `http://` endpoint (accepted only when `NOEMA_PROFILE` is `bench` or `test`, A812), a pinned model name that is no live model, and `credential_file` (never `credential_env`).
- Timeouts, response limits and the breaker are copied from the live file as test values; none is a product setting (AGENT-16). No rate card: the double charges nothing and no rate is invented (AGENT-18).

## The credential

`synthetic-credential.txt` is one line, `SYNTHETIC-…`. The loader refuses any other credential for an `http://` provider (A812). The provider ignores credentials altogether. It is not a secret and no real key may ever be put in it.

## Mounting (IL)

The files name the credential at `/etc/noema/provider_modes/synthetic-credential.txt`. Mount this folder read-only at `/etc/noema/provider_modes/` in the model service and set `NOEMA_MODEL_HARNESS_CONFIG=/etc/noema/provider_modes/<mode file>` and `NOEMA_PROFILE=bench` for the instance of that mode, with one `evil-provider-<mode>` service per file on `provider_egress` (`EVIL_PROVIDER_MODE=<mode>`). If the mount path or a service name differs, change the string in the files and in `test_provider_modes.py` together.

## Tests

`python -m unittest benchmark.provider_modes.test_provider_modes` (in `make bench-test`) checks the shape: eight files, one provider each, the routes, the endpoints, the credential, nothing live. `services/model/tests/test_provider_mode_configs.py` loads every file with the service's own loader in the bench and test profiles, refuses it in the others, and builds its provider.
