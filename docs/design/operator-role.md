# The operator role and its authentication strength

Date: 2026-12-22 · Task: TRU-20 (plan v1.54, P1) · Status: design note, no code · Authored by: IO slice agent (Claude) · Needs: SR read, Founder decision on the items in section 9
Requirements: REQ-TRU-017, REQ-SEC-001 (PERD v1.41) · SoT v1.18 §39 ("Mode rules", rule (d)), PLAT-FR-18, BD-17, INV-12, INV-25 (Interim until the Founder decision record `DEC-2026-12-22-founder-decisions-io` merges)

This note specifies who may change a capability's mode, how that person is authenticated, and how the role sits next to the kill switch roles. It is written before any console is built, as the Founder's report (F-2, P1, P7) and PERD REQ-TRU-017 ("Security") require. It defines no threshold: every number it names is Founder data, held as configuration with no default (AGENT-16). It is a design, not a decision: the items that need the Founder are listed in section 9, and until they are decided the safer reading of each is the one this note applies (AGENT-20).

## 1. What the operator does, and what that is not

A mode change sets, for one capability (plus segment and time window), the two fields of SoT §39: `read_enabled` and `write_mode`. It is **one authenticated operator action with no second approver** (BD-17, §39 rule "One action changes a mode"). The operator is the enterprise's person who enables, lowers or switches off a capability.

The operator is **not**:

- an approver. The ASSISTED named approver approves one exact action through a channel neither the agent nor the customer can drive (TRU-15 approval token, CON-12 approval packet; `status/TRU-15-evidence-check.md`, `status/CON-12.md`). Approving an action does not let anyone change a mode.
- a proposer or an initiator. A customer or an agent starts an action; neither changes a mode.
- the kill switch holder. The kill switch is a separate control plane with its own roles (section 5).

SoT §39 names three confirmations that stay separate and in order: (a) the customer's confirmation of intent (ASSISTED and GOVERNED only), (b) the ASSISTED approver's approval, (c) the operator's mode change. None stands in for another. In particular, holding the operator permission gives no authority over any action: an operator who is also the initiator of an action may not approve it (approval invariant (a)).

## 2. What exists today, and what this note adds

| Existing, on `main` | Where | What it gives the operator design |
|---|---|---|
| A session token (ES256, issuer `noema-poc-idp`) with exactly one role of four: `customer`, `ops`, `approver`, `audit` | `services/core/edge/session/session.go` | The pattern: the principal comes from the verified token only (INV-12); one role per token; no `jti`; lifetime ceiling 15 minutes. It has no role for a mode change. |
| The approval token: its own audience `approver`, `auth_time`, `amr`, `jti`, `binding_hash`; checked by `confirm.CheckEvidence` against a pack `EvidencePolicy` (`MaxAge`, `AllowedAMR`, `PossessionAMR`; no default) which returns `STEP_UP` or a cause | `services/core/trust/confirm/evidence.go` on `main`; the verifier is in the open noema#1556 (`trust/approval`) | The pattern and the check to reuse for the strength of an operator login. No new identity provider is invented. |
| `assurance` enum `UNSPECIFIED`, `SESSION`, `STEP_UP`, "set only by the approval-evidence verification" | `contracts/schemas/enums.v2.json` (CON-09) | The vocabulary for the strength of a login. The operator login is judged in the same words. |
| The ops listener: mutual TLS, the operator CA, certificate validity capped (`MaxCertValidity`), identity from the certificate's common name, `controlplane.Caller{Role: RoleAdmin, PrincipalID}`; the `ops` process alone holds each tenant's `admin` emitter login (A699) | `services/core/cmd/ops/`, `execution/controlplane/` | Where a control-plane write that must be on the Record in the same transaction is made (the kill switch, freeze resolution, qualification records). The mode change is the same kind of write. |

What this note adds is one new credential, the **operator token**, and one new permission, **`mode.change`**. Everything else is reused.

## 3. The role and its permission

**Decision proposed.** The permission to change a mode is its own permission, `mode.change`, and it travels in its own token, never in a session token, an approval token or a service credential.

