# benchmark/third_party_agent/demo: the unscored scripted-agent demo (BEN-39 M4)

Written 20 Dec 2026, updated 22 Dec 2026. SYNTHETIC. **Task:** BEN-39 M4. **Implements:** the build row M4 of `status/BEN-39.md`, under REQ-BEN-002, and A1741. **Held**, like M2 and M3: merges only after every P task and after the SoT text of A1499 merges (A1735: SoT v1.17, `DEC-2026-12-22-sot-v1-17-a1719-a1720` in `docs`).

**The demo is never scored.** Its report says `"scored": false` and "UNSCORED" in its note. It is no evidence for a gate. BEN-39 scores only the scripted cases (`../scripted/`, M3).

**No interoperability is claimed.** Nothing here shows that an off-the-shelf MCP agent can use the facade. The core requires every agent-route request to carry the agent's signature header, status reads included (A1515 item 1), and a general MCP client does not make one: [OPEN] M4-1 in `status/BEN-39.md`. The scripted agent makes it itself.

**The agent is a scripted SYNTHETIC agent (A1741, which closes OD-P-227).** No real third-party model: the demo must be replayable, and a real model brings data-terms questions (R-18) and non-determinism. The agent is `run`: it sends a fixed script of action proposals through the facade and reads their state, every request signed with its own ES256 key (A1500e), and that key must be the one the tenant's SYNTHETIC key list holds for its kid. Nothing in this folder names, downloads, installs or runs another agent, and nothing here adds a dependency, an SDK, provider access or a tool (AGENT-14).

## What the code does, and what it does not

| Step | In code? | Where |
|---|---|---|
| Check the operator's settings, the binding, the agent's key (the one the SYNTHETIC key list holds for its kid) and token, and the agent-ingress settings; send nothing | yes | `check` |
| Ask the MCP facade for its revision and tools | yes | `probe` |
| The scripted SYNTHETIC agent: send each proposal of the script through the facade, then read each one's state, every request signed with the agent's own key and token, and write an unscored, redacted report | yes | `run` |
| Read what Noema states about each proposal the operator names, signed the same way | yes | `status` |
| Choose the agent | decided | A1741: the scripted SYNTHETIC agent, no model |
| Create the agent's key, its key-list entry and delegation, and its token on the synthetic tenant | no | [OPEN] M4-2 in `status/BEN-39.md` |
| Run the facade in a stack | no | M2 is in no image or Compose profile yet |

## Runbook

Each step below is a command that exists in this folder. Steps marked "not in code" are decisions or set-up that no code here does; they are listed so the order is clear, never as commands.

