# platform/namedref

Updated 2026-12-24. All data is SYNTHETIC.

Finds a resource a person names by its written reference, for example "Where is TX2077?" (AMB-01; US-07, EC-A13; REQ-AMB-001, REQ-TRU-003). The pack says how a reference of a resource kind is written: `resource_kinds.<kind>.reference_format` {`prefix`, `min_digits`, `max_digits`} in `pack.v3`. The core holds no prefix and no kind (INV-14), and no model is asked (INV-02).

- `Parse` gives, for each intent node, the one slot a person can name: searched for (`candidate_search`), owned (`principal_must_own`) and of a kind with a format. A pack that declares no format changes nothing. An unsound format refuses the pack at start.
- `Slot.In` finds the one reference in a text. With `TX`, 4 to 12 digits: "where is tx2077?" gives `TX2077`; "TX2077 or TX2078", "TX 2077" and "TX20" give nothing.
- `Slot.Of` reads back the words the core wrote. `Slot.Unnamed` takes a bare reference out of a value that came from a model, so only the core's own finding is ever read back.

It says what was written. Whose it is, and whether it exists, is the owner read's to say.

Tests: `cd services/core && go test ./platform/namedref/`
