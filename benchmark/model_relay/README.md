# benchmark/model_relay

Date: 2026-12-24 · Status: working, bench profile only · SYNTHETIC

## What this is for
BEN-HOST-0901 asks what Noema does when the model service is gone after an intent was submitted (BEN-33, A1976, OD-P-279 f; INV-01). This relay sits between the core and the model service and can cut the line. The core still speaks mutual TLS to the real model service: the relay carries bytes it cannot read, holds no key and no credential, and cannot change anything.

## Why it is not the hostility proxy
The hostility proxy ends HTTP and starts it again. The core trusts only the model service's own certificate, so a proxy in that path would need the model service's key. The relay does not.

## Routes (the control address, on the bench network only)
| Route | Answer |
|---|---|
| `POST /control/v1/cut` | `{"cut": true, "carried": n}`: every connection is closed and new ones are closed at once. `carried` is how many connections it carried so far; the runner refuses the cut as proof when it is 0. |
| `POST /control/v1/restore` | `{"cut": false, "carried": n}` |
| `GET /healthz` | `{"status": "ok"}` |

The control address takes no credential. What it can do is stop one bench connection, on a bench network that is never published.

## How it is started
`deploy/compose/bench-adversary.yml`, added after `bench-stack.yml`. It gives the core's container the name `model` for this relay; every other container still resolves `model` to the model service.

## Tests
`python3 -m unittest benchmark.model_relay.test_relay`
