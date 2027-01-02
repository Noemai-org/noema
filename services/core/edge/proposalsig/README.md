# edge/proposalsig

The proposal signature of a Mode 2 agent request (BEN-39 P2).

- **REQs:** REQ-SEC-001, REQ-SEC-003, REQ-API-001.
- **Rulings:** A1490 (D1, D3 steps 3, 6 and 7, D15) and A1518.

## What it does
- **The header** is `Noema-Agent-Signature` (a proposal of P2). Its value is:

  ```
  kid=<agk_…>, created=<unix s>, expires=<unix s>, nonce=<16 to 64 base64url characters>, sig=<86 base64url characters>
  ```

  - The parameters come in this order, each exactly once.
  - There is no quoting and no other parameter.
  - Exactly one header is accepted.
- **The signed message** is `noema/agent-proposal/v1`, a 0x00 byte, then the RFC 8785 form of this scope:
  `{aud, body_sha256, created, expires, kid, method, nonce, path, tenant_id, token_sha256}`.
  - `body_sha256` is the hash of the exact body bytes. For a read, it is the hash of the empty body.
  - `token_sha256` is the hash of the exact bearer token, so a stolen token alone signs nothing, and a signature cannot be paired with another token.
- **The signature** is ES256: r‖s, 64 bytes, low-S only (A2138 (4): this stays strict; only the identity provider's tokens may carry either form).
- **Freshness (A1518)**, on the injected clock:
  - `expires` is after `created`;
  - `expires − created` is at most the window;
  - `created` is at most now plus the skew;
  - now is at most `expires` plus the skew.
- **The acceptance span** of one signature is the window plus two skews. A replay retention must be longer (A1518 (c)), and a test checks the span second by second.
- **Every refusal is `ErrInvalid`.**
- **The caller orders the checks.** The key comes from the tenant's VALID list (edge/agentkeys) before the signature is verified, and the token, the key list and the route are composed in BEN-39 P6.

## The RFC 9421 profile (ING-01; design v4.3 §5.3; A2068, A2213, A2214, A2215)

`Verifier` checks an agent request signed under [RFC 9421](https://www.rfc-editor.org/rfc/rfc9421.html) with Noema's profile. RFC 9421 signs only what
the signer names, so the profile is the security. It replaces the header above when the door's composition moves to it (BEN-39 P6, in release 2); until
then both exist, and no route calls `Verifier`.

| Item | Rule |
|---|---|
| Covered | `@method`, `@target-uri`, `content-digest`, `content-type`, `authorization`, and `noema-attestation-pass` exactly when the `Noema-Attestation-Pass` header is present (A2213). A closed list, each once, in the signer's order, with no component parameters |
| Parameters | `keyid`, `created`, `expires`, `nonce`, `tag`: each once, nothing else. `tag` is exactly `noema-agent-v1` (A2215). `nonce` is 22 to 128 base64url characters (A2248). There is no `alg` |
| Algorithm | `ecdsa-p256-sha256` (RFC 9421 §3.3.4), from the registered key, never the request. r‖s, 64 bytes, low-S only (as edge/session) |
| Token link | `keyid` must be the key the token is tied to; the caller passes that key |
| Body | A POST with a non-empty `application/json` body. `Content-Digest` (RFC 9530) is one `sha-256` member, recomputed over the exact bytes received |
| Repeated headers | Two copies of a covered header, of `Signature` or of `Signature-Input` are refused |
| Address (A2214) | `@target-uri` is the configured public address plus the request's path and query. A scheme or host the request names must be the configured one |
| Extra signatures | Members with another tag are ignored. Exactly one member carries the profile tag |
| Replay | After the signature and freshness check out, the (key, nonce) pair is claimed in the `NonceMemory` until `expires` plus the skew. A second claim is refused; a memory that cannot answer is `ErrUnavailable`, never an acceptance |
| Freshness | A1518's four rules, as above |

- **Settings, all required, none with a default (A2101, A2214):** the public address (one origin, such as `https://noema.example`, written one way: lowercase, no path, no port when it is the scheme's own), the freshness window, the skew, the clock and the nonce memory.
- **Refusals:** every refusal is `ErrInvalid`, with no detail of which check failed, so the door answers one refusal code for all of them (RFC 9421 §8.3; RFC 9457 §5).
- **Structured fields:** `sf.go` parses RFC 8941 strictly (RFC 9421 §7.5.3), and refuses a key repeated in a Dictionary or in Parameters, where RFC 8941 keeps the last one.

## How to test
```bash
cd services/core && go test ./edge/proposalsig/
```
