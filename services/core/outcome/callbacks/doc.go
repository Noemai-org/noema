// Package callbacks: Signed outcome.updated callbacks with bounded retry to allow-listed targets.
//
// Implements: REQ-VER-005, REQ-API-006, REQ-SEC-009.
//
// May import: platform/{clock,crypto,config,telemetry,redaction,egress}, internal/contracts.
//
// Must never: call a target that is not on the allow-list; send an unsigned event; retry beyond the budget;
// leak unmasked data.
//
// Created by T1 of DEC-2026-10-20 (PERD v1.11 §64.2). Built at ING-23: the deliverer (deliver.go) and the egress poster (poster.go). The schedule, the timeout, the tenant concurrency
// and the response cap are config fields with no default. The production Signer (Outcome's own key outcome.ed25519.N, label noema/outcome-updated/v2, R37), the sent and health
// stores and the tenants' endpoint reader are not built here; their ports are.
package callbacks
