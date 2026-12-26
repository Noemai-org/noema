# cmd/modeinit

Date: 2026-12-25 · Status: built (TRU-22, P1); not yet merged

## What this is for

Gives a tenant its initial capability modes without a code change (SoT v1.18 §39: a capability is inactive until enabled). It is the provisioning path, and it is **not** a way round the audit trail: it sets each mode through the same store as an operator (`modestore.Seed`), under the same rules (`modes.Decide`), and writes the same `CONFIG_CHANGED` Record event.

## How to run

```
modeinit --tenant ID --operator-key-dir DIR --operator-issuer ISSUER \
         --operator-max-lifetime-seconds N --operator-skew-seconds N \
         [--operator-stepup-max-age-seconds N --operator-stepup-allowed-amr LIST --operator-stepup-possession-amr LIST] \
         --dsn-file FILE --key-dir DIR --key-max-active N \
         --pack-dir DIR --pack-manifest FILE --pack-max-bytes N \
         [--pack-set-root DIR --pack-set-manifests 'REF=FILE ...'] --evidence-dir DIR --modes-file FILE < TOKENS
```

Every argument is required, but for the two of the pack set and the three of the step-up policy, and none has a default. The two of the pack set are given together, for tenants bound to several packs (A2116): each pack lies in `<root>/<ref>/`, and FILE is its manifest there, as in the core's `NOEMA_PACK_SET_ROOT` and `NOEMA_PACK_SET_MANIFESTS`. Nothing secret is an argument: the tenant's admin emitter login (DSN file, mode 0400) and the admin signing keys are files, and the operator tokens are on standard input. `--modes-file` is a JSON array of `mode-change-request.v1`, one for each capability to set, with `expected_version` 0 and the default segment; it names every setting. Example: `synthetic/modes/bench_modes.synthetic.json`.

Output: one JSON line, `{"seeded":N,"already_set":M}`. Exit codes: 0 done (or already done), 1 refused by the rules (the sentence names the capability and the closed refusal code), 2 usage or a file that cannot be used, 3 the command could not run.

## What it guarantees

- Nothing is set that the file does not name: no default mode, never `GOVERNED` by default, no wildcard; an empty file sets nothing. Loading a pack activates nothing.
- A capability that already has a setting is left exactly as it is (`ALREADY_SET`): provisioning never overrides an operator.
- Every rule of a mode change holds: the caps, no raise while the kill switch is on, and no `GOVERNED` on a real tenant without a committed capability evidence record (no waiver path, A1792 (d)), `GOVERNED` only for a capability that exactly one pack of the tenant's set declares (A2116), and no `ASSISTED` at all until noema#1629 merges (A2126). The tenant's class (real or synthetic) is **not** set here: it is provisioning data only the migrating role writes (`provision-tenants.sh`, migration 0203), so a run cannot make its own tenant synthetic.
- The whole file is read and checked before the database is opened.
- Before the modes it records, once, that the tenant's handoffs stay in the operator console (TRU-25, A2046; `handoffs.go`): version 1 of the tenant's default handoff setting with its CONFIG_CHANGED event, by the operator of the first setting. A tenant that has a setting keeps it. If it cannot be recorded, no mode is set.

## Who sets the modes, and who may run it

The operator whose token the command verified (INV-12; A2209). Standard input holds **one operator token for each setting of the file, one on a line and in the file's order**. They are the tokens the mode route of `cmd/ops` takes, from the same identity provider: each is for this tenant and exactly that setting, holds `mode.change`, and is spent once, in the transaction of the change. The person, the permission and the strength of the login are what the token says; the command line names nobody.

- All the tokens are verified before anything is opened. One that is missing, refused or left over stops the run (exit 1 or 2) and nothing is changed.
- The step-up policy (`--operator-stepup-*`) is given whole or not at all. It is a Founder's value and has no default (OD-P-321): with none, every raise is refused with `STEP_UP_REQUIRED`.
- `--profile NAME`: the run profile. Without it, and in every profile but `bench` and `test`, the benchmark's synthetic login and its values are refused and nothing is changed (A2236).
- An empty file sets nothing, and as nobody signed it, it does not record where the handoffs stay either.
- A run again needs new tokens, because they expire. It finds the settings there and changes nothing.

Running it also takes the tenant's admin emitter login and the admin signing keys: the same authority as the `ops` process.

## Handoff capabilities

A write for a handoff or an escalation (route a case, create an escalation case) is mode-gated like any other write (status/TRU-21.md, CONFLICT 1). **A customer enables their handoff capabilities explicitly**, by naming them in this file or through the route; the GW1 benchmark composition does so in `synthetic/modes/bench_modes.synthetic.json`. With no setting, a case is not handed off by Noema's write, as with the kill switch.

## How to run its tests

`cd services/core && go test ./cmd/modeinit`.
