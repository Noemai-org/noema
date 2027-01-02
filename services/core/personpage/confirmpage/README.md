# personpage/confirmpage

Date: 2027-01-01 · Status: built, tests written first (red `6209d25c4`)

## What this is for
The Principal's confirmation page (PGE-01, PGE-02; REQ-PGE-001, REQ-PGE-002; INV-12, INV-25, AGENT-09; design v3.2 8.4; v3.4 E5, E10, E19, E27). It draws `principal-confirmation-view.v1` and sends `principal-confirmation-answer.v1`.

## Rules
- Never framed: the headers forbid it, and a request the browser marks as for a frame gets a stop screen.
- A stale, voided, answered or expired request, another person's or tenant's request, an ineligible person, or a failed source renders a stop screen with no choice (E5, E10, E19). A confirmation cannot repair a missing authority.
- The yes is locked to what was shown: the answer must carry the digest of the present view, or nothing is sent. The core recomputes it too.
- Three real buttons of equal weight, none preselected, in plain words. No countdown, no script.
- Every label comes from the pack through `Label`; an unknown label refuses to render. Values are escaped as text. No text the agent wrote appears.
- Identity comes only from the session; a principal or tenant in the form is ignored. A step-up request sends a standard session to the stronger sign-in.

## E27
The structural checks are in the tests (language, title, landmark, brand, real buttons, banned words, no digit run, focus and target size in the style sheet). The usability test with real people is not a build step and stays open.

## Tests
`cd services/core && go test ./personpage/confirmpage`
