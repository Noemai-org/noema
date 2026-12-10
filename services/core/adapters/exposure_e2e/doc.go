// Package exposuree2e holds the end-to-end test of Outcome's post-remedy events leading Trust's driver to release or keep the room of an exposure reservation, through the Record only (A1138; REQ-TRU-014,
// REQ-VER-007, REQ-AUD-001; INV-37, INV-11, INV-32, INV-38). It has no production code.
//
// It lives under adapters/ for the reason outcome_e2e does: the architecture lint (import-boundary) forbids trust, execution and outcome from importing each other, in test files too, and this test must
// hold Outcome's writers (outcome/postremedy and the finding store) and Trust's Meter and Driver (trust/exposure) in one place. Only this test package, the composition layer, imports both; neither
// production package imports the other or this one (a test checks it). The hand-off in the tests is the Record and nothing else: Outcome writes with its own tenant login, Trust's Driver reads the
// tenant's verified Record rows with its own login, and no object passes from one to the other. SYNTHETIC data only (AGENT-25).
package exposuree2e
