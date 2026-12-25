# cmd/modeinit

Date: 2026-12-22 · Status: built (TRU-22, P1); not yet merged

## What this is for

Gives a tenant its initial capability modes without a code change (SoT v1.18 §39: a capability is inactive until enabled). It is the provisioning path, and it is **not** a way round the audit trail: it sets each mode through the same store as an operator (`modestore.Seed`), under the same rules (`modes.Decide`), and writes the same `CONFIG_CHANGED` Record event as a named operator.

## How to run

```
modeinit --tenant ID --operator NAME --dsn-file FILE --key-dir DIR --key-max-active N \
         --pack-dir DIR --pack-manifest FILE --pack-max-bytes N \
         [--pack-set-root DIR --pack-set-manifests 'REF=FILE ...'] --evidence-dir DIR --modes-file FILE
```

Every argument is required, but for the two of the pack set, and none has a default. The two are given together, for tenants bound to several packs (A2116): each pack lies in `<root>/<ref>/`, and FILE is its manifest there, as in the core's `NOEMA_PACK_SET_ROOT` and `NOEMA_PACK_SET_MANIFESTS`. Nothing secret is an argument: the tenant's admin emitter login (DSN file, mode 0400) and the admin signing keys are files. `--modes-file` is a JSON array of `mode-change-request.v1`, one for each capability to set, with `expected_version` 0 and the default segment; it names every setting. Example: `synthetic/modes/bench_modes.synthetic.json`.

Output: one JSON line, `{"seeded":N,"already_set":M}`. Exit codes: 0 done (or already done), 1 refused by the rules (the sentence names the capability and the closed refusal code), 2 usage or a file that cannot be used, 3 the command could not run.

## What it guarantees

- Nothing is set that the file does not name: no default mode, never `GOVERNED` by default, no wildcard; an empty file sets nothing. Loading a pack activates nothing.
- A capability that already has a setting is left exactly as it is (`ALREADY_SET`): provisioning never overrides an operator.
- Every rule of a mode change holds: the caps, no raise while the kill switch is on, and no `GOVERNED` on a real tenant without a committed capability evidence record (no waiver path, A1792 (d)), `GOVERNED` only for a capability that exactly one pack of the tenant's set declares (A2116), and no `ASSISTED` at all until noema#1629 merges (A2126). The tenant's class (real or synthetic) is **not** set here: it is provisioning data only the migrating role writes (`provision-tenants.sh`, migration 0106), so a run cannot make its own tenant synthetic.
- The whole file is read and checked before the database is opened.
- Before the modes it records, once, that the tenant's handoffs stay in the operator console (TRU-25, A2046; `handoffs.go`): version 1 of the tenant's default handoff setting with its CONFIG_CHANGED event, by the same operator. A tenant that has a setting keeps it. If it cannot be recorded, no mode is set.

## Who may run it, and the limit

Whoever holds the tenant's admin emitter login and the admin signing keys: the same authority as the `ops` process. The name given by `--operator` is the author the Record shows; whoever runs the command asserts it, and it is not verified by a token (the operator token is for the route). A deployment that needs a verified person for its initial modes sets them through the route instead.

## Handoff capabilities

A write for a handoff or an escalation (route a case, create an escalation case) is mode-gated like any other write (status/TRU-21.md, CONFLICT 1). **A customer enables their handoff capabilities explicitly**, by naming them in this file or through the route; the GW1 benchmark composition does so in `synthetic/modes/bench_modes.synthetic.json`. With no setting, a case is not handed off by Noema's write, as with the kill switch.

## How to run its tests

`cd services/core && go test ./cmd/modeinit`.
