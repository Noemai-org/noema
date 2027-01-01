# personpage/server

Date: 2027-01-01 · Status: built, tests written first (red `c4982d1ca`)

## What this is for
Composes the person origin (PGE-02; REQ-PGE-003, REQ-PGE-004, REQ-SEC-003; INV-12; design v3.4 8.3A to 8.3D): the pages, the connect rules, the store and the authorization server's browser leg for Mode 1. It holds no rule of its own.

## How it works
- The agent pushes its request (`agentauth.Server.Push`); the browser arrives with `client_id` and `request`; `Resolve` opens the request for the client that pushed it and offers only the approved operations it asked for, sorted by the operation's own change hint (none: look, reversible: change, otherwise sensitive).
- After the person's yes the store commits (Record first), and `finish` issues the one-time code and returns the agent's own redirect with `code`, `state` and `iss`. The page shows a link, never the code.
- My agents applies the person's controls by the rules of `personpage/connection`, at the version read.
- Identity comes only from the `Session` port, the enterprise's own sign-in. There is no sign-in, password or recovery screen here (A2305).

## Founder values with no default
`Config.CallTimeout`, the brand, the origin, the flow's counts and lifetimes, the consent lifetime and the policy version. `New` refuses to build without them.

## Not built
A `cmd` main (it needs those values), Mode 2 wiring, and the Trust side that would accept an agent token (held by A2305 until the signing identity is committed).

## Tests
`cd services/core && go test ./personpage/server` (needs Docker).
