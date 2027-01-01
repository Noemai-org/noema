# scripted/testdata (BEN-39 P10)

Written 20 Dec 2026. SYNTHETIC.

## go_scope_vector.json

The shared test vector that holds `wire.py` to the core's proposal signature (`services/core/edge/proposalsig`) and tagged hash (`platform/crypto.Hash`).

**How it was produced.** A scratch Go program, never committed, was copied into `services/core/cmd/ben39vec/`, run once with `go run ./cmd/ben39vec gen`, and removed. For each of two requests (a proposal with a body, and a status read with an empty body), it:

- builds a `proposalsig.Scope`;
- takes the message from `proposalsig.Message`, and the two hashes from `crypto.Hash`;
- signs the message with a fixed SYNTHETIC P-256 scalar (`ecdsa.Sign`, then `session.LowS`);
- verifies the signature with `proposalsig.Checker` and parses the header with `proposalsig.ParseHeader`, before writing anything.

The program's source is not in the repository. The steps above, with the values in the vector, are enough to write it again.

**What the vector holds.**
- The public key only: no private key and no token is committed, so the secret scan has nothing to flag. The `bearer_utf8` member is an opaque SYNTHETIC string, because the scope hashes the bearer's bytes whatever they are.
- Per request: every scope member, the body bytes, both hashes, the signed message in hex, the Go signature and the header.

**What `test_crypto.py` checks against it.**
- Python's message is byte-equal to Go's.
- Python's hashes equal Go's.
- Go's signature verifies under Python's verifier.
- Python's header, given Go's signature, is Go's header.

**Checked outside CI, once.** The same scratch program's `check` mode verified a Python-made agent token with `session.AgentVerifier`, and a Python-made signature with `proposalsig.Checker`. Both were accepted, and the signature was refused on another path. CI cannot repeat this without the Go toolchain in the benchmark job, so it is recorded in `status/BEN-39.md` and not claimed as a test.

## binding.example.json

The shape of an operator's binding, with SYNTHETIC placeholder ids, targets and paths. It is not a runnable binding:

- its capability ids are in no pack;
- its paths are placeholders;
- its numbers are only the harness's own loop and poll bounds, never product settings.

`--check-only` and the tests read it.
