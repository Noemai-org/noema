# packs/fintech/graph

Date: 2026-12-06 · Status: three Action Graph data files, in use and pinned

## What this is for
An Action Graph says which steps a plan may take and in what order: each node is a capability, each edge says one step waits on another, and each node carries preconditions and postconditions written in the pack predicate language. The Planner reads only graphs the manifest has pinned. Each file is an `action-graph.v2.json` document (PERD 24). Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements
- PCK-01 – Fintech pack v1 rewritten (the Action Graph was reused as ported) – Done (tasks.csv)
- PCK-04 – Action Graph verification: real nodes and edges with preconditions, postconditions, on_unknown, on_failure, recovery and escalation references – Done (tasks.csv)
- PCK-02 – packcheck validate (graph checks, REQ-AG-001) – Done (tasks.csv)
- REQ-CAP-001, REQ-AG-001, REQ-AG-002, REQ-NFR-005 (old README); A510 (graphs pinned), A377 ruling 10 (edges, interim).

## What is done
| File | Graph | Roots | Shape |
|---|---|---|---|
| `g1_investigate.json` | `fin.graph.investigate` (always) | `lookup_transaction` | 7 nodes (5 READ, 2 INTERNAL), 9 edges: the transaction lookup fans out to four reads, which join at `reconcile_transaction_state`, then `evaluate_sla_status` |
| `g4_reverse.json`, `g5_refund.json`, `g6_hold.json` | the three governed writes | `reverse_failed_debit`, `refund_unmatched_charge`, `place_dispute_hold` | 1 WRITE node each |

The numbers 2 and 3 were the plans that wrote to the enterprise's case system. The POC has none (A2309, 26 Dec 2026), so a request to escalate has no write: Trust hands it to Noema's console.

**Postconditions of the two lookups (PCK-04, ruling D6 of 5 Nov 2026).** `lookup_beneficiary` has `exists(beneficiary where beneficiary.transaction == subject_resource)`, typed against a `beneficiary` descriptor on `fin.src.beneficiary` (authoritative for `beneficiary_list_and_aliases`). `lookup_account` has an ownership-only postcondition, `exists(account where account.owner == principal_id)`, typed against an `account` descriptor on `fin.src.customer` (authoritative for `customer_identity_and_ownership`). `principal_id` is a predicate variable the evaluator must bind from the authenticated session (INV-12); nothing binds it yet.

**Edges and runnability (A377 ruling 10, interim, relayed, not yet committed).** An edge `{node_id, depends_on, condition}` says `node_id` waits on `depends_on`. `condition` is a predicate in the pack predicate language (Boolean, type-checked by packcheck against the pack's descriptors and variables); `null` means unconditional. A node is runnable when its preconditions hold, AND every `depends_on` node's postconditions hold on verified facts, AND every edge condition into it holds. A completed node whose postconditions do not hold on verified facts does not release its dependants.

**Known gap.** There is no postcondition on an account's balance or state: no source in the pack covers them, and `fin.src.core_ledger` is authoritative only for `debit_posted_or_reversed`. It is an open gap, recorded for a request to Tushe and a Tier 1 debt row (the Repo Steward files them), not a closed one.

- The four files are listed in `action_graph_files` of [`../../fintech_v1.json`](../../fintech_v1.json) and pinned in [`../manifest.v3.json`](../manifest.v3.json) with kind `action_graph` (manifest version 2 and later). A graph named and not pinned, pinned and not named, or an unlisted `*.json` here is refused by `tools/packcheck manifest` and by the loader.

## What is not done
- A postcondition on an account's balance or state: no source in the pack covers them (`fin.src.core_ledger` is authoritative only for `debit_posted_or_reversed`). It is an open gap, recorded as DEBT-12 in [`../../README.md`](../../README.md); a request to Tushe and a debt row were to be filed by the Steward (not confirmed in the files read).
- `principal_id` is a predicate variable the evaluator must bind from the authenticated session (INV-12); the old README said nothing binds it yet. Not re-checked this session.

## Blockers and constraints
- After any edit run `sha256sum fintech/graph/<file>` and update its manifest entry in the same pull request.
- Packs are data, never imported (SoT 51). Protected path: `/packs/` in [`.github/CODEOWNERS`](../../../.github/CODEOWNERS). Modules communicate through contracts; the graph schema is in `contracts/`.

## What it needs
- A source and a Tushe request for account balance and state, if that postcondition is wanted.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Pack file | Names the graph files | [`../../fintech_v1.json`](../../fintech_v1.json) |
| Manifest | Pins the files | [`../manifest.v3.json`](../manifest.v3.json) |
| Predicate language | Grammar for conditions | [`../../../contracts/predicates/README.md`](../../../contracts/predicates/README.md) |
| Graph schema | `action-graph.v2` | [`../../../contracts/schemas`](../../../contracts/schemas/README.md) |
| Pack loader | Verifies the graphs | [`../../../services/core/platform/packload`](../../../services/core/platform/packload) |
| packcheck | Graph checks | [`../../../tools/packcheck`](../../../tools/packcheck) |
| CI | `contracts` workflow | [`../../../.github/workflows/contracts.yml`](../../../.github/workflows/contracts.yml) |

## How to run its tests
`make contracts-validate` (runs packcheck and the pack shape tests). Go loader tests: `cd services/core && go test ./platform/packload`. Not run in this session.

## Sources and gaps
- Read: the old README (table and notes kept), `packs/README.md`, `manifest.v3.json`, tasks.csv, `git log`.
- The node and edge counts in the table are the old README's; they were not recounted this session.
