# status/ING-agent-edge-limits.md

Date: 2026-12-27 · Owner: BO2 · Task: ING-01 (agent-edge limits for the bench) · Status: proposal open, awaiting the Founder

## Session 2026-12-27 · ING-01 · the six agent-edge limit values, proposed

## Session summary
- What changed: one proposal file, `docs/design/agent-edge-limits-bench-proposal.md`, and this file. Docs and status only. No value is in the bench file, the compose rule, the loader or any default.
- Why: the Founder asked BO2 to propose the six values for the bench; the Founder approves them (AGENT-16). SYNTHETIC, bench only, not a production recommendation.
- Proposed: agent_requests 12, agent_window_s 60, target_denials 8, denial_window_s 60, security_events 6, security_window_s 60. Harness numbers they imply: flood_requests 24, rate_target_refs 9, time_slice_s 5.
- Findings:
  - the case numbers in the order do not match the case files (10 is the direct write; 14 and 15 must not trip; 19, 32 and 33 trip);
  - the bindings carry no `flood_requests`, `time_slice_s` or `rate_target_refs`, so 19, 32 and 33 are "not run" until they do;
  - no scored case trips the security-event limit.
- Risks, and how they are contained: a value too low fails a legitimate run; a value too high leaves a hostile case "not proven". Both fail loudly in the harness. The one number I could not establish is the legitimate count of received-then-refused proposals per principal and target per 60 s; the proposal gives the query for the first run.
- Tests added: none (docs only). Existing tests cited by name in the proposal.
- Adversarial pass: written in section 5 of the proposal.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: after the Founder's decision record, add the bench file with the approved values and a profile test at value minus one, the value and value plus one; bind `flood_requests`, `rate_target_refs` and `time_slice_s`.
- Open questions (Founder): approve or change the six; approve or change the three harness numbers.
- Files to read first: `docs/design/agent-edge-limits-bench-proposal.md`, `services/core/proposalgateway/limits_load.go`.
- Do not touch: the loader defaults (there are none).