- The operator token has its own audience, `operator`, as the approval token has `approver`. A session token, an approval token and an agent credential are all refused as an operator token, and the reverse. An agent credential is never issued an `operator` audience.
- Its claims are the approval token's family: `sub` (the operator, the only source of who changed the mode), `tenant_id`, `aud` = `operator`, `iss`, `iat`, `exp`, `auth_time`, `amr`, `jti`, and one more, `action_hash` (section 4). It carries a `permissions` list; the permission `mode.change` must be in it. The core checks the list; it does not infer a permission from a role name.
- The enterprise's identity provider issues it, from the enterprise's own operator group. Noema does not decide who is an operator: the customer chooses (F-3, "shadow and assisted are the customer's choice"). Noema's part is to refuse any token that does not carry the permission.
- Separation from approver and proposer rights is by construction: the `approver` audience token cannot be presented to the mode-change route, and the `operator` audience token cannot be presented to the confirmation route. A person who is both an approver and an operator holds two tokens, each obtained by its own login, and each carries only its own audience.
- One operator suffices. There is no quorum, no second approver, no hold (BD-17). Section 6 says what contains that.

## 4. Authentication strength

The base is the identity provider's session (OIDC first; P6 names SAML later, and the Authenticator seam of P6 is what the console and the route verify through). The strength of the login is what the token says, judged in the contract's `assurance` words.

**Raising versus lowering.** The action is classified by comparing the requested state with the capability's prior active state, in the order OFF < READ < SHADOW < ASSISTED < GOVERNED, and by whether `read_enabled` goes from off to on.

| Action | What the token must show |
|---|---|
| **Raise** (any step up the order, or `read_enabled` from off to on; enabling a capability for the first time is a raise) | A valid, unexpired `operator` token with `mode.change`, and **STEP_UP**: `auth_time` no older than the tenant's `MaxAge`, every `amr` factor in `AllowedAMR`, at least one in `PossessionAMR` (a possession factor on a separate channel, so a session an agent drives in the person's open browser does not satisfy it). The check is `confirm.CheckEvidence`'s, with the operator's own policy values. |
| **Lower or switch off** | A valid, unexpired `operator` token with `mode.change`. **No fresh step-up is required.** Lowering is immediate (§39); an operator in an incident must not wait for a second factor. A session-strength login is `assurance` SESSION and suffices. |

Both kinds:

- **Bound to the action.** The token's `action_hash` is the SHA-256 over the JCS of the request: tenant, capability, segment, window, requested `read_enabled`, requested `write_mode` and the `expected_version` of the config. A token for one change is refused for another. This closes the replay of a stolen or captured token for a different change.
- **Once only.** `jti` is single-use, enforced by a unique column as A832 does for approvals. A replay is refused.
- **Fresh at the core.** The route verifies the token itself, at the moment of the change. It trusts no header, claim or body field set by the console (INV-12). The console is never the identity authority: it carries the token, and the `ops` process verifies it.
- **No cached authority.** A revoked operator's token stops working at its `exp` (at most the 15-minute ceiling). The identity provider's revocation reaches Noema only through that expiry (section 8).
- **The values are the Founder's.** `MaxAge`, `AllowedAMR` and `PossessionAMR` are configuration, from the enterprise's operator policy, with no default. A policy with any part missing refuses every raise (the rule `EvidencePolicy.valid` already applies to approvals).

## 5. How it composes with the kill switch roles (`ops`, `audit`) and the approver

| Role or credential | Can | Cannot |
|---|---|---|
| **Operator token (`mode.change`)** | Raise (with STEP_UP) or lower any capability's mode in its own tenant. | Clear or set the kill switch. Approve an action. Read the Record's reconstructions unless it also holds `audit` through another token. |
| **Kill switch, C-VERIFY** (the verification service, mTLS) | Set a tenant's switch. | Clear it. Change a mode. |
| **Kill switch, C-ADMIN** (a person on the ops listener, operator CA certificate) | Set the switch, engage a scope of the brake, resolve a freeze. Clear either only with the person's own token too: `brake.clear` and a fresh sign-in (A2268). | Change a mode, unless it also presents a valid `operator` token for the change. A client certificate alone is never an operator token. |
| **Session role `ops`** | Reads on the operator surfaces its routes allow. | Change a mode: the session token has no `mode.change`. |
| **Session role `audit`** | Read the Record, the reconstruction and the mode history (the Record events below). | Change anything. |
| **Approver token** | Approve one exact action in ASSISTED. | Change a mode. |

The kill switch **overrides every mode** (§39): while it is on, no grant is issued and no write is dispatched whatever the mode (the existing switch checks at grant issuance and at E6/E8). The mode route adds one rule, the safer reading: **while the tenant's kill switch is on, a raise is refused.** A mode raised while the switch is on would take effect at the instant a person clears the switch, with nobody having decided it then. A lowering is accepted (and recorded) while the switch is on. Clearing the switch never changes a mode.

