# synthetic/webhook_relay/cmd

Date: 2026-12-06 · Status: container folder

## What this is for

Holds the entry point of the relay module.

## Tasks and requirements

- ENV-13 – Webhook relay – In review, blocked true (tasks.csv)

## What is done

- Children are indexed in the table below.

## What is not done

- Nothing recorded.

## Blockers and constraints

- SYNTHETIC; Go `internal/` visibility where the folder is called `internal`.

## What it needs

- Nothing.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| webhook-relay/ | the `main` package | [synthetic/webhook_relay/cmd/webhook-relay](webhook-relay) |
| parent | module README | [synthetic/webhook_relay](..) |

## How to run its tests

No test command found for this folder; run the module's tests from its root (see the module README).

## Sources and gaps

- Read: folder listing only.
