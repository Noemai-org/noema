# evidence/handoffsim

Test support for the composition of a handoff's delivery (EXE-18; A1877, A1900). `cmd/core` may import no adapter and names no kind of connector, so its tests ask this package for one destination of every kind this build has. It builds and runs `synthetic/mock_channel` on loopback, with synthetic secrets in the test's own temporary directory.

Only `_test.go` files import it. It imports no adapter: `execution/handoffsource` lists the kinds. It stands under `evidence/` because its read of the target's own log is evidence, not a decision.

Everything proved with it is "tested against a simulator". SYNTHETIC.
