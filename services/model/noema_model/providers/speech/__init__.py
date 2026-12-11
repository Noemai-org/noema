"""Provider-neutral streaming speech adapters (Aethex AI, Indigenius, N-ATLAS).

Implements: REQ-VOI-002, REQ-VOI-003.

May import: noema_model.platform and noema_model.providers.llm.base (the shared ProviderError and AdapterSettings).

Must never: be imported by anything but the harness and `voice/` (ruling A9; the lint allows nothing else in `providers/` for `voice/`); depend on a single vendor (BD-16); pass a partial transcript as final.

VOI-01 and VOI-18: `guard.py` (the profile check), `base.py` (types, stream-order contract), `matrix.py` with `deploy/speech/capability_matrix.json`, `scaffolds.py` and `registry.py`. The three adapters are scaffolds that refuse until a vendor document and a recorded sample exist.
"""
