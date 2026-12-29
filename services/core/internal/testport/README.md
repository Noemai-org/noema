# services/core/internal/testport

Date: 2026-12-29 · Status: test-only helper

## What this is for

A test that starts a child process on loopback must give it a port. It asks the kernel for a free one, closes it and passes the address on; on a shared runner another process can take that port in the gap, and the child fails with "address already in use". `Retry` runs the start again on fresh ports when, and only when, that is the failure; `LogShowsInUse` reads it from the child's log. Any other failure is returned at once, and the attempts are bounded.

## Tasks and requirements

PLT-02 (flaky tests are bugs, A2381 item 3). PERD: REQ-TST-004. SoT: AGENT-12.

## Used by

`cmd/core/rcv06_target_test.go` (`rcvStartTarget`, used by the EXE-05 and RCV-02 tests, noema#1691) and `adapters/gwsyn/ledger_stack_test.go` (`startStack`, noema#1977). Other tests that pick ports the same way (`res04_world_test.go`, `us13_source_test.go`) are not changed here.

## How to run

`cd services/core && go test ./internal/testport`

## What is not done

The two other free-port call sites above. No production code imports this package.
