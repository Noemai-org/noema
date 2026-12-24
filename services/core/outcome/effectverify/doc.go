// Package effectverify turns what a connector's find_effect read returns into a verdict (OUT-06, slice 1; REQ-VER-006, REQ-VER-008; INV-04, INV-19, INV-37, INV-38).
//
// The decision is a pure function of a find_effect answer, the error of the read, the clock and the settle and watch times. It takes no receipt, no acknowledgement and no write response: a write that
// said APPLIED proves nothing (fault lying_ack), and the read it depends on is made under the read credential, never the write credential. It reuses the verifier's verdicts and reasons; it adds none.
// It imports nothing that can write: no execution, trust, adapter or database package.
package effectverify
