# personpage/origin

Date: 2027-01-02 · Status: built and tested; the command starts nothing until the deployment's ports are supplied

## What this is for

The composition of the person origin (PGE-02; REQ-PGE-003, REQ-SEC-003): the configuration file (no default for any field; an unknown, missing or zero field refuses to start) and `Compose`, which joins the authorization server's routes (`/.well-known/poppy.json`, `/par`, `/token`) and the person pages on one origin.

## What is done

- `Parse`: strict file, every Founder value a field (`origin`, `tenant`, `database_url_file`, `listen`, timeouts, lifetimes, counts, skew, policy version).
- `Compose`: refuses a missing port; an enterprise with no vetting port refuses every agent.
- `cmd/personorigin`: reads the file, refuses without it.

## What is not done

- The ports the deployment supplies: the enterprise's session and sign-in, its facts source, its ceilings, and the Record signer of the edge login (A2305). The command says so and starts nothing.
- A Mode 2 route: `server.Mode2.Admit` checks the enterprise's discovery file, both metadata documents and the token; no route is mounted, because the host must come from the agent's verified metadata inside the flow and never from a request (Poppy section 5 decides the flow).

## How to run its tests

```
cd services/core && go test ./personpage/origin ./cmd/personorigin
```
