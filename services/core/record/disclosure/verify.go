package disclosure

// RED STUB (REC-15, A1025).

// The words the verifier uses.
const (
	ContentRedacted       = "redacted: hash carried, content not verifiable"
	ContentVerified       = "verified against payload_hash"
	ContentNone           = "no payload stored"
	AttestationNotChecked = "NOT_CHECKED"
)

// Payload is what the verifier says of one event's payload.
type Payload struct {
	Seq   int64
	State string
}

// Result is what a clean verification says.
type Result struct {
	TenantID    string
	From, To    int64
	Events      int64
	HeadHash    string
	FromGenesis bool
	Redacted    int64
	Payloads    []Payload
	Attestation string
}

// Verify checks a disclosure document offline.
func Verify(docJSON []byte) (Result, error) { return Result{}, errNotBuilt }

// Cut verifies a whole bundle, then selects and discloses a range of it.
func Cut(bundleJSON, keysJSON []byte, from, to int64) (Document, error) {
	return Document{}, errNotBuilt
}
