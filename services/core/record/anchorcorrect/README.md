# record/anchorcorrect

REC-07 (REQ-AUD-007, REQ-SEC-001, REQ-SEC-004; INV-11, INV-12): the operator's backend action that appends a **correction anchor** (A2241, approved as A2243). The anchor store is write-once: an anchor that is well formed but wrong can never be deleted, and the verifier would stop that tenant for ever. A correction recovers without deleting or editing anything.

## What it does

`Corrector.Correct(ctx, actor, request)`:

1. refuses unless `actor` is a verified operator session of a valid tenant with the permission `anchor.correct` (`ErrNotAuthorised`) and a fresh step-up (`ErrNotStepUp`); the tenant is the actor's, never the request's (INV-12);
2. validates the request: the wrong anchor's key (one object directly under the actor's own tenant prefix), its store version ID, and a reason (1 to 500 characters of plain text, one line, no run of more than four digits: `record/payloadguard`) (`ErrRequest`);
3. reads the wrong anchor from the store by key and version ID: a typo is not a correction (`ErrNoSuchAnchor`);
4. signs the document with the Record key (`core-record`, newest key) under its own domain tag, `execution/signing.AnchorCorrectionTag`;
5. **records it first** (`Recorder`; PERD 32.4): if that fails nothing is stored (`ErrNotRecorded`);
6. puts it with the put-only writer under `anchors/v1/<tenant>/correction-<hash>.json` (`ErrNotStored` if the store fails after the Record took the event; a second call is safe).

The document is `record/anchor.Correction`. The verifier (`record/verify/corrections.go`) voids exactly the finding the correction names, once the correction verifies; a correction that does not verify changes nothing and is itself an alerted finding. A correction never clears the kill switch.

## What is not built

- The console screen and the operator token's verifier (the step-up check, A2023): `Actor` is the plain data the route's adapter will fill.
- The `Recorder`'s adapter and the Record event type: no existing event type or `SecurityKind` fits, and a new one is a contract change (AGENT-15) that needs the Architect's ruling (`status/REC-07-correction.md`, Q1). The test double asserts the order and the refusal.
- A route in `cmd/ops`.

## Tests

`cd services/core && go test -race -count=1 ./record/anchorcorrect ./record/anchor ./record/verify`
