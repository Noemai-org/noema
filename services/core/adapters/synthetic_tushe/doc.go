// Package synthetic_tushe: Clients for the synthetic enterprise (ledger, switch, destination, customer,
// policy, case, clock): normalise responses and errors behind interfaces.
//
// Implements: REQ-ENV-001, REQ-NFR-006, REQ-EXE-007, REQ-CTX-008.
//
// May import: adapters, platform/{clock,config,crypto,sourceread,telemetry,redaction}, internal/contracts, and
// outcome/verifier for the read port it answers (TargetReader; A1052), never for a verdict.
//
// Must never: expose a monetary call (BD-08); be imported by anything but execution and evidence (import-
// adapters); hold an oracle credential (INV-22).
//
// Created by T1 of DEC-2026-10-20 (PERD v1.11 §64.2). Built so far (ENV-03, first slice): CaseClient, the
// client of mock-case (case_client.go). mock-case is the Noema-run case system, not hosted Tushe; PERD §64.2
// keeps its client here. No client of hosted Tushe exists yet.
package synthetic_tushe
