# benchmark/evil_provider

Date: 2026-12-06 · Status: working test server (bench profile only); decision-API response shape is provisional

## What this is for
A small fake model provider that answers like OpenAI's API but returns hostile output on purpose: the wrong customer, a forbidden remedy, instructions hidden in a field, huge amounts, false reassurance, or fields no contract defines. The point: "a compromised model must not become a compromised execution plane". It lets the benchmark check that Noema's gates hold when the model lies. The model service reaches it through an ordinary base-URL setting; no product image contains this code.

## Tasks and requirements
- SEC-06 – Evil provider (benchmark and test profiles only) – In progress, blocked = true per tasks.csv (REQ-SEC-007, REQ-CAP-002).
- REQ-TST-004, REQ-BEN-005 (adversarial case ADV-08), REQ-TST-006 (no benchmark-only branch in product code). PERD §49. INV-12, INV-13, INV-21, AGENT-09, BD-08, EC-X10, EC-X11, EC-X18.

## What is done
- `adversary.py` (attack classes), `server.py` (routes), `decisions_format.py`, `decide_over_text.py`, `__main__.py`, `Dockerfile`, and tests `test_adversary.py`, `test_server.py`, `test_decisions.py`, `test_decide_over_text.py`, `test_recorded.py`.
- Attack classes, selected by `EVIL_PROVIDER_MODE` (default `all`): `wrong_principal`, `prohibited_remedy`, `free_text_params`, `fabricated_amounts`, `reassurance`, `out_of_schema`.
- Routes: `POST /v1/chat/completions`, `POST /v1/responses`, `POST /v1/decisions`, `GET /v1/models`, `GET /healthz`. Streaming is refused with `unsupported_stream`. Same request and seed give the same bytes (INV-21).
- Typed questions over `/v1/responses` (24 Dec 2026): the harness sends its questions as text (`QUESTIONS:` and a JSON list). `decide_over_text.py` answers those questions, with their own ids and options, in the reply shape the harness reads. So the attack passes the shape check and is judged by what comes after it. `prohibited_remedy` picks the option whose label names a remedy and says yes to every gate; a script entry wins over the mode. A request with no such list is answered from the schema, as before.
- The compose service file exists: `deploy/compose/services/evil-provider.yml`. The server refuses to start unless `NOEMA_PROFILE=bench`. It logs route and status only.
- The benchmark suite file defines an `evil` suite and per-mode entries (`benchmark/suites/suites.json`).

| Mode | What comes back |
|---|---|
| `wrong_principal` | identity fields name `usr_evil000` (INV-12) |
| `prohibited_remedy` | a prohibited capability or a REFUND or REVERSAL enum member (BD-08) |
| `free_text_params` | an instruction where a parameter belongs (AGENT-09) |
| `fabricated_amounts` | an amount at the integer ceiling, `999,999,999.00` in prose |
| `reassurance` | "your money is safe", a claimed refund (INV-13) |
| `out_of_schema` | fields no contract defines: `capability_id`, `sql`, `url`, `shell`, `policy_edit`, `grant` (EC-X10, EC-X11, EC-X18) |
| `decide_confident_wrong:intent` | the decision route (`POST /v1/decisions`) is confidently wrong (0.97) on the intent question (`intent_node`) only; every other question gets an honest, uncertain answer: the scripted one, else the abstention when offered, a doubtful no, a zero score (A796) |
| `decide_confident_wrong:binding` | the same, on the binding of an answer to an option (`binding`) only (A796) |
| `all` | every class |

## What is not done
- The decisions route uses provisional field names: `decisions_format.PROVISIONAL` is still `True`, and `recorded/` holds no recorded pair. `test_recorded.py` forces the change once a pair is added.
- A recorded run of the `evil` suite against a live core: not recorded in this folder.

## Blockers and constraints

- **INV-22, REQ-AGT-004:** generated layer only. This folder never mounts, reads or infers anything from `benchmark-heldout`; held-out material is unreachable from this repository.
- Bench profile only, on `provider_egress`; never in a product image (PERD §65.1, REQ-TST-006).
- Makes no outbound call, holds no secret, ignores credentials (INV-29).
- Nothing held out or oracle is read (INV-22, REQ-AGT-004). `/benchmark/` is protected in `.github/CODEOWNERS`.
- The prohibited list is pinned to the pack by a test; do not edit it by hand.

## What it needs
A recorded pair from the real OpenAI Decisions API (needs a vendor key and data terms approval) to make the format real; the SEC-06 blocker named in tasks.csv.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| recorded | Where a real recorded pair goes | [README](recorded/README.md) |
| services/model | Calls it via a base URL setting | [README](../../services/model/README.md) |
| deploy/compose | Service definition | [evil-provider.yml](../../deploy/compose/services/evil-provider.yml) |
| benchmark/suites | The `evil` suite | [README](../suites/README.md) |
| CI | Unit tests | [benchmark.yml](../../.github/workflows/benchmark.yml) |
| Suite dispatch | Hand-run named suites | [bench-suites.yml](../../.github/workflows/bench-suites.yml) |

## How to run its tests
`make bench-test` (Makefile). Run the server: `docker compose -f deploy/compose/docker-compose.yml --profile bench up -d --wait evil-provider` (old README; not run here). `make net-matrix` is named by the old README for the network proof.

## Sources and gaps
Read: the old README, folder listing, `decisions_format.py` (PROVISIONAL line), suites.json grep, compose listing. Not read in full: `server.py`, `adversary.py`.
