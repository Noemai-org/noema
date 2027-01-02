# ING-17: one send is one request on the wire, for every connector (noema#1855)

Date: 2026-12-26 · Owner: BO2 · Status: draft PR. This file records the work; it defines no requirement.

## Audit against `main` (AGENTS §3a)

| done_when item (ING-17, the one-send part) | What `main` has | What this PR adds |
|---|---|---|
| At most one send on the wire for every connector (A2081, design v4.3 §11.3) | The case client's writes reuse no connection for an `*http.Transport` (`noReuse`). | Native, Fineract and the case client: no write request is replayable (`GetBody = nil`). |
| The same for a write with an empty body (A2282, SR condition 2) | Nothing. Go's transport treats a request with no body as replayable whatever its `GetBody`. | Native and Fineract writes also go through a transport that keeps no connection, as the case client's already do. Through a caller's RoundTripper that the connector cannot make single-use, an empty-body write is refused before it is sent. |

**Overlap (AGENTS §3b):** #1828 edits `fineract/http.go` and `native.go`. Whichever merges second keeps `GetBody = nil` and the write client. Not stacked: neither PR depends on the other.

# Session 2026-12-26 · ING-17

## Session summary
- **What changed:** the red `b92138eb1`, then the green: the dispatch transport fix of A2282.
- **Why:** SR's condition 2. An empty-body write carrying an Idempotency-Key was sent twice to the target when a reused connection was lost.
- **Risks, and how they are contained:**
  - Writes no longer reuse connections, so each write opens a new TCP (and TLS) connection. This is the cost of one request per send.
  - Reads are unchanged.
  - Through a wrapped RoundTripper, only an empty-body write is refused, and none exists in the product today.
- **Tests added:** `TestA2282AnEmptyBodyWriteIsOneRequestOnTheWire` in `native`, `fineract` and `synthetic_tushe` (ING-01, A2081, A2282, INV-07, AGENT-08). The count is the target's own log.
- **Tests changed:** `TestING01A2081AWriteLostOnAReusedConnectionReachesTheTargetOnce` (native) and `TestING01A2081EveryWriteLostOnAReusedConnectionReachesTheTargetOnce` (Fineract).
  - Their set-up check now pins the new behaviour. Through a caller's `*http.Transport`, the write must not reuse the warmed connection. Through a wrapper, it must, and the count check is unchanged.
  - No assertion was dropped.
- **Regression cases added:** the three tests above.
- **Debt entries:** none.
- **Conflicts raised:** none.

## Adversarial QA
- **Red seen failing locally:**
  - Fineract, with both a caller's transport and a wrapped one: 2 requests.
  - Native and the case client, with a wrapped transport: 2 requests.
  - The revised tests, which warm the writes' own pool with an answered write, fail the same way on the old code.
- **Hand mutants, each caught:**
  - the native write on the read client;
  - the native refusal removed;
  - the native refusal applied to every empty write;
  - the Fineract write on the read client;
  - the Fineract refusal removed;
  - Fineract's write transport keeping its connections;
  - the case client's refusal removed;
  - the case client's default write transport keeping its connections.
- **One equivalent mutant: native's write transport keeping its connections.** Native sets no key header itself, so its POST is not replayable over HTTP/1.1 whatever the pool does. Single use is defence in depth there.
- **Boundaries:**
  - lost after the body, after the headers, and inside the answer (the existing tests);
  - an empty body;
  - a write after an answered write, which is the writes' own pool;
  - the default, caller and wrapped transports.
- **Try to break it:**
  - a caller's tracing or gateway wrapper adds the key header. Covered: non-empty writes are not replayable, and empty ones are refused before sending.
  - HTTP/2 GOAWAY or REFUSED_STREAM. Covered for the connector's own transports: with keep-alives off, Go makes each HTTP/2 connection single-use.
- **Not run locally:** `outcome_e2e`'s restore tests need `pg_dump` 17, which this machine lacks. They don't involve these paths.

## Pre-work for the next agent
- **Exact next step:** SR reads the green. This is a non-test logic change in adapters, which are on the dispatch path.
- **Open questions:** none.
- **Files to read first:** `adapters/native/native.go` (`call`, `noReuse`), `adapters/fineract/http.go`, `adapters/synthetic_tushe/case_client.go` (`send`).
- **Do not touch:** the `GetBody = nil` lines.

