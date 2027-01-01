# agentauth: the authorization rules of the connect flow

**Task:** PGE-02 (REQ-PGE-003; design v3.4 sections 8.3B and 8.3C). **Tests:** E50, E51, E54, E57 (in `agentauth_test.go`). **Run:** `cd services/core && go test ./agentauth`.

Pure rules behind one Noema interface. No protocol library, no store, no Trust, Execution or Outcome import. Lifetimes are `Config` fields with no default; zero refuses (AGENT-16). The enterprise's approval of an agent (publisher, deployment, key validity and revocation, allow and block list) is the caller's `Vetting` port, run at the pushed request, so a blocked agent never reaches a sign-in page.

## Conformance spike against the Poppy 1.0 text (2027-01-01)

| Check | Result |
|---|---|
| Discovery file from the pack | `Discovery` builds `poppy.json` from approved operations only, sorted, HTTPS issuer, bare domain. It offers no extension, no browser sign-in scope and no `poppy:` scope (E51). |
| Client metadata document | `CheckClientMetadata`: `client_id` equals the fetched address; key set and every redirect address are HTTPS on that same host; no IP literal, no loopback, no private or `.local` name; `private_key_jwt`. The result is never `Trusted`. |
| Key rotation | `ClassifyKeyChange`: a rotation the old key signed and the caller verified is kept; any other change is unrecognised and breaks the connection (design 8.3C.4). |
| Direct Sign-In with PAR | `Push` requires a vetted agent, S256 challenge, a listed redirect address, a state, scopes and the key the token will be bound to (OD-P-412). |
| Replayed code, wrong agent | `Redeem` uses the code up on any attempt; wrong agent, key, redirect or verifier refuse with one answer; a replay fails; an expired code fails (E54, E57). |
| Signed session header against the token | `Agree` refuses a token with no key binding, another agent, or a key not in the header's chain (E50). |

**Findings (not silent changes):**

1. Poppy 1.0 makes DPoP something an agent may send; v3.4 requires a key-bound token. Built as required, recorded as OD-P-412 in [docs#502](https://github.com/Noemai-org/docs/pull/502).
2. Poppy 1.0 section 3.1 requires at least one of `agent`, `apis` or `web` in `poppy.json`. `Discovery` takes operations only, so its file lacks that member; the pack must supply the API address before a file can be published. Open: which member the pack supplies.
3. Not proved here, because they need a library behind the interface (OD-P-414 to OD-P-417): verifying a signed client assertion (ES256 and PS384), a real DPoP proof, and the signature of a session header. `Vetting`, key thumbprints and the header's key chain arrive as already-verified values.

## Hand mutants (2027-01-01)

Fifteen mutants run, each built (`go vet`) before `go test`. Caught: no burn on redeem, no key equality, no vetting at the pushed request, key binding optional, plain PKCE allowed, no client check at redeem, no verifier check, any agent opens a request, no key-chain check, redirect or key set on any host, a `poppy:` scope offered, a code that never expires, an IP literal allowed, a `.local` name allowed. Survived, and equivalent because a second guard refuses the same input: the verifier length check (the hash comparison also fails) and `localhost` (it has no dot, so the host check also fails).
