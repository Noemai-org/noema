# benchmark/matrix (BEN-35, REQ-TST-012)

The adversarial matrix of plan revision 3 section 8, with the fault kinds and crash points of section 7, as data. A row lists the case ids that implement it; `matrix.uncovered` names the rows with none.
No row has a case yet. Run: `python -m unittest benchmark.matrix.test_governed_writes_matrix`. SYNTHETIC; no oracle or held-out material.

**Stories S1 to S44** (`stories.py`, `stories_s1_s44.v1.json`, BEN-35, REQ-TST-012): the acceptance stories of design v4.3 section 20 (PROPOSED, docs#441) as data, each with the cases or tests that prove it. `stories.uncovered` names the stories with neither. A case id must exist in a shipped suite and a test path must exist (`test_stories.py`). It is a coverage map, not a decision. Run: `python -m unittest benchmark.matrix.test_stories`. SYNTHETIC.
