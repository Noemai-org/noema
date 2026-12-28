// Package anchor: external anchoring of chain heads (REC-07, REQ-AUD-007).
//
// The publisher writes a small signed-by-the-store document (tenant, sequence, head hash, kind, run ID, time) to a separately controlled
// write-once object store with a put-only credential, on a schedule and at every run boundary. The checker proves the live chain matches
// every anchor in the store. The wording stays "tamper-evident" (OD-06, D20): an anchor lets a later reader find a rewrite, it never prevents one.
//
// May import: platform/{clock,crypto}, record/chain. The S3 client is the standard library only (SEC-14 §10 item 4: no new dependency).
//
// Must never: hold a credential that can read, list, delete or change retention in the writer path; report an anchor that was not stored;
// take the store's address from input; choose a retention date (the store does, P5).
package anchor
