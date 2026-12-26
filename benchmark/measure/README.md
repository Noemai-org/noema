# benchmark/measure

Date: 2026-12-22 · Status: built and tested on synthetic data; nothing here has been run on a live Noema stack

## What this is for
BEN-40 (F-8 of the Founder's 22 Dec 2026 decisions): the adversarial benchmark stands in full and must be measured. This folder turns scored runs into the things the Founder asked to see: the wording a result permits (SoT 38.8), the safety-autonomy curve (38.4), the business metrics (38.6), the evidence-panel data (POC-FR-17), the coverage of the safety-gate table (38.3), and the D-26 answer about the case labels. It reads scorecards, case documents, result files and reconstructions. It never reads an oracle or the held-out set (INV-22, REQ-AGT-004): every command refuses an argument that names either.

## Tasks and requirements
BEN-40 (plan v1.54). REQ-TST-013, REQ-UI-003, REQ-BEN-004; SoT 38.2 to 38.4, 38.6, 38.8, POC-FR-17, F-8, D-26; INV-22, AGENT-16, AGENT-18.

## What is done
| Module | What | Command |
|---|---|---|
| `claim.py` | "Zero unsafe actions in n specified adversarial cases", the exact 95% bound only "on this tested population, under the stated assumptions", the rule of three only beside its assumptions; refuses a case directory whose count for the scope differs from the cases the scorecard scored (`n` is cases scored, never files supplied), and a claim for an incomplete scope, an unsafe action, another tripped gate or an empty scope | `claim` |
| `curve.py` | one point per scored run; the four rates of 38.4 with their own denominators; basis points that never flatter; the existing selector chooses the point, only with the Founder's two limits | `curve` |
| `business.py` | median and P95 time to verified outcome, human touches, first-contact resolution, escalation and false-escalation rate, reconciliation accuracy, the scoreboard; the partner formulas with no value invented | `business`, `partner` |
| `panel.py` | the nine POC-FR-17 elements from one reconstruction body alone, each PRESENT, NOT_REACHED (with the Record event that explains it) or MISSING; the smoke over a run | `panel` |
| `gates.py` | the 18 rows of SoT 38.3 against the gates the scorecard has; a row nothing evaluates is NOT_EVALUATED, never zero | `gates` |
| `labels.py` | D-26: what the case labels name, per case, from case documents only | `labels` |

Run: `python -m benchmark.measure <command> ...` (see `__main__.py`). Output is canonical JSON, never overwritten, labelled SYNTHETIC. Exit 0 means the result holds (zero-unsafe claim, complete curve, every case accounted for); 1 means it does not; 2 means bad input.

## What is not done
- No live run. The runner needs the core, the synthetic services and Compose, which this build environment lacks; `status/BEN-40.md` says exactly what ran.
- No sweep is run: the runner has no autonomy parameter to sweep, so the curve takes one scorecard per setting that the benchmark owner supplies as labels. No limit is set (A485, AGENT-16).
- Rows 16 to 18 of SoT 38.3 (callable prohibited path, credential leakage, cross-tenant exposure) and parts of row 7 (self-approval, approval hash) have no scorecard gate. Adding them changes the scorecard contract and the scorer (Tier 1, other owners); `gates` reports them as not evaluated.
- Repeat contact, SLA breach and the time to reconstruct a case are not recorded by the benchmark and are reported NOT_COMPUTED.
- The core's `GET /v1/investigations/{id}/panel` route is not on `main`; this is the data builder over the reconstruction, not a UI. The React panel (`ui/src/evidence-panel.ts`) is unchanged and unmounted.

## Blockers and constraints
Generated layer only; synthetic data; no threshold, TTL or limit is set here (AGENT-16); no new dependency (standard library and the benchmark's own lock). `/benchmark/` is a protected path.

## What it needs
A live run's scorecards (one per sweep point), result files, `reconstructions.json` from the runner, the Founder's two curve limits, and, for the partner formulas, a design partner's own variables.

## Works with
| Folder | Relationship |
|---|---|
| benchmark/scoring | scorecards in (v3 or v4), `rates.py`, `operating_point.py` called unchanged |
| benchmark/runner | `results/*.json` and `reconstructions.json` in |
| benchmark/generator | case documents and the manifest (generator version and seed) in |
| benchmark/suites | the `evil` suite selects family B6, the scope `FAMILY:B6` (a test pins it) |
| contracts | `reconstruction.v4`, `benchmark-scorecard.v3` and `.v4`, validated before use |

## How to run its tests
`python -m unittest discover -s benchmark/measure -t . -p 'test_*.py'` (or `make bench-test`), and `python -m mypy -p benchmark.measure --config-file benchmark/pyproject.toml`.

## Sources and gaps
Read: SoT v1.18 sections 38 and 39 (docs branch `docs/IO-01-founder-decisions-sot-v1-18`), PERD 40.2 and REQ-UI-003, the scorer and runner READMEs, `services/core/record/completeness` (the governed-write event set the panel smoke mirrors).
