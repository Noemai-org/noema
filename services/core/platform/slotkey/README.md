# services/core/platform/slotkey

Date: 2026-12-10 · Status: built, tested

## What this is for

Forms the key of an effect slot (A1086, A1054, A1049; REQ-EXE-009, REQ-CAP-006; INV-31, INV-03): `Derive(family, subjectRef)` returns `family + ":" + subjectRef`. The family is the slot family the capability's descriptor declares (`governed_write.slot_key.family`); the subject reference is the one the Evidence Layer resolved. Two capabilities that can correct the same original share a family, so they share one key, and a second correction meets the slot's unique key in the database (migration 0049).

The agent, the channel, the request text, the capability id and the epoch are not arguments, so none of them can reach the key. A family or subject that is empty, holds a character the connector contract does not allow, or makes the key longer than 200 characters gives no key and `ErrKey`.

Example: `Derive("synth.slot.original_debit", "synth.transaction:TX88213")` is `synth.slot.original_debit:synth.transaction:TX88213`.

## Tasks and requirements

- EXE-14 (the effect slot); ruling A1086 of DEC-2026-12-10-rulings-a1080-a1102. PERD REQ-EXE-009, REQ-CAP-006. SoT INV-31, INV-03, INV-14.

## What is done

`slotkey.go` and `slotkey_test.go`. `trust/grants` calls it to issue a decision-grant.v2 (`Issuer.IssueV2`).

## What is not done

Nothing in `cmd/core` issues a v2 grant yet: that composition is the slot slice of TRU-15 (A890). Execution reads the slot key off the grant; it does not recompute it.

## Blockers and constraints

Standard library only. No power, model or connector import; no vertical term or pack id.

## What it needs

Nothing.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust/grants | issues the v2 grant that carries the key | [services/core/trust/grants/README.md](../../trust/grants/README.md) |
| platform/db | the unique key `(tenant_id, slot_key, slot_epoch)` | [services/core/platform/db](../db) |
