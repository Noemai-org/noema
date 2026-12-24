# Session 2026-12-24 · EXE-18 (the `fin` pack declares its handoff): HELD

**This branch is not finished and must not merge.** It keeps the pack data ready. Two committed rules stop it, and each needs a ruling.

| What stops it | Evidence | What is needed (owner) |
|---|---|---|
| The pack may not change under the label `fin@1.0.0` until the next authorised re-record | DEBT-77; A1659, A1661, A1466; `tools/packcheck/test_pack_pin.py` | Leave to move the two pins without a re-record, or the authorised re-record (Founder, Architect) |
| No free policy version | A policy whose rules change needs a new version, and the database refuses one that is not higher (migration 0015). `fin.pol@3.2` is the benchmark's own copy, pinned in the generator's cases and in the publisher (A796); "another version needs a new ruling". The pack contract allows two numbers only, so nothing fits between 3.1 and 3.2 | Which number the pack takes. Two ways: (a) a third component in `pack.v3`'s version, as every other contract and the database already allow, and the pack takes 3.1.1: the generator, its cases and the held-out set stay as they are; (b) the pack takes 3.2 and the benchmark's copy 3.3: every case that publishes 3.2 changes. I recommend (a) (Architect) |

A third thing holds the merge in any case: the escalations of this pack move from a case to the tenant's channel, and the G1 and GW1 suites expect the case. It waits for the scoring of BEN-42 and a handoff setting for each benchmark tenant.

## Does it change a recorded model request?
**No, measured.** With this pack, every request of the five G1 cases and the ten GW1 cases is served by the committed recordings (`services/model/tests/test_g1_stack_replay_serves_every_request.py`, `test_gw1_stack_compile_route_serves_ten_cases.py`: 15 passed). Nothing was re-recorded. The pin above is a rule about the label, not about this result.

## What is here
- `packs/fintech_v1.json` (3.1): the DELIVER_HANDOFF capability, its outcome, source, permit rule and binding, the `handoff` object; its input schema, label and role map; the manifest pins. The policy version is written 3.3 as a placeholder for the ruling.
- `packs/tests/test_exe18_fin_handoff.py`, and the tests that counted the pack's capabilities.
- The Go tests that name the shipped policy version, moved to the placeholder in five packages.

## What is not done
- About forty tests of the core still fail with this pack: they put a synthetic handoff into the shipped `fin` pack ("bound twice"), pin its policy version, or list its writes. They were left because the version is not decided.
- Five tests of `tools/packcheck`, one of `benchmark/policies` and the pins above.
- With a destination that has no status, a closed case no longer opens a new epoch for this pack's other writes (A1858 read strictly: no declared status, no new epoch). It can never cause a second write; it can stop a rightful new one after a closure. The Architect should say whether the case system's own statuses still count.
- The generated benchmark suite, which changes with the pack: six tests of `benchmark/generator` (the pinned manifest digest, two pinned suites, the committed journeys manifest, the coverage of the new capability by a case, and `reproduce`) and one of `benchmark/scoring` (seven allowed writes). Regenerating the suite is the benchmark owner's (BEN), and I did not touch it. `hypothesis` is not installed in the environment I used, so two scoring test files were not run.

## Read from CI at `13d2fa7f5` (24 Dec 2026)
- `toolfacade` fails: the tool façade of the comparison arms offers every permitted capability of the pack, so this pack gives them a 16th tool, the handoff delivery. Its test pins 15. The owner of the façade (BEN) decides whether an arm may call it; a delivery that a model can ask for is not what A1857 means. Nothing in the façade is changed here.
- `tests (1)`, `tests (2)` and `contracts` fail in the core, in packcheck and in `tools/contracts`, because their fixtures and pins describe the pack without a handoff.
