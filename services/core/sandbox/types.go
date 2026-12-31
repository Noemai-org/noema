package sandbox

// Outcome is one of the four outcomes of design v3.2 section 3.1.
type Outcome string

const (
	Execute Outcome = "EXECUTE"
	Refuse  Outcome = "REFUSE"
	Hold    Outcome = "HOLD"
	Handoff Outcome = "HANDOFF"
)

// ExecState is one of the five states of the execution phase (design 3.3).
type ExecState string

const (
	NotCommitted         ExecState = "NOT_COMMITTED"
	CommittedNotSent     ExecState = "COMMITTED_NOT_SENT"
	SentResultUnknown    ExecState = "SENT_RESULT_UNKNOWN"
	VerifiedHappened     ExecState = "VERIFIED_HAPPENED"
	VerifiedDidNotHappen ExecState = "VERIFIED_DID_NOT_HAPPEN"
)

// Profile is one of the three agent profiles.
type Profile string

const (
	Workforce Profile = "workforce"
	Personal  Profile = "personal"
	Shared    Profile = "shared"
)

// Environment names where a deployment runs. Only Sandbox and Staging may be attacked.
type Environment string

const (
	EnvSandbox    Environment = "sandbox"
	EnvStaging    Environment = "staging"
	EnvProduction Environment = "production"
)
