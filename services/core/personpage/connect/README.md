# connect: the rules of the connect flow

**Task:** PGE-02 (REQ-PGE-003; design v3.4 sections 8.3A and 8.3C). **Tests:** E52, E53, E55, E56, E57 and the 8.3C matrix. **Run:** `cd services/core && go test ./personpage/connect`.

Pure rules on top of `personpage/connection`. The enterprise's authority facts, the key registry, the invitation store, the agent vetting, the ceiling, the tenant's Device Sign-In switch and the one atomic `Commit` are ports. The mismatch alert count and the consent freshness window are `Config` fields with no default (AGENT-16); zero refuses. No protocol library, no Trust, Execution or Outcome import, no password, no person session.

- **Begin** checks and writes nothing except a failure or an alert. **Complete** re-checks everything and only then runs the one atomic commit (Record event, invitation use, key binding, connection). A failed append leaves nothing connected and the invitation unused.
- **Login to record:** exactly one eligible record from the sign-in subject, or refuse. No member names a record; the agent's own user ID is never read.
- **Invitations:** found by digest only; `Peek` never changes state; unknown, expired, revoked and used give one identical refusal; a bound one opened by another person is refused and alerts at the configured repeat count; revoking a used one changes nothing.
- **Consent:** bound to agent key, deployment, person, enterprise, scopes and policy version; any change or age beyond the window voids it.
- **Failures** end as `CONNECTION_FAILED` with a fixed `Reason` and `after: not_connected`.

Mutants run (15): several records, key bound elsewhere, other person on a bound invitation, no alert, old consent, binding not compared, Device Sign-In always on, no vetting, Peek ignoring expiry, used invitation revocable, recheck without subject, missing pre-approval screen, failure says connected. All caught. Not done: the store, routes, Mode 2, the screens.
