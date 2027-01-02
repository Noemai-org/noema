
# Session 2027-01-02 (WAT, later) · PGE-02 · pack.v4 (R43)

## Session summary
- What changed: `contracts/schemas/pack.v4.json` (pack.v3 plus the required `channels`, at least one of agent, apis, web, each once, no default), its valid and invalid fixtures, the README migration note, the inventory row, generated Go and Pydantic types, `tools/contracts/test_pge02_pack_v4.py`.
- Not done, by design: no reader and no pack moves to 4.x in this slice. Go `packdoc`, `trustpack`, the pack-versioned readers in `services/core` and the model service's pack config each read major 3 by name (52 files), and the three packs' manifests pin hashes; moving a pack before every reader reads 4 would break `main`. Order of the next slices is in `contracts/README.md`.
- Tests: the fixtures are checked by `tools/contracts/validate.py`; red was not separately committed for a schema-only slice (the fixtures fail against pack.v3 by construction).
