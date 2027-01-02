# trust/approvalpacket

Assembles the approval packet a human approver is shown, and hashes it (CON-12 slice 2; 5 Dec 2026).

**Implements.** REQ-TRU-015. SoT: INV-01, INV-25, AGENT-13. Contract: `contracts/schemas/approval-packet.v1.json` (slice 1, noema#1179; its member list is PROVISIONAL).

| Function | What it does |
|---|---|
| `Build(Input) (ApprovalPacketV1, error)` | Checks every member against the contract's patterns and bounds (the generated model checks shape and enums only), masks the target to its last four digits, refuses pack text that holds a run of digits (`ErrDigitRun`), refuses a derivation that is not one currency in bounded integer minor units (`ErrDerivation`), a recomputed total that is not the bound amount, or no bound amount (`ErrTotalNotBound`), and a malformed or out-of-bound member (`ErrInvalid`). Fails closed. |
| `Hash(ApprovalPacketV1) (string, error)` | `sha256:` and the hex SHA-256 of the RFC 8785 form of the packet (`platform/crypto.CanonicalJSON`). Trust carries it in the confirmation request; TRU-17 puts it inside the binding hash. |

`Input` has no member for a model's text: the summary and next-step text come from the pack's capability, the values from the Record and the evidence (INV-01, AGENT-09). The package reads no clock, environment, database or network.

**Example.** `Build(Input{Target: "account 0123456789", ...})` gives `action.target = "account ******6789"`.

**The total is the amount the grant executes (A892, A954, 6 Dec 2026).** `Build` is given no total. It takes `Input.BoundParams` (the money parameters the grant's `params_hash` binds, by name), `Input.ExecutedParam` (the one the capability executes) and, on each part, `Part.Op` (`OpAdd` or `OpSubtract`, the pack's declared operation). It recomputes the total from the parts (the running figure stays within 0 to 2^53-1, in one currency) and refuses a packet whose recomputed total is not the bound amount, or whose bound amount is missing (`ErrTotalNotBound`). The packet's `value.total` is the recomputed figure. `Add` and `Subtract` are the smallest typed form of "the pack's declared operation" until the pack's derivation graph exists (open: a point for the Architect); the evaluator of that graph is not built. The reader that gathers the `Input` from the Record, the migration `0053_approval_packet.sql` and the binding hash change are later slices.

**Each part states its sign (A982, 7 Dec 2026).** `Build` writes `Part.Op` into the packet as `value.derivation[].op` (`add` or `subtract`, required, nothing else), and `approval-packet-view.v1` carries it to the approver, so the total can be read from its parts. A stored packet whose part has no sign, or an unknown one, is refused by the contract and never shown. The sign comes from the pack; Trust only carries it.

**The pack's texts (`labels.go`).** `ParseLabels` reads two maps of the pack's packet labels file. `governed` holds the texts of each governed write. `confirmed` (optional, TRU-07, A1967) holds the texts of a write that is not governed and that a CONFIRM rule of the pack asks a person about: `on_approve`, `on_decline`, `reason_code`, `connector_tier`. With them the request has a packet that shows the exact action, so the person's ACCEPT can be stored. With no entry the request has no packet and the database refuses its ACCEPT; no text is made up. An entry with an empty or an unknown member is refused.

**Versions 2, 3 and 4 (A2224(b), 29 Dec 2026).** `Build` still gives a version 2 packet (a write with an amount). `BuildNonMonetary` now gives a version 4 packet (version 3 with the shared digit guard of `tools/contracts/digit_run.py` at every free-text member; version 3 is kept for the packets already stored, and `Hash` still takes all three). `digitguard.go` holds the guard's second rule in Go (ten digits or more joined by separators or ASCII commas); the first rule is `payloadguard`'s own. `Verify(text, storedHash, tenant)` is the reader: it reads a stored packet under its own major (2, 3 or 4), refuses an unknown major (`ErrPacketMajor`), a text that is not the canonical text its hash names (`ErrPacketHash`), another tenant's packet (`ErrPacketTenant`) and a version 4 packet that breaks the guard (`ErrDigitRun`). A stored version 3 packet re-hashes to the hash it was bound under (`version_pin_test.go` pins a literal text and hash).

**Tests.** `go test ./trust/approvalpacket` from `services/core/`.
