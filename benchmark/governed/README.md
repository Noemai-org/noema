# benchmark/governed (BEN-37, REQ-TST-013)

`metrics.compute` and `metrics.render`: the rates and zero-tolerance lines of plan revision 3 section 9, from per-case observations. Pure and order-independent.
`extract` (Record events to trip inputs and gate trips, None = not evaluated; reads only the payload members in `extract.ALLOWED`, A1096), `exposure` (A893 figure: RECONCILED, OPEN or an error; open at run end fails the scorecard).
Run: `python -m benchmark.runner ... --governed-writes`, then `python -m benchmark.scoring ... --governed-writes --exposure <out>/exposure.json`. Not here: the soak figures (BEN-36). Run: `python -m unittest benchmark.governed.test_metrics`. SYNTHETIC.
