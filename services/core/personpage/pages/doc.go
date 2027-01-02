// Package pages is the person's own pages of the connect flow and of My agents, under the person origin (PGE-02; REQ-PGE-003, REQ-PGE-004, REQ-SEC-003; INV-12, INV-25; design v3.4
// sections 8.3A to 8.3D and 8.6). It is HTML over the rules of personpage/connect and personpage/connection and does no decision of its own.
//
// What it guarantees, and the tests that prove it:
//   - Identity comes only from the authenticated session of the enterprise's own sign-in. A person, record, tenant or agent in the query or the form is never read.
//   - Every page is never framed, never cached, loads nothing but its own stylesheet and posts only to itself. A post needs the page's own origin.
//   - Nothing is switched on: the three groups of the consent screen start off, no button is preselected, no countdown, no code, key or hash text. Text the agent wrote is escaped.
//   - A consent is one use, for the person and enterprise it was made for, and a second browser cannot adopt it. A sensitive choice needs the stronger sign-in.
//   - A failure says what happened, that nothing was connected, what is known, the next step and a reference (8.3C.8). It never names a rule, a limit or a code.
//   - An invitation is never used by a GET. Device Sign-In does not exist unless the tenant's switch is on.
//   - The brand on every page is configuration with no default; the product's own name and the word for a test environment never appear.
package pages