# Session 2026-12-27 · ING-17 · one send over HTTP/2 (A2320, SR2 on #1855)

## Session summary
- What changed: the writes' transports of the Fineract, native and Tushe case connectors speak HTTP/1.1 only (`onlyHTTP1`: `ForceAttemptHTTP2` off, an empty non-nil `TLSNextProto`, `h2` removed from a cloned `TLSClientConfig.NextProtos`), as well as keeping no connection. A shared test target `adapters/internal/wiretest` (tests only) answers every HTTP/2 stream RST_STREAM REFUSED_STREAM and hangs up on HTTP/1.1, and counts at its own end.
- Why: Go's HTTP/2 transport resends a request with no body on REFUSED_STREAM whatever `DisableKeepAlives` says; SR2 saw the HEADERS frame three times. `noReuse` alone did not close A2282 over TLS.
- Red: `ebc42d9e1`. `TestA2320AWriteIsOneRequestOverHTTP2TooWhateverItsBody/an_empty_body` fails in all three connector packages (`one write reached the target N times (N over HTTP/2)`; a thousand or more in five seconds, where SR2's scratch run saw three). The write with a body is the control and was one request already. Red not observed in CI: queue (A770); run locally.
- Tests added: the same test in `fineract`, `native` and `synthetic_tushe` (INV-07, AGENT-08, A2081, A2282).
- Hand mutants, each caught: `onlyHTTP1` not applied in the Fineract connector, in the native connector, in the Tushe case client.
- Not done, said so: a connector given a caller's RoundTripper that is not an `*http.Transport` is the caller's (native refuses an empty-body write there; the others use it as it is). Redirects and an intermediary that resends are not tested. The DB-backed packages (`outcome_e2e`, `execution/ledger`) were not run here: the local database was down; CI runs them.

## Pre-work for the next agent
- Exact next step: SR re-reads the connector code under `adapters/` at the green head.
- Do not touch: `GetBody = nil` lines; #1828 edits `fineract/http.go` and `native.go` and must keep them and `onlyHTTP1`.

# Session 2026-12-27 · ING-17 · wire tests for a redirect and a resending intermediary (Founder wave, BO2 part 0 item 6)
- What changed: two targets for the one-send tests in `adapters/internal/wiretest` (`Redirecting`: a 307 to a second target; `Resender`: an intermediary that sends each request to the target twice, unchanged) and, in the Fineract, native and Tushe case connectors, `TestA2320AWriteIsNeverFollowedThroughARedirect` and `TestA2320AnIntermediarysSecondCopyOfAWriteIsTheSameWrite`.
- Redirect: an empty-body write answered 307 reaches the first target once and the redirect's target never (Go follows a redirect of a body-less request on its own, so the empty body is the case that matters). Hand mutant, caught in all three connectors: `CheckRedirect` returning nil (the second target then sees the write).
- Intermediary: Noema cannot stop an intermediary resending. What it controls is that both copies are the same write: the test shows the target receives two arrivals with the same Idempotency-Key and body, so a target with the repeat-key fence (design v4.3 §11.2) does it once. A connector with no such fence is a person's decision (§11.2 item 3), not an automatic retry.
- No defect was found, so there is no red: these pin a guarantee that held. Not done: a resender in front of a TLS or HTTP/2 target.

## Merge of main (EXE-16, noema#1942), 28 Dec 2026 (BO2, A2199 standing authority)
- Main deleted `adapters/synthetic_tushe/case_client.go` (EXE-16: the case system leaves the core). This PR's change to that client (HTTP/1.1-only write transport, `singleUse`, `errNotSendableOnce`) has nothing left to apply to, so the deletion is accepted and the four test files that tested only that client are removed with it: `empty_send_test.go`, `h2_send_test.go`, `resend_test.go`, `wire_redirect_resend_test.go` (each held one to two tests, all on `CaseClient`; none touches another client).
- What stays, and is still tested: the native adapter's one-send change (`adapters/native/native.go`) with `empty_send_internal_test.go`, `h2_send_internal_test.go`, `resend_test.go` and `wire_redirect_resend_internal_test.go`, and the shared `wiretest/redirect_resend.go`. The native tests pass under `-race`; `go vet ./...` is clean.
- Net effect on the A2320 rule ("one send is one request, over HTTP/2 too"): it now binds the one remaining connector that sends a write, the native adapter.
