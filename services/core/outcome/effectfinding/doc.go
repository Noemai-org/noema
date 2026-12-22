// Package effectfinding writes the finding of one find_effect read of a write whose outcome is not known (OUT-06, slice 2; A1091; REQ-VER-006, REQ-VER-008; INV-04, INV-07, INV-19, INV-37, INV-38).
//
// After a governed write with an uncertain outcome (OUTCOME_UNKNOWN), Outcome asks the connector `find_effect` through a read port under the read credential, decides what the answer means with
// effectverify.Decide, and keeps what it believes on the Record: one VERIFICATION_READ event of record-event.v4 minor 4.2 whose payload is the contract's EffectFindingPayload, and, in the same
// transaction, the finding of the write's effect slot. The Record comes first: if the append fails nothing else happens (PERD 32.4, EC-E16). Execution's recovery reads that event and nothing else
// to know whether an absence is on record (execution/recovery, RecordFindings).
//
// It never uses a receipt, an acknowledgement or a write response as evidence, holds no write credential and has no method that writes to the target. It imports no execution, trust, adapter or
// provider package; the Postgres adapter is outcome/store.
package effectfinding
