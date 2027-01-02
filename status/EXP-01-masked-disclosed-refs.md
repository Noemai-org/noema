
## 28 Dec 2026: the benchmark runner reads the served body by v5 (Founder's order)
- `benchmark/runner/reconstruction.py:93` judges a body with `payloads` by `reconstruction.v5` (it was v4), so a masked disclosed reference no longer fails the runner's contract check. A body without `payloads` is still judged by v3, as before: v3 predates the masked form, and changing that selection rule is not part of this fix.
- Test: `benchmark/runner/test_reconstruction.py`, the masked served body is accepted by v5 and parsed. It failed first because the fixture has no `payloads` (the runner then picks v3); with `payloads: []` it passes.
- Attack pass: the other v4 fixtures in `test_reconstruction.py` still pass (48 tests); the v3 and `payloads` rules are unchanged; `services/core/cmd/core/wire_reconstruction_payloads_test.go` still decodes the body as `ReconstructionV4` (the generated type), left for the core PR because moving it is a Go contract change.
