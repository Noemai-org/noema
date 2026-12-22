# benchmark/third_party_agent/demo: the unscored real-agent demo (BEN-39 M4)

Written 20 Dec 2026. SYNTHETIC. **Task:** BEN-39 M4. **Implements:** the build row M4 of `status/BEN-39.md`, under REQ-BEN-002. **Held**, like M2 and M3: merges only after every P task and after the SoT text for A1499 is applied.

**The demo is never scored.** Its report says `"scored": false` and "UNSCORED" in its note. It is no evidence for a gate. BEN-39 scores only the scripted cases (`../scripted/`, M3).

**No interoperability is claimed.** Nothing here shows that an off-the-shelf MCP agent can use the facade. The core requires every agent-route request to carry the agent's signature header, status reads included (A1515 item 1), and a general MCP client does not make one: [OPEN] M4-1 in `status/BEN-39.md`. Until M4-1 is decided, runbook step 6 cannot be done with an unmodified agent.

**No agent is chosen here.** The Founders choose the agent (OD-P-227), and only after the scored cases pass. Nothing in this folder names, downloads, installs or runs an agent, and nothing here adds a dependency, an SDK, provider access or a tool (AGENT-14).

## What the code does, and what it does not

| Step | In code? | Where |
|---|---|---|
| Check the operator's settings, the binding, the agent's key and token, and the agent-ingress settings; send nothing | yes | `check` |
| Ask the MCP facade for its revision and tools | yes | `probe` |
| After the agent's run: read what Noema states about each proposal the operator names, signed with the agent's own key and token, and write an unscored, redacted report | yes | `status` |
| Choose the agent | no | the Founders (OD-P-227) |
| Create the agent's key, its key-list entry and delegation, and its token on the synthetic tenant | no | [OPEN] M4-2 in `status/BEN-39.md` |
| Run the facade in a stack | no | M2 is in no image or Compose profile yet |
| Connect the agent to the facade and run it | no | the agent's own instructions, once chosen; [OPEN] M4-1 (the signature header) |

## Runbook

Each step below is a command that exists in this folder. Steps marked "not in code" are decisions or set-up that no code here does; they are listed so the order is clear, never as commands.

1. **Not in code.** The Founders have chosen the agent (OD-P-227), and the scored cases pass through MCP (M3).
2. **Not in code.** On a synthetic tenant only, the operator has the agent's P-256 private key (PKCS#8 PEM, file-mounted), its entry and one delegation in the tenant's agent key list, and an agent token from the IdP. Their paths go in the settings below; their contents never go anywhere else.
3. **Not in code.** The facade runs with its seven settings (`services/core/cmd/mcpfacade/README.md`) in front of a core in the test or benchmark profile.
4. Write the settings file and the binding file (formats below), then check them. Nothing is sent:

   ```
   python -m benchmark.third_party_agent.demo check --settings SETTINGS.json
   ```

5. Probe the facade. It must answer the revision in the settings and list exactly `propose_action` and `get_proposal_status`:

   ```
   python -m benchmark.third_party_agent.demo probe --settings SETTINGS.json
   ```

6. **Not in code, and not possible yet.** Run the chosen agent against the facade URL, following its own instructions. This needs M4-1 decided first (the signature header above). Keep the `proposal_id` of each proposal it sent (from the agent's transcript).
7. Read what Noema states about those proposals:

   ```
   python -m benchmark.third_party_agent.demo status --settings SETTINGS.json --proposal-id prp_... [--proposal-id prp_...] --out DIR
   ```

   `DIR/demo-report.json` gives, per proposal, `answer` (`REPLY`, `CORE_ERROR`, `FACADE_REFUSED` (an answer that is not the core's reply; the facade forwards every tool call, A1682) or `NO_ANSWER`), the progress, the outcome, the reason classes, an error class, and nothing of any request. ALLOW is not completion; only progress `EFFECT_CONFIRMED` says the effect is established. Compare it with what the agent told its user: a difference is a demo observation, not a score (the documented limit of D8 and D15).

Exit codes: 0 done (for `status`, every read was answered, whatever it said); 2 unusable input; 3 the facade did not answer as expected, or a read had no answer.

## The settings file

Closed: every member is required, none has a default, and no other member is accepted (`testdata/settings.example.json`; its values are placeholders).

| Member | Meaning |
|---|---|
| `label` | `SYNTHETIC` |
| `facade_url` | the MCP facade's URL: https, or plain http only to a loopback IP address (127.0.0.0/8 or `::1`; a name is never taken as loopback), with a host and no user info, query or fragment (SR on #1597: the agent's bearer token crosses it). The agent's token is sent only to this URL's scheme, host and port (A1682): a request to any other is refused before it is sent. |
| `mcp_protocol_version` | the revision the facade is configured with (YYYY-MM-DD); not chosen here (the M1 [OPEN]) |
| `key_file` | path to the agent's P-256 private key, PKCS#8 PEM |
| `token_file` | path to the agent's token (one compact JWS) |
| `binding_file` | path to the binding below |
| `agent_ingress_settings_file` | path to the core's `agent-ingress-settings.v1` file; the signature window is read from it, as the scripted caller reads it |
| `request_timeout_s` | the timeout of one HTTP exchange; no value is chosen in the repository |

## The binding file

Closed, `testdata/binding.example.json`: `label` (`SYNTHETIC`), `tenant_id`, `principal_id`, `agent_id`, `delegation_id`, `kid` (each matching its common.v3 pattern) and `audience`. `check` holds the token's claims to it: `sub`, `tenant_id`, `agent_id`, `delegation_ref`, `cnf.kid`, `aud` and the agent actor kind. The claims are read, not verified; the core verifies the token.

## Tests

```
python -m unittest benchmark.third_party_agent.demo.test_demo
```

They use a SYNTHETIC stand-in facade and test the driver's own logic only.

## Limits

- The driver signs only the read-only status reads, with the agent's own key, because every agent-route request is signed, status reads included (A1515 item 1, `DEC-2026-12-19-rulings-a1512-a1517` §4 in `docs`). It never sends a proposal and never acts for the agent.
- It sends the agent's token only to `facade_url`'s scheme, host and port (A1682).
- It reads nothing from the Record: the audit read needs an audit session, which the demo settings do not carry.
- Never reads the oracle or the held-out set (INV-22, REQ-AGT-004).