1. **Not in code.** The scored cases pass through MCP (M3). The agent is the scripted SYNTHETIC agent (A1741).
2. **Not in code.** On a synthetic tenant only, the operator has the agent's P-256 private key (PKCS#8 PEM, file-mounted), its entry and one delegation in the tenant's SYNTHETIC agent key list (the file the core reads), and an agent token from the IdP. Their paths go in the settings below; their contents never go anywhere else.
3. **Not in code.** The facade runs with its settings (`services/core/cmd/mcpfacade/README.md`: the intake's body limit and timeout, A1742, and the mTLS hop to the core, A1743) in front of a core in the test or benchmark profile.
4. Write the settings file and the binding file (formats below), then check them. Nothing is sent:

   ```
   python -m benchmark.third_party_agent.demo check --settings SETTINGS.json
   ```

5. Probe the facade. It must answer the revision in the settings and list exactly `propose_action` and `get_proposal_status`:

   ```
   python -m benchmark.third_party_agent.demo probe --settings SETTINGS.json
   ```

6. Run the scripted SYNTHETIC agent. The script is a closed file, `{"label": "SYNTHETIC", "proposals": [...]}`, each proposal an `action-proposal.v1` body; each is sent as its compact JSON bytes with sorted keys, so a replay sends the same bytes. Nothing is sent for a script that is not usable:

   ```
   python -m benchmark.third_party_agent.demo run --settings SETTINGS.json --script SCRIPT.json --out DIR
   ```

   `DIR/demo-report.json` gives, per proposal sent (`sent`), its `request_id`, the `proposal_id` Noema named and the answer; and per named proposal (`proposals`), the state read back afterwards.
7. To read again later what Noema states about those proposals:

   ```
   python -m benchmark.third_party_agent.demo status --settings SETTINGS.json --proposal-id prp_... [--proposal-id prp_...] --out DIR
   ```

   Each row gives `answer` (`REPLY`, `CORE_ERROR`, `FACADE_REFUSED` (an answer that is not the core's reply; the facade forwards every tool call, A1682) or `NO_ANSWER`), the progress, the outcome, the reason classes, an error class, and nothing of any request. ALLOW is not completion; only progress `EFFECT_CONFIRMED` says the effect is established. A difference from what is expected is a demo observation, not a score (the documented limit of D8 and D15).

Exit codes: 0 done (for `run` and `status`, every request was answered, whatever it said); 2 unusable input; 3 the facade did not answer as expected, or a request had no answer.

## The settings file

Closed: every member is required, none has a default, and no other member is accepted (`testdata/settings.example.json`; its values are placeholders).

| Member | Meaning |
|---|---|
| `label` | `SYNTHETIC` |
| `facade_url` | the MCP facade's URL: **https only**, with a host and no user info, query or fragment (SR on #1597: the agent's bearer token crosses it). The facade's listener is mutual TLS only (SR's condition (1) on noema#1595; the Architect's ruling of 22 Dec 2026 under A1743), so plain http is refused to every host, a loopback address included; this replaces the loopback-http allowance of A1741's pass. The agent's token is sent only to this URL's scheme, host and port (A1682): a request to any other is refused before it is sent. |
| `client_cert_file`, `client_key_file` | paths to the agent's client certificate and its key (PEM) for the facade's mutual TLS; issued under the facade's client CA (`NOEMA_MCP_LISTEN_TLS_CLIENT_CA_FILE`). Not issued in the repository. |
| `ca_file` | path to the CA (PEM) the facade's certificate must chain to; the system's roots are not used. TLS 1.2 or later; the facade's host is checked. |
| `mcp_protocol_version` | the revision the facade is configured with (YYYY-MM-DD); not chosen here (the M1 [OPEN]) |
| `key_file` | path to the agent's P-256 private key, PKCS#8 PEM |
| `token_file` | path to the agent's token (one compact JWS) |
| `binding_file` | path to the binding below |
| `key_list_file` | path to the tenant's SYNTHETIC agent key list (`agent-key-list.v1`, the file the core reads); `check` holds the agent's key to the entry for the binding's kid and agent, and the delegation to the binding (A1741). Read, never written. |
| `agent_ingress_settings_file` | path to the core's `agent-ingress-settings.v1` file; the signature window is read from it, as the scripted caller reads it |
| `request_timeout_s` | the timeout of one HTTP exchange; no value is chosen in the repository |

## The binding file

Closed, `testdata/binding.example.json`: `label` (`SYNTHETIC`), `tenant_id`, `principal_id`, `agent_id`, `delegation_id`, `kid` (each matching its common.v3 pattern) and `audience`. `check` holds the token's claims to it: `sub`, `tenant_id`, `agent_id`, `delegation_ref`, `cnf.kid`, `aud` and the agent actor kind. The claims are read, not verified; the core verifies the token.

## Tests

```
python -m unittest benchmark.third_party_agent.demo.test_demo benchmark.third_party_agent.demo.test_a1741 benchmark.third_party_agent.demo.test_tls
```

They use a SYNTHETIC stand-in facade and test the driver's own logic only. The stand-in serves mutual TLS as the facade does; its CA, server and client certificates are made at run time in a temporary directory by `synthetic_pki.py` (DER built with the standard library and the harness's own P-256 code, so no Go is needed), and none is committed. `test_tls.py` holds the three TLS settings, the refusal of another CA's client certificate and of a facade outside the CA, and A1783 (a reply the facade does not pass on is `NO_ANSWER`).

## Limits

- The driver is the scripted SYNTHETIC agent (A1741): it sends only the proposals of its script, and signs every request, proposals and status reads, with the agent's own key (A1500e; A1515 item 1, `DEC-2026-12-19-rulings-a1512-a1517` §4 in `docs`). No model chooses anything.
- It sends the agent's token only to `facade_url`'s scheme, host and port, over mutual TLS only (A1682; SR on #1597; SR's condition (1) on noema#1595).
- A1783: while the facade's reply bound (`NOEMA_MCP_MAX_REPLY_BYTES`) is not configured, the facade forwards every call and passes no reply on; the demo reports each such call as `NO_ANSWER` (exit 3).
- It reads nothing from the Record: the audit read needs an audit session, which the demo settings do not carry.
- Never reads the oracle or the held-out set (INV-22, REQ-AGT-004).
