# benchmark/scripted_provider

The deterministic provider of the bench profile (BEN-36, A1014; REQ-TST-006). The soak uses the normal ingress; the model service is pointed here by `harness.json` alone and has no code that knows it. SYNTHETIC.

The utterance carries `SYNTHETIC-SOAK node=<node id>`. The provider answers the intent question with that node, "no" to every yes or no question, and abstains elsewhere. Anything else is refused (400).

Not done: no compose service (see noema#1367 for the `deploy/` lines); never run inside a stack.

Tests: `python -m unittest benchmark.scripted_provider.test_scripted_provider`; `services/model/tests/test_scripted_bench_provider.py` runs the real harness over it.
