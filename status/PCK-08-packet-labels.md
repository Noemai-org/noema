# Session 2026-12-06 04:00 WAT · PCK-08 (A919: plain-language labels of the approval packet's fields)

## Session summary
- What changed (PR links): noema#1293. New pack data `packs/fintech/labels/packet_labels.json` (SYNTHETIC, `en-NG`), schema `packs/schemas/packet_labels.v1.json`, packcheck check `packet_labels` (`check_packet_labels`), `packs/README.md` section, tests `tools/packcheck/test_packet_labels.py` (23).
- Why: A919: the approver's packet shows no code; every packet field (capability, reason, slot status, connector tier, risk signal, actor kind, next step) has a label from the pack, and packcheck refuses a field without one.
- Risks, and how they are contained: no consumer reads the file yet, so nothing changes at run time. The file is not pinned by the manifest and the loader has no kind for it (the templates and lexicons are the precedent), so a later pull request adds the kind and the loader when a consumer exists. A pack with a limits folder and no labels file now fails packcheck (by design).
- Tests added (REQ-TRU-015, REQ-UI-001, INV-14, AGENT-13): `tools/packcheck/test_packet_labels.py`.
- Regression cases added: the above (red head `5bba193c` failed where intended).
- Debt entries: none.
- Conflicts raised: none.

## Points for the Architect (AGENT-02 smallest defaults, none decided here)
- Location: a new unpinned pack file, not a manifest kind. Default: unpinned until a consumer exists. Invalidated by: a ruling that labels are pinned like limits.
- The pack's risk-signal vocabulary has no other declaration, so the file's `risk_signal` family declares it (new_beneficiary, unusual_amount, repeat_request, recent_contact_change; names and wording are mine, to be confirmed).
- Label wording is a default (plain, under eighty characters, no punctuation codes).
- Derivation-part labels are runtime strings and are not covered.

## Pre-work for the next agent
- Exact next step: when the approval-packet view (FE) consumes labels, add the manifest kind `packet_labels`, the Go loader and the pin.
- Open questions (Architect): the points above.
- Files to read first: `packs/schemas/packet_labels.v1.json`, `tools/packcheck/checks.py` (`check_packet_labels`).
- Do not touch: `packs/fintech/limits/*`.

# Session 2026-12-06 06:00 WAT · PCK-08 (A947)

## Session summary
- What changed (PR links): noema#1293. A947: the labels schema says the maximum label is the approval packet view's (80; next-step texts 300) and a test pins both numbers (and compares them with `approval-packet-view.v1` once that schema is on the branch); the risk-signal names and wording are marked INTERIM in the schema and in `packs/README.md` (the wording is not changed); tests `TheLengthsAreTheViews` and `TheRiskSignalWordingIsInterim`. Red head `00d98e65` failed where intended.
- Codex's P2 on this pull request (a next-step text that reads as a code passed packcheck) was real: `check_packet_labels` now holds `next_step.on_approve` and `on_decline` to the same plain-language rule; red test `test_a_next_step_text_that_reads_as_a_code_fails` first (red head `0962e3bc`). The message names the member, never the text.
- Manifest kind `packet_labels` with a pinned hash: NOT in this pull request, on purpose. The core's pack loader (`services/core/platform/packload/packload.go`) refuses an unknown manifest kind, so pinning the file means a change to existing non-test code of a package `go list -deps ./services/core/cmd/core` lists, which waits for G1 (A915, A938). It is a separate stacked pull request (A936) so this one is not held.
- Why: the order of 6 Dec 2026 item 5 (A947).
- Risks, and how they are contained: data and tests only; no consumer.
- Tests added (REQ-TRU-015, REQ-UI-001, INV-14, AGENT-13): `tools/packcheck/test_packet_labels.py` (four).
- Regression cases added: the above. Debt entries: none. Conflicts raised: none (the A942 to A977 record is not in docs main yet; this follows the order as relayed).

## Pre-work for the next agent
- Exact next step: the stacked manifest-kind pull request (schema enum, `MANIFEST_KINDS`, loader, pin); then FE consumes the labels.
- Open questions (Architect): is the loader change held for G1 (A915 says yes)? The risk-signal wording stays interim.
- Files to read first: `packs/schemas/packet_labels.v1.json`, `tools/packcheck/test_packet_labels.py`.
- Do not touch: `packs/fintech/limits/*`.

# Session 2026-12-06 06:30 WAT · PCK-08 (A947, the manifest kind)

## Session summary
- What changed (PR links): the stacked pull request on noema#1293 (base `feat/PCK-08-packet-labels`). The manifest kind `packet_labels`: the manifest schema (`packs/schemas/manifest.v1.json`: the enum, at most one, never required, no version gate), `tools/packcheck/checks.py` (`MANIFEST_KINDS`, `OPTIONAL_KINDS`: a second file beside the listed one is refused), the core loader (`services/core/platform/packload/packload.go`: the kind is allowed, at most one, nothing returned), the fin manifest (the file pinned with its SHA-256), tests in `packs/tests/test_manifest_schema.py`, `tools/packcheck/test_manifest.py` and `services/core/platform/packload/packload_labels_test.go`.
- Why: the order of 6 Dec 2026 item 5 (A947). It is its own pull request because it modifies existing non-test code of a package `go list -deps ./services/core/cmd/core` lists (`packload.go`): it WAITS FOR G1 (A915, A938) and #1293 does not.
- Risks, and how they are contained: a manifest that lists the kind is accepted by the core; one that does not still loads. No label is read by core code. The manifest `version` is not bumped (additive, as `priority_routing` was).
- Tests added (REQ-TRU-015, REQ-OPS-003, INV-14, INV-21): the files above. Red head failed where intended in `packs/tests`, `packcheck` and the Go loader.
- Regression cases added: the above. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: merge #1293, then this one after G1; FE reads the labels from the pack.
- Open questions (Architect): none new.
- Files to read first: `services/core/platform/packload/packload.go`, `packs/schemas/manifest.v1.json`.
- Do not touch: `packs/fintech/limits/*`.
