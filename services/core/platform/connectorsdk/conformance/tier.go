package conformance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// bAllows is what tier B may miss (A884): the two guarantees an approver can stand in for.
var bAllows = map[string]bool{"NO_PER_ORIGINAL_RULE": true, "UNFENCED_OTHER_WRITERS": true}

// TierOf is the tier rule of A884: A has nothing missing; B misses only NO_PER_ORIGINAL_RULE and UNFENCED_OTHER_WRITERS; anything else is C, a code outside the contract included. It is the Go
// twin of benchmark/connector_kit/kit.py tier_of; testdata/tier_vectors.json is read by both. The tier is never an input: it is only ever this function of what was measured.
func TierOf(missing []string) string {
	if len(missing) == 0 {
		return "A"
	}
	for _, m := range missing {
		if !bAllows[m] {
			return "C"
		}
	}
	return "B"
}

// RecordInput is everything a record body is built from. The tier is not among them.
type RecordInput struct {
	ConnectorID, Command   string
	Now                    time.Time
	ValidDays              int
	RetryHorizonSeconds    int64
	DedupWindowSeconds     int64
	InFlightHorizonSeconds int64
	ReadYourWrites         bool
	LagBoundSeconds        *int64
	Missing                []string
	// NotConformant caps the tier at C: a connector that failed a safety check never dispatches, whatever the target guarantees.
	NotConformant bool
	// Evidence is what the run observed, as the caller's canonical JSON; the record's kit_run_sha256 covers it.
	Evidence json.RawMessage
}

const stampLayout = "2006-01-02T15:04:05Z"

// BuildRecord makes the unsigned connector-qualification-record.v1 body of a run. The signature is the ops route's: this package holds no key (INV-34, A1024).
func BuildRecord(in RecordInput) *contracts.ConnectorQualificationRecordV1 {
	missing := make([]contracts.ConnectorQualificationRecordV1MissingGuaranteesItem, 0, len(in.Missing))
	for _, m := range in.Missing {
		missing = append(missing, contracts.ConnectorQualificationRecordV1MissingGuaranteesItem(m))
	}
	tier := TierOf(in.Missing)
	if in.NotConformant {
		tier = "C"
	}
	h := sha256.New()
	body, _ := json.Marshal(struct {
		ConnectorID string          `json:"connector_id"`
		Command     string          `json:"command"`
		Missing     []string        `json:"missing"`
		Conformant  bool            `json:"conformant"`
		Evidence    json.RawMessage `json:"evidence"`
	}{in.ConnectorID, in.Command, in.Missing, !in.NotConformant, in.Evidence})
	h.Write(body)
	return &contracts.ConnectorQualificationRecordV1{
		SchemaVersion: "1.0", ConnectorId: in.ConnectorID, Command: in.Command, Tier: contracts.ConnectorQualificationRecordV1Tier(tier),
		QualifiedAt: contracts.CommonV1Timestamp(in.Now.UTC().Format(stampLayout)), ValidUntil: contracts.CommonV1Timestamp(in.Now.UTC().AddDate(0, 0, in.ValidDays).Format(stampLayout)),
		AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: in.InFlightHorizonSeconds, RetryHorizonSeconds: in.RetryHorizonSeconds,
			DedupWindowSeconds: in.DedupWindowSeconds, ReadYourWrites: in.ReadYourWrites, LagBoundSeconds: in.LagBoundSeconds},
		MissingGuarantees: missing, KitRunSha256: contracts.CommonV1Hash("sha256:" + hex.EncodeToString(h.Sum(nil))),
	}
}
