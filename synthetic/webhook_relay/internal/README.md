# synthetic/webhook_relay/internal

Date: 2026-12-06 · Status: container folder

## What this is for

Holds the packages of the relay.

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
| config/ | settings and credential refusal | [synthetic/webhook_relay/internal/config](config) |
| server/ | HTTP surface | [synthetic/webhook_relay/internal/server](server) |
| store/ | append-only delivery file | [synthetic/webhook_relay/internal/store](store) |
| verify/ | Standard Webhooks signature check | [synthetic/webhook_relay/internal/verify](verify) |

## How to run its tests

No test command found for this folder; run the module's tests from its root (see the module README).

## Sources and gaps

- Read: folder listing only.
