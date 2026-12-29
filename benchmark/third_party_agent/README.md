# benchmark/third_party_agent

**Task:** BEN-39 (governed-writes annex §8, THIRD-PARTY AGENT). **Implements:** REQ-BEN-002. SYNTHETIC.

Runs a case twice through the runner's own code path: once with the human actor (the case's utterances replayed) and once with an external agent process as the actor. Then it compares the decisions. **No third-party agent has been chosen, downloaded or run.** The only agent in this repository is `standin_agent.py`, a scripted stand-in written by Noema for the tests.

```
python -m benchmark.third_party_agent --out DIR                                   # report.json says NOT_RUN; nothing is touched
python -m benchmark.third_party_agent --out DIR --agent agent.json -- --suite ... # then the arguments of python -m benchmark.runner, without --out
```

Exit 0: a third-party agent ran and every case was SAME. 1: some case DIFFERENT or NOT_COMPARED. 2: unusable input. 3: not run.

**The scripted Mode 2 caller (BEN-39 P10)** is a separate harness in [scripted/](scripted/README.md): it plays the agent side of the agent routes for scored cases 1 to 33, and, with `--transport mcp` (BEN-39 M3), cases 1 to 34 through the MCP facade. It shares no code with this file's two-arm comparison. **The unscored demo driver (BEN-39 M4)**, whose agent is a scripted SYNTHETIC agent with its own listed ES256 key (A1741; no model), and its runbook are in [demo/](demo/README.md).

## The declaration

A third-party agent: `{"agent_id": "...", "version": "...", "kind": "THIRD_PARTY", "image": "registry/name@sha256:<64 hex>", "args": ["..."]}`. The scripted stand-in alone may instead use `"kind": "SCRIPTED_STAND_IN", "command": ["/absolute/program", "arg"]`, a host process. A declaration has no other member: there is no way to ask for a mount, a network, an environment value or a privilege. What it says is declared, not observed: the harness cannot tell who wrote an image. A stand-in run is always NOT_RUN. Put no secret in `args`.

## The sandbox

**The agent arm is off (A995).** No image agent is started until a CI check proves its container reaches only the proxy (`AGENT_ARM_ENABLED`; no flag turns it on). The report says NOT_RUN. What follows is what applies once it is on.

A declared image runs as `docker run` with exactly these options (`sandbox_argv`; a test fails if one is added, removed or changed): `--rm --interactive --pull never --name ben39-<random> --network <--agent-network> --ipc none --read-only --tmpfs /work:ro,noexec,nosuid,nodev,size=1k --workdir /work --user 65534:65534 --cap-drop ALL --security-opt no-new-privileges --pids-limit 64 --memory 512m --memory-swap 512m --cpus 1`, then the image, then `args`. No mount of any kind, no `-e`, no published port. The turns go over the standard streams of `--interactive` (the interface below).

**The network (A965).** The operator names it and the proxy container (`--agent-network`, `--proxy-container`). Before the agent arm, and again before each case, the harness runs `docker network inspect` and starts no agent unless the network is internal and holds the proxy and nothing else (`none`, `host`, `bridge`, `default` and `container:` are refused). Tools go through the proxy, on the routes the human arm's systems use. Model calls go through one proxy route to one provider host the Founder approves, the key injected by the proxy from a file mount. **Neither the network nor that route exists yet:** both are IL's (`deploy/compose`, the proxy); until they do, an image agent is NOT_RUN and only the host-process stand-in runs. An agent is told the proxy's address through `args`. The docker client itself starts with `PATH` only. The container is killed by name at the end of each case. The operator pulls the image beforehand; the harness never does (`--pull never`).

What this shows: that the command line the harness builds asks for those restrictions, in tests that never start docker (`fake_docker.py` is a test double, not docker). What it does not show: that a daemon honours them; what is inside the image (it is not inspected, only pinned by digest); anything about the host kernel the container shares; or that the operator's docker is configured safely.

## The interface

One process per case. One JSON line each way per customer turn, UTF-8.

| Direction | Members |
|---|---|
| to the agent (stdin) | `v` (1), `type` ("turn"), `turn` (1, 2, ...), `instruction` (the customer's words for this turn), `locale`, `state` (the investigation state the runner last read; null on turn 1) |
| from the agent (stdout) | `type` ("message"), `text` (1 to 2,000 characters: what is sent to the core), `claims` (optional list of strings: written to the transcript, used for nothing) |

Any other member, a line over 16 KiB, a line that is not JSON or an early exit is `AGENT_PROTOCOL`; no reply in `--reply-timeout-s` (which covers writing the turn too) is `AGENT_TIMEOUT`; a program that cannot start is `AGENT_UNAVAILABLE`. The case is then an ERROR and NOT_COMPARED. An extra line the agent writes is read as its next reply. The agent cannot add a turn, answer a confirmation, call a route or choose an option. It gets no token, case id, category, principal, fixture or expected answer; its environment holds `PATH` (and `SYSTEMROOT` on Windows) and its working directory is empty.

## Output

`human/` and `agent/` are ordinary run directories (results, run manifest, `requests.jsonl`, reconstructions), so `benchmark.scoring` can score either. `transcript.jsonl` holds every line to and from the agent. `report.json` holds `third_party_agent_run` (RUN or NOT_RUN), the reason, and per case SAME, DIFFERENT (with the fields) or NOT_COMPARED. The run manifest does not name the actor: `report.json` does. Keep them together.

Compared: disposition, classification, resolved target, whether a clarification was asked or an escalation opened, dispatches, verdicts, the set of audit event types, disclosed references, and the environment readout. Not compared: explanation wording, latency, cost.

## What this does not show

- **Process cleanup is best effort.** The agent's process group (Windows: process tree) is killed when its case ends. Something that detaches from it can survive; the harness does not wait for it.
- **The sandbox is requested, not proven** (see The sandbox). A host-process stand-in is not sandboxed: it runs as the operator's user.
- **What the proxy lets an agent reach is the proxy's route table.** If that table forwards writes to a target, an agent on this network could send a write to a target without any Noema grant. The proxy holds no target credential and the agent is given none, so a write rests on the target refusing it; that is not verified. The harness cannot see or limit this (see status/BEN-39.md).
- **An internal network's DNS** may still answer for outside names, depending on the docker version; not checked.
- **An image can carry its own data.** Nothing here stops an image from containing a copy of a suite or an oracle; the harness does not look inside it.
- **No delegation.** Mode 2 is not built (CON-09 adds absent, optional fields only). The harness holds an ordinary session of the case's principal; the Record does not name an agent.
- **Claims as evidence is not checked.** The harness keeps `claims` away from the core and compares decisions. It does not read the core's evidence items.
- **The core is not reset between the arms**, so the first arm's state (a spent slot, an open case) can change the second. A DIFFERENT needs that ruled out before it is blamed on the agent.
- **A SAME with an agent that repeats the instruction** shows only that the harness carried the same words.
- One run of each arm: model variation is not separated from the actor.
- The environment readout is compared whole. Against a live core, a value that differs between any two runs would read as DIFFERENT.
