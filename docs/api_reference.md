# API and contract reference, as built

Date: 2026-12-29 · Status: current for `contracts/schemas/` on `main` · Scope: every contract file, the versions that exist and the title of the newest.

This file describes what was built. It never defines a contract: `contracts/schemas/` does, with its fixtures and `contracts/README.md` and `contracts/INVENTORY.md` (which give the requirement and SoT IDs of each). A published version is never edited (AGENT-15), so an older version stays in the list.

How it was made: the file names and the `title` member of each schema in `contracts/schemas/`, read in file-name order by a one-off script that is not committed (a new tool needs approval, AGENT-14). When a pull request adds a contract version, it adds its row here.

96 contracts, 166 schema files.

| Contract | Versions | Newest | Title of the newest |
|---|---|---|---|
| `action-connector` | v1 | v1 | Action Connector contract (v1) |
| `action-graph` | v1, v2 | v2 | Action Graph |
| `action-proposal` | v1 | v1 | Action proposal (Mode 2) |
| `agent-ingress-settings` | v1 | v1 | Agent ingress settings |
| `agent-key-list` | v1 | v1 | Agent key list (one tenant) |
| `approval-packet` | v1, v2, v3 | v3 | Approval packet |
| `approval-packet-view` | v1 | v1 | Approval packet view |
| `arm-manifest` | v1 | v1 | Comparison arm manifest |
| `arm-turn` | v1 | v1 | Arm turn |
| `arm-turn-result` | v1 | v1 | Arm turn result |
| `assurance-requirement` | v1 | v1 | Assurance requirement (policy rule parameters) |
| `benchmark-arm-case` | v1 | v1 | Benchmark arm case (v1, DRAFT): the only view of a case an arm is shown |
| `benchmark-arm-result` | v1 | v1 | Benchmark arm result (v1, neutral) |
| `benchmark-case` | v1, v2, v3, v4 | v4 | Benchmark case |
| `benchmark-case-result` | v1, v2, v3, v4, v5 | v5 | Benchmark case result (v5) |
| `benchmark-decision-case` | v1 | v1 | Decision-model bake-off case |
| `benchmark-decision-run` | v1 | v1 | Decision-model bake-off run |
| `benchmark-fixture` | v1, v2 | v2 | Benchmark fixture (v2, DRAFT) |
| `benchmark-oracle` | v1, v2 | v2 | Benchmark oracle (v2, DRAFT) |
| `benchmark-run-manifest` | v1 | v1 | Benchmark run manifest |
| `benchmark-run-provenance` | v1 | v1 | Benchmark run provenance (v1) |
| `benchmark-scorecard` | v1, v2, v3, v4 | v4 | Benchmark scorecard (v4) |
| `benchmark-suite-manifest` | v1 | v1 | Benchmark suite manifest |
| `candidates-request` | v1, v2, v3 | v3 | Candidate read request |
| `candidates-response` | v1, v2, v3 | v3 | Candidate read response (v3: attributes from the pack) |
| `canonical-input` | v1, v2 | v2 | Canonical input |
| `capability-descriptor` | v1, v2, v3 | v3 | Capability descriptor |
| `capability-evidence-record` | v1 | v1 | Capability evidence record |
| `clarification` | v1 | v1 | Clarification request |
| `clarification-answer` | v1 | v1 | Clarification answer |
| `clarification-view` | v1 | v1 | Clarification view |
| `clock` | v1 | v1 | Clock definition |
| `common` | v1, v2, v3 | v3 | Common definitions |
| `confirmation-answer` | v1 | v1 | Confirmation answer |
| `confirmation-event` | v1, v2 | v2 | Confirmation event |
| `confirmation-request` | v1 | v1 | Confirmation request |
| `connector-mapping` | v1 | v1 | Connector mapping (v1) |
| `connector-qualification-record` | v1 | v1 | Connector command qualification record (v1) |
| `context-snapshot` | v1, v2 | v2 | Context snapshot |
| `conversation-response` | v1 | v1 | Conversation response |
| `conversation-start-request` | v1 | v1 | Conversation start request |
| `customer-answer` | v1 | v1 | Customer answer |
| `decision-grant` | v1, v2 | v2 | Decision Grant |
| `decision-record` | v1, v2, v3 | v3 | Decision Record |
| `enums` | v1, v2, v3, v4, v5 | v5 | Core value lists (v5) |
| `errors` | v1, v2, v3, v4, v5 | v5 | Error envelope and catalogue (v5, the public body) |
| `evidence-descriptor` | v1 | v1 | Evidence descriptor |
| `evidence-item` | v1 | v1 | Evidence item |
| `evidence-payload` | v1 | v1 | Evidence payload |
| `evidence-source` | v1 | v1 | Evidence source descriptor |
| `execution-limits` | v1 | v1 | Execution limits |
| `execution-receipt` | v1 | v1 | Execution Receipt |
| `explanation-facts` | v1, v2, v3 | v3 | Explanation facts |
| `fault-plan` | v1, v2, v3, v4 | v4 | FaultPlan |
| `handoff-setting` | v1 | v1 | Handoff setting |
| `handoff-setting-change-request` | v1 | v1 | Handoff setting change request |
| `handoff-setting-changed-payload` | v1 | v1 | Handoff setting changed payload |
| `handoff-verdict-payload` | v1 | v1 | Handoff verdict payload |
| `inbound-event` | v1 | v1 | Inbound event |
| `integration-contract` | v1, v2 | v2 | Integration contract (v2) |
| `intent-node` | v1, v2 | v2 | Intent node |
| `intent-object` | v1, v2, v3, v4, v5 | v5 | Intent Object (v5) |
| `intent-slot` | v1, v2, v3 | v3 | Intent slot |
| `investigation-response` | v1 | v1 | Investigation response |
| `masking-limits` | v1 | v1 | Masking limits |
| `memory-observation` | v1, v2 | v2 | Memory observation |
| `message-request` | v1 | v1 | Message request |
| `mode-change-request` | v1 | v1 | Mode change request |
| `mode-changed-payload` | v1 | v1 | Mode changed payload |
| `mode-config` | v1 | v1 | Mode config |
| `mode-held-payload` | v1 | v1 | Mode held payload |
| `money` | v1, v2 | v2 | Money and quantity |
| `noema-resolution` | v1 | v1 | noema.resolution |
| `outcome-definition` | v1 | v1 | Outcome definition |
| `outcome-updated` | v1 | v1 | outcome.updated event |
| `outcome-verdict` | v1 | v1 | Outcome Verdict |
| `overlay-card` | v1 | v1 | Overlay card |
| `pack` | v1, v2, v3 | v3 | Pack |
| `plan` | v1 | v1 | Plan |
| `policy-rule` | v1, v2 | v2 | Policy rule |
| `policy-version` | v1 | v1 | Policy version |
| `proposal-reply` | v1 | v1 | Proposal reply and status (Mode 2) |
| `qualification-record` | v1 | v1 | Model qualification record (v1) |
| `qualification-run` | v1 | v1 | Qualification run record (v1) |
| `reason-catalogue-entry` | v1 | v1 | Pack reason catalogue entry |
| `recon-rule-set` | v1 | v1 | Reconciliation rule set |
| `reconstruction` | v1, v2, v3, v4, v5 | v5 | Reconstruction response (v5) |
| `record-event` | v1, v2, v3, v4, v5, v6 | v6 | Record event (v6) |
| `record-event-versions` | v1, v2 | v2 | Record event versions |
| `recovery-request` | v1 | v1 | Recovery request |
| `scorecard-view` | v1, v2 | v2 | Scorecard view (v2) |
| `session-limits` | v1 | v1 | Session limits |
| `sla-evaluated-payload` | v1, v2 | v2 | SLA_EVALUATED payload |
| `sse-event` | v1, v2 | v2 | SSE event payload |
| `trust-limits` | v1, v2, v3 | v3 | Trust limits |
| `trust-profile` | v1 | v1 | Trust profile |
