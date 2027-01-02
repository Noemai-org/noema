# services/core/accounts/httpapi

Date: 2027-01-01 · Status: built, draft (ACC-01 slice 4)

What it does: the accounts service's JSON routes under `/accounts/v1/`: `POST sign-in`, `GET session`, `POST sign-out`, `POST fresh-sign-in`, `POST recovery/request`, `POST recovery/complete`, `POST invitations`, `POST invitations/accept`. One handler serves one origin (console, developer or website) and passes that origin to the service, so a session works on its own origin only (E18).

Cookies: `__Host-decurrent_session` (HttpOnly, Secure, SameSite Strict, Path `/`, no Domain) and `__Host-decurrent_csrf` (readable by the page, same other flags). State-changing routes with a session need the header `X-Decurrent-CSRF` equal to the CSRF cookie. Every state-changing route checks the `Origin` header against `AllowedOrigins` and needs a JSON body; bodies are bounded, unknown fields refused.

Every limit is a `Config` field with no default: `AllowedOrigins`, `MaxBodyBytes`, both limiters (`FixedWindow` is one in-memory implementation; its window, maximum and key bound are Founder values). Needs Founder: the values, and a shared limiter if the service runs as more than one copy.

REQs: REQ-ACC-001, REQ-ACC-002, REQ-WEB-002. Tests: `cd services/core && go test -race ./accounts/httpapi/`.

Not wired: no `main` mounts this handler yet (the core's composition is a separate, small commit once the Founder approves the production wiring of the password hasher, OD-P-363).
