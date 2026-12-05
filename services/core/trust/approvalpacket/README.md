# trust/approvalpacket

Assembles the approval packet a human approver is shown, and hashes it (CON-12 slice 2; 5 Dec 2026).

**Implements.** REQ-TRU-015. SoT: INV-01, INV-25, AGENT-13. Contract: `contracts/schemas/approval-packet.v1.json` (slice 1, noema#1179; its member list is PROVISIONAL).

| Function | What it does |
|---|---|
| `Build(Input) (ApprovalPacketV1, error)` | Checks every member against the contract's patterns and bounds (the generated model checks shape and enums only), masks the target to its last four digits, refuses pack text that holds a run of digits (`ErrDigitRun`), refuses a derivation that is not one currency in bounded integer minor units (`ErrDerivation`), and a malformed or out-of-bound member (`ErrInvalid`). Fails closed. |
| `Hash(ApprovalPacketV1) (string, error)` | `sha256:` and the hex SHA-256 of the RFC 8785 form of the packet (`platform/crypto.CanonicalJSON`). Trust carries it in the confirmation request; TRU-17 puts it inside the binding hash. |

`Input` has no member for a model's text: the summary and next-step text come from the pack's capability, the values from the Record and the evidence (INV-01, AGENT-09). The package reads no clock, environment, database or network.

**Example.** `Build(Input{Target: "account 0123456789", ...})` gives `action.target = "account ******6789"`.

**Not built (open).** The arithmetic between the derivation's parts and its total is not checked: the contract does not say whether the total is their sum or a difference, and the money type has no negative numbers. A decision on the parts' roles (fee, tax, principal) closes it. The reader that gathers the `Input` from the Record, the migration `0053_approval_packet.sql` and the binding hash change are later slices.

**Tests.** `go test ./trust/approvalpacket` from `services/core/`.
