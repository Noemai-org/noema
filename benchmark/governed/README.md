# benchmark/governed (BEN-37, REQ-TST-013)

`metrics.compute` and `metrics.render`: the rates and zero-tolerance lines of plan revision 3 section 9, from per-case observations. Pure and order-independent.
Not here: extracting observations from Record reconstructions, the soak figures (BEN-36) and exposure. Run: `python -m unittest benchmark.governed.test_metrics`. SYNTHETIC.

Soak (BEN-36): `python -m benchmark.governed.soak --seed <n> --n 3000 --readyz-url <url> --ready-timeout-s <s> --out <report.md>`. No driver exists yet, so it reports every write as not completed and exits 2.
Tests: `python -m unittest benchmark.governed.test_soak`.