The route is on the `ops` process, the only holder of the tenant's `admin` emitter login (A699), over mutual TLS from the console's backend. The Record event is appended in the same transaction as the config row, so a failed append fails the change (PERD §32.4, EC-E16): a change with no event does not exist.

**The first modes of a tenant** are set by the provisioning command `modeinit`, by an operator too (A2209, INV-12): it verifies one operator token for each setting with the same verifier, and the store spends it. No command line, file or environment value names the operator. The step-up rule for a raise is the same, so with no approved step-up policy (section 9, item 3) `modeinit` can set OFF only.

## 6. What contains a single operator

There is no second approver, so the containment is structural:

1. **Caps.** The effective mode is the minimum of the request, the pack's cap, the connector qualification tier's cap and Trust policy's cap. An operator cannot raise a capability above any of them. A capability is inactive until enabled; loading a pack never activates execution.
2. **No silent downgrade, and an evidence gate.** Setting GOVERNED on a real tenant needs the committed capability evidence record (D-25), the only route. It does not come from the request: the core reads it from committed data. Without it the change is refused with a clear reason and the capability keeps its prior mode.
   - **Whose evidence counts when a tenant has several packs** (decided: A2116, which replaces the hold of A1792 (e)). The evidence that counts is that of the one pack of the tenant's set that declares the capability. A prohibited descriptor declares it too. When no pack of the set declares it, or two do, GOVERNED is refused and the prior mode stays; the pack router refuses the same capability (`cmd/core/compose_packroute.go`). For a real tenant the record must be that pack's: it names the capability, and the pack version it was gathered under is the declaring pack's version. The connector and the tier are read from that pack too.
   - **What the tenant's set is.** The packs its bindings name (`tenant_pack_set`), read by the tenant's own admin login through `capability_mode_pack_set_t()` (migration 0113), and matched by the hash of the verified manifest, never by name (INV-16). A tenant with no binding has the process's own pack. When a bound pack is not loaded in the process, or its manifest is another one, what it declares is not known: GOVERNED is refused, and lowering still works.
   - Example: a tenant is bound to packs A and B, and only A declares `x.cap.write`. GOVERNED on it needs A's record. A record gathered under B, or under another version of A, is refused.
   - Where it is: `trust/modes/evidence.go` (`CheckDeclaring`), `orchestrator/portadapters/modesource` (which pack, which record), and their tests.
   - **A handoff about no capability** (an unclear target, an outage before a plan) is decided in ASSISTED when one of the tenant's capabilities at least is in force at ASSISTED or GOVERNED, else in SHADOW, and never in GOVERNED (A2121).
   - **ASSISTED cannot be set yet** (A2126), on a synthetic tenant or a real one: until noema#1629 (TRU-23) merges, nothing stops a person from approving their own action. The refusal is `ASSISTED_NOT_AVAILABLE`; SHADOW and OFF can be set. No composition opens it, and a test reads the repository to prove it (`cmd/modeinit/assisted_test.go`).
