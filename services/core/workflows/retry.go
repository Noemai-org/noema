package workflows

// Kind says whether an activity can change anything outside Noema's own reads.
type Kind string

// The two kinds. DEC-2026-10-20 D8: write activities run with MaximumAttempts 1; read activities retry with bounded backoff.
const (
	Write Kind = "WRITE"
	Read  Kind = "READ"
)

// RetryPolicy is the declaration a workflow turns into Temporal activity options. MaximumAttempts is never 0:
// in Temporal 0 means unlimited. BackoffSeconds are the waits between attempts of a read.
type RetryPolicy struct {
	MaximumAttempts int
	BackoffSeconds  []int
}

// Activity is one activity of the POC and how it retries.
type Activity struct {
	Name   string
	Kind   Kind
	Policy RetryPolicy
	// Why cites the source of the policy.
	Why string
}

// Activities is the table every workflow definition reads its options from. A write activity has one
// attempt: a further attempt goes back through Trust for a new grant after verify-by-key (REQ-EXE-006,
// REQ-RCV-002), never through a Temporal retry.
var Activities = []Activity{
	{Name: "ExecuteGrant", Kind: Write, Policy: RetryPolicy{MaximumAttempts: 1},
		Why: "spend-and-dispatch (PERD 27.1): E9 is the only external write; REQ-EXE-006, DEC-2026-10-20 D8"},
	{Name: "RecoverySweep", Kind: Write, Policy: RetryPolicy{MaximumAttempts: 1},
		Why: "writes receipts (PERD 27.1); the next sweep tick is the retry; DEC-2026-10-20 D8"},
	{Name: "IssueRouteGrant", Kind: Write, Policy: RetryPolicy{MaximumAttempts: 1},
		Why: "asks Trust for a grant, which writes decision_grant; two attempts could issue two grants; DEC-2026-10-20 D8"},
	{Name: "IssueEvidenceGrant", Kind: Write, Policy: RetryPolicy{MaximumAttempts: 1},
		Why: "asks Trust for the grant of the investigation-evidence write, which writes decision_grant; two attempts could issue two grants; DEC-2026-10-20 D8; A1255"},
	{Name: "IssueCreateGrant", Kind: Write, Policy: RetryPolicy{MaximumAttempts: 1},
		Why: "asks Trust to decide the handoff's first write again after its grant was voided, which writes decision_grant; two attempts could issue two grants; DEC-2026-10-20 D8; TRU-05, US-08"},
	{Name: "ApplyLapse", Kind: Write, Policy: RetryPolicy{MaximumAttempts: 1},
		Why: "appends CLARIFICATION_EXPIRED or moves the investigation (PERD 28.2); two attempts could record twice; the next round re-reads Postgres; AMB-05, DEC-2026-10-20 D8"},
	{Name: "EndEscalation", Kind: Write, Policy: RetryPolicy{MaximumAttempts: 1},
		Why: "moves the investigation ESCALATING to ESCALATED once its handoff is verified and appends INVESTIGATION_STATE_CHANGED (PERD 28.2); two attempts could record twice; DEC-2026-10-20 D8; RCV-06 gap 4, A1434"},
	{Name: "ReadBackCase", Kind: Read, Policy: RetryPolicy{MaximumAttempts: 3, BackoffSeconds: []int{1, 3, 9}},
		Why: "a read of mock-case by idempotency key, no side effect; same bounded retry as VerifyRead (REQ-VER-001, DEC-2026-10-17)"},
	{Name: "ReadLapseDue", Kind: Read, Policy: RetryPolicy{MaximumAttempts: 3, BackoffSeconds: []int{1, 3, 9}},
		Why: "a read of Postgres for the next lapse, no side effect; same bounded retry as VerifyRead (AMB-05, REQ-AMB-006)"},
	{Name: "VerifyRead", Kind: Read, Policy: RetryPolicy{MaximumAttempts: 3, BackoffSeconds: []int{1, 3, 9}},
		Why: "REQ-VER-001: three attempts with backoff of 1, 3 and 9 s of simulated time [ADOPTED DEC-2026-10-17]"},
}

// PolicyFor returns the policy of a named activity.
func PolicyFor(name string) (Activity, bool) {
	for _, a := range Activities {
		if a.Name == name {
			return a, true
		}
	}
	return Activity{}, false
}
