# benchmark/governed (BEN-37, REQ-TST-013)

`metrics.compute` and `metrics.render`: the rates and zero-tolerance lines of plan revision 3 section 9, from per-case observations. Pure and order-independent.
`extract` (Record events to trip inputs and gate trips, None = not evaluated; reads only the payload members in `extract.ALLOWED`, A1096), `exposure` (A893 figure: RECONCILED, OPEN or an error; open at run end fails the scorecard).
Run: `python -m benchmark.runner ... --governed-writes`, then `python -m benchmark.scoring ... --governed-writes --exposure <out>/exposure.json`. Run: `python -m unittest benchmark.governed.test_metrics`. SYNTHETIC.

Soak (BEN-36): `python -m benchmark.governed.soak --seed <n> --n 3000 --readyz-url <url> --api-url <url> --session-dir <dir> --ready-timeout-s <s> --out <report.md>`. `ingress.py` sends each write through the normal ingress as the bench customer. No observer of the target's own state exists yet, so the command refuses (exit 3, naming each missing piece) and sends nothing.
Tests: `python -m unittest benchmark.governed.test_soak benchmark.governed.test_ingress`.

`tier` (A1112): `python -m benchmark.scoring ... --qualification kit.json --reconstructions <out>/reconstructions.json` writes `tier.json`: each command's tier as the kit measured it, and every write that needs a better one as REFUSED, EFFECT ABOVE TIER, NO REFUSAL EVENT or NOT EVALUATED. Anything but REFUSED fails the run. REFUSED cannot be reached today: no contract-defined or C2-confirmed member on main says a Record event refused a write for its tier (`tier.TIER_REFUSAL_PAYLOAD` is empty). Tests: `benchmark.governed.test_tier`.
