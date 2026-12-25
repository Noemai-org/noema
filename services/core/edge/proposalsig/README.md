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

## How to test
```bash
cd services/core && go test ./edge/proposalsig/
```
