# tools/packcheck

Checks a pack before it is loaded (PCK-01, PCK-02, PCK-04; SoT 15.4, REQ-CAP-001, REQ-AG-001, REQ-AG-002).

## What is built

- `python tools/packcheck validate [--conformance] <pack.json>`: exit 1 on any problem. Checks: schema, references, capabilities, predicates (parse and type-check against the pack's evidence descriptors and predicate variables), graphs, routing, reason-code namespaces, and the conformance caps.
- Graphs load as `action-graph.v2.json` and must be a graph, never a list of endpoints (PCK-04; PERD v1.19 REQ-AG-001, DEC-2026-10-31 D9): every root names a node; every non-root node has an incoming edge; every node has a postcondition; every WRITE node has a precondition; a graph of more than one node is connected by its edges.
- Roles (A377, interim, relayed): `ROLE:<role>` in a policy rule's `approver_requirement` or a trust profile's `approvals` must name one of the A1 roles (customer, ops, approver, audit); check name `roles`.
- `checks.py` holds every check (one code path for the command line, the tests and CI); `predicate.py` parses and type-checks predicates.
- Units (A946, N18): a pack whose `schema_version` has major 2 is checked against `pack.v2`, and a pack.v2 that has a Quantity slot and no `units[]` fails check `units`. A pack.v1 is not refused (the gate keeps its transitional check for pack.v1 only; debt entry in `status/UND-19-n18.md`). Tests: `test_pack_units.py`.
- Tests: `test_packcheck.py`, `test_predicate.py`; each crafted bad pack in `packs/fixtures/bad_packs/` names the check that must fail.

- `python tools/packcheck manifest <manifest.json> [<pack-dir>]` (PCK-02, A333): the pack manifest. Fails on a changed SHA-256, a missing file, an unlisted file of a listed kind (the action graphs included), an action graph the pack names and the manifest does not pin or the other way round (A510), an id the manifest names that the file does not carry, and a path that escapes the pack directory (`..`, absolute, symlink). `check_manifest` in `checks.py`; tests in `test_manifest.py`; schema `packs/schemas/manifest.v1.json`.

## Constraints

- Packs are data, never code (SoT §51). The grammar and corpus are in `contracts/predicates/`.
- Conformance packs skip only the presence rules for the `understanding` block.

## Open

- #59 adds the `understanding` and `matcher_ref` checks; they are not on `main` until it merges.
- The Go predicate evaluator (T6.1) must pass the same corpus.

**`trust_routing` (A544).** `packcheck validate` also reads the pack's `limits/trust_limits.json` (next to the pack file, in the folder of its name) and checks that the routing it names is the pack's own: an escalation reason is a catalogue code produced by a state mapping, a phase's is one produced by a clock mapping, a capability allowed under a freeze is declared and not prohibited, an anchor event is a pack clock's and its entity has an evidence descriptor, and no classification, phase or event is routed twice. It checks no value for being right.

**`clarification_times` (A808).** `packcheck validate` also refuses a pack whose trust-limits file does not keep the order options expiry < dormancy < expiry (`clarification_options_expiry_ms`, `clarification_dormancy_ms`, `clarification_expiry_ms`) or whose expiry is above 259200000 ms (72 hours). The values are the pack's; a missing member is the schema's finding.
