# services/core/execution/handoffconn

Date: 2026-12-24 · Task: EXE-18 · Status: built and tested against simulators only; wired to nothing

## What this is for

It sends a handoff to a destination outside the console, through that enterprise's own connector, and reads back whether it arrived. Every destination is reached by the four operations of `action-connector.v1`, so this package knows no product and no kind.

- `Registry` holds the connectors one deployment names, by tenant and connector ID.
- `Dispatcher` implements `controller.Dispatcher` for the command `deliver_handoff`. One call is at most one apply; it never retries.
- `Source` answers the Outcome read-back in the shape of `evidence/effectread.Source`.

Requirements: REQ-EXE-006, REQ-EXE-007, REQ-EXE-010, REQ-CAP-007; INV-03, INV-07, INV-12, INV-14, INV-37.

## The targets file

`NOEMA_HANDOFF_TARGETS_FILE` names one file:

```json
{"schema_version": "1.0", "targets": [
  {"tenant_id": "ten_synthetic01", "connector_id": "main-desk", "kind": "<a kind of the build>", "config": {}}
]}
```

`config` belongs to the kind and is described where the kinds are listed. A credential is never in this file: a config names the path of a file. An unset setting is an empty registry, reported as missing, through which nothing can be sent. Anything else that is not exactly right (an unknown or repeated member, an unknown kind, a repeated pair, a config its kind refuses) stops the start; the error names the setting and the position of the target, never a value.

## What each answer means

| Answer | Class of the controller |
|---|---|
| APPLIED, DUPLICATE | acknowledged; Outcome still has to verify it |
| VERSION_CONFLICT, REFUSED, not bound, state unreadable | rejected; nothing was sent |
| no connector for the tenant, parameters outside the closed set, an incomplete request | an adapter defect; nothing was sent |
| UNKNOWN, or an answer outside the contract | outcome unknown; nothing is sent again |

The read-back is FOUND with one row, ABSENT_AUTHORITATIVE only when the connector says absent AND the signed qualification record of that connector and command allows it now (`Source.Quals` and `Source.Clock`; `connector.Qualification.ProvesAbsence`; A1900), and NOT_YET_KNOWN for everything else: a connector that is not configured, no record, a record that lists NO_AUTHORITATIVE_ABSENCE, an expired or unreadable record, and a source built with no reader or no clock. A connector's own word is never proof of absence.

## What the caller must know

- **Never dispatch again while an outcome is unknown.** A connector remembers what it sent in its own process. After a restart, a delivery that the target does not show cannot be known, and a new dispatch would send again. The controller's grant and key prevent it, not this package.
- A handoff takes no slot, so the slot key of the request is empty. The contract requires one; the dispatcher then uses `handoff:<handoff_ref>`.
- The dispatcher binds the connector before every send, so a credential that stopped working sends nothing.
- The dispatcher uses the grant's version for `noema.handoff:<handoff_ref>`, or reads the version when the grant names none. The connector still refuses a second delivery.
- `Dispatcher.ConnectorRef` is a function until `controller.DispatchRequest` carries the reference itself.

## A new kind of destination

Write a connector on `platform/connectorsdk`, add its builder to the list of kinds under `adapters/`, and run `handofftest.Run` over it. Nothing changes here: `notebook_test.go` proves it with a kind that no other file knows.

## Tests

`cd services/core && go test -race ./execution/handoffconn/...`
