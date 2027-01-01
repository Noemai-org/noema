# personpage/pages

Date: 2027-01-01 · Status: built, tests written first (red commit `8a022ce95`)

## What this is for
The person's own pages of the connect flow and of My agents, under the person origin (PGE-02; REQ-PGE-003, REQ-PGE-004, REQ-SEC-003; INV-12, INV-25; design v3.4 sections 8.3A to 8.3D and 8.6). HTML over the rules of `personpage/connect` and `personpage/connection`; it decides nothing itself.

## Routes
| Route | What |
|---|---|
| `GET /connect/start?request=` | agent-first entry; `?invitation=` makes it the link of an invitation (open or bound); `GET /connect/portal` is the enterprise's own app or portal. No session: redirect to the enterprise's own sign-in, carrying only `request`, `invitation` and `enterprise`. |
| `GET /connect/invitation/{handle}` | names the enterprise and continues to sign-in. Never uses the invitation. An unknown, used, revoked or expired one is the same page. |
| `POST /connect/consent` | the yes or the decline. Same origin, the session of the consent, one use, a choice inside the offer, a stronger sign-in for a sensitive choice. |
| `GET /connect/device` | exists only when the tenant's Device Sign-In switch is on. |
| `GET /me/agents`, `POST /me/agents/act` | My agents (pause, always ask) and, for an operator session only, the organisation's list. |

## Ports (all the caller's)
`Session` (from the authenticated sign-in only), `SignIn`, `StrongSignIn`, `Agents.Resolve` (the agent the protocol layer verified), `Directory`, `Pending` (one-use consent store), `Changes`, `Device`, the connect `Flow`. `Config.Brand` and `Config.Origin` have no default; the handler refuses to start without them.

## Tests and mutants
`go test ./personpage/pages` (13 tests: E52 at the route, E53 (three entries, GET never uses an invitation), E54 and E57 (another browser, person or origin), E55, E56, E8 and E26 (controls), the headers, the brand). Hand mutants caught: origin unchecked, consent adopted by anyone, sensitive without the stronger sign-in, decline connects, framing, missing frame policy, operator list for everyone, Device on by default, entry kind, any action, a preselected box, no Decline. Two survivors are equivalent: a choice outside the offer is also refused by `connection.Connect`.

## Not here
The stores behind the ports, the person-origin server and its sign-in, the production stylesheet tokens and the Playwright journey. The Record event written by the flow is `CONNECTION_CHANGED` (record-event.v4 minor 4.20, [noema#2127](https://github.com/Noemai-org/noema/pull/2127)).