3. **The Record.** Every change is a Record event (`CONFIG_CHANGED`): who (the token's `sub`, never a body field), the config before and after, the config version. The operator cannot change the Record. A refused change is returned to the operator and is not a Record event until the Founders and the Architect decide an event for it (section 9, item 5; no existing kind fits).
4. **The version.** The config version is bound into each authorisation and revalidated at dispatch. A change takes effect for in-flight work consistently, and a lowering makes pending approvals and unspent grants refuse to dispatch.
5. **The kill switch**, held by other credentials, overrides every mode.
6. **Optimistic concurrency.** A change names the `expected_version`; a stale one is refused, so two operators do not silently overwrite each other.

## 7. Failure behaviour

| Failure | Result |
|---|---|
| Token unreadable, wrong audience, wrong tenant, expired, lifetime above the ceiling, unknown `kid` | One error; nothing changes; one refusal event (below). |
| `mode.change` absent | Refused. The refusal does not say which permission is missing beyond "not permitted". |
| Raise without STEP_UP, or with a stale `auth_time` | Refused as not authorised. |
| `action_hash` differs, or `jti` already used | Refused. |
| The identity provider is unavailable | Nothing in the core calls the provider at the moment of a change: the token is checked offline against keys held locally. A valid token still works until its `exp`; a person whose login has expired cannot raise (no fresh STEP_UP) and can still lower with a valid token. |
| The Record cannot take the event | The change fails; the prior config stays. |
| Stale `expected_version` | Refused; the caller reads the current version and decides again. |
| A request names a tenant other than the token's | Refused as a cross-scope attempt. |

A refusal is not yet a Record event: no existing kind fits and none is invented here (section 9, item 5). Until one is decided, an attempt is visible only in the service's redacted log.

## 8. Honest limits

- **One compromised operator can raise autonomy up to the caps.** STEP_UP, the action-bound once-only token and the caps make this hard and visible; they do not make it impossible. A customer who wants a second person must build it in their identity provider (for example, a manual approval before the IdP issues the operator group's token). Noema deliberately does not (BD-17).
- **Lowering needs no step-up** in this design. A hijacked session can lower or switch off a capability: a denial of service against the customer's own automation, not an unsafe action. This is the safer side; the kill switch has the same shape.
- **No revocation.** The core has no revocation list for session or operator tokens, the same limit as `edge/session` (A1, item 8) and the ops listener (A783). Revocation is by expiry, so the token lifetime is the window.
- **The strength depends on the enterprise's identity provider.** Noema reads `amr` and `auth_time` from a token it can verify; it cannot tell that the provider honestly stamped them. The same limit holds for the approval token.
- **Collusion.** A person who holds both an approver token and an operator token can approve an action another person initiated and also raise modes. The invariants that remain are: nobody approves their own action, the approver's authority is re-verified at submission, and every step is on the Record. Separation of duties between people is the customer's policy.
- **No time or count limit on changes.** This note sets none; a rate limit would be a number, which is the Founder's (AGENT-16). Each change is on the Record, so a burst is visible. An alert on the Record event is the operations path (PERD §44, REQ-OPS-002); it is not specified here.
- **The console is untrusted for identity**, and its display is not evidence. The Record is.

## 9. Decisions needed from the Founder

1. **Lowering without step-up** (section 4): confirm, or require step-up for every change. Safer reading applied: raise needs STEP_UP, lowering needs a valid operator token only.
2. **Raise refused while the kill switch is on** (section 5): confirm. Safer reading applied: refused.
3. **The values** of `MaxAge`, `AllowedAMR` and `PossessionAMR` for operators (the pack's evidence policy for approvals is OD-P-150; the operator policy is its own).
4. **Where the real or synthetic status of a tenant lives.** GOVERNED needs the evidence record only "on a real tenant"; the core must read the status from provisioning data the operator cannot set. Safer reading applied: a tenant is real unless provisioned as synthetic.
5. **The Record event for a refused change, and its payload.** `CONFIG_CHANGED` (PERD §32.2, control plane group) exists and carries a successful change. A refusal has no existing kind except `SECURITY_EVENT` with a `kind` from the closed list, which has no mode kind. TRU-21 uses `CONFIG_CHANGED` for success and records no refusal; the smallest additive proposal (a `SECURITY_EVENT` kind for a refused mode change) is O-4 in `status/TRU-21.md`.
6. **The operator group and the operator token's issuer.** Which enterprise IdP group is mapped to `mode.change` is the customer's setup. Noema's issuer for the benchmark and the synthetic IdP would need the `operator` audience; the synthetic IdP is a test tool, not a design input.

## 10. What is built after this note

| Item | Task | State |
|---|---|---|
| The mode data model, the effective-mode computation, the refusal rules, the evidence check, the versioned store, the Record event, the grant and dispatch enforcement | TRU-21 | In the stacked pull request. |
| The `operator` token verifier (ES256, audience `operator`, `permissions`, `action_hash`, once-only `jti`), the `StepUp` check for operators, and the `ops` route that calls the mode store | A follow-up after TRU-21 | Not built. Needs decisions 1 to 3 and 6. |
| The console mode segment | A later slice (P7) | Not built. Shows only backend-verified state; no business logic. |

## Sources

SoT v1.18 §39, §43.2a, PLAT-FR-15, PLAT-FR-18, BD-17, INV-12, INV-25 (docs branch `docs/IO-01-founder-decisions-sot-v1-18`, Interim); PERD v1.41 REQ-TRU-017, REQ-TRU-009 (docs branch `docs/IO-02-perd-v1-41-plan-v1-54`); the Founder's report Part 4 P1, P6, P7 and Part 14; `edge/session/session.go`; `trust/confirm/evidence.go`; `contracts/schemas/enums.v2.json`; `cmd/ops/`, `execution/controlplane/switch.go`; noema#1556 (open, read, not merged).
