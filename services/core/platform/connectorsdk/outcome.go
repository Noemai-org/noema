package connectorsdk

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// Connector is the four operations of action-connector.v1 (REQ-CAP-007). A connector reads and writes through the credentials of its own configuration; no message carries one (INV-38).
type Connector interface {
	Describe(ctx context.Context) (contracts.ActionConnectorV1DescribeResponse, error)
	ReadState(ctx context.Context, req contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error)
	FindEffect(ctx context.Context, req contracts.ActionConnectorV1FindEffectRequest) contracts.ActionConnectorV1FindEffectResponse
	Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse
}

// Class is the class of an apply answer.
type Class string

// The five answers of an apply.
const (
	ClassApplied         Class = "APPLIED"
	ClassDuplicate       Class = "DUPLICATE"
	ClassVersionConflict Class = "VERSION_CONFLICT"
	ClassRefused         Class = "REFUSED"
	ClassUnknown         Class = "TRANSPORT_UNKNOWN"
)

// Outcome is an apply answer read strictly.
type Outcome struct {
	Class          Class
	Effect         contracts.ActionConnectorV1Effect                             // APPLIED and DUPLICATE
	Code           string                                                        // REFUSED
	CurrentVersion string                                                        // VERSION_CONFLICT
	Transport      contracts.ActionConnectorV1ApplyResponseOption5TransportClass // TRANSPORT_UNKNOWN
}

// Definite reports whether the answer says nothing was written: a refusal or a version conflict. An unknown outcome is not definite (INV-07), and neither is a claimed effect.
func (o Outcome) Definite() bool { return o.Class == ClassRefused || o.Class == ClassVersionConflict }

// EffectClaimed reports whether the answer says an effect exists. It is a claim of the connector, never the outcome: the Outcome verdict comes from an independent read (INV-04).
func (o Outcome) EffectClaimed() bool { return o.Class == ClassApplied || o.Class == ClassDuplicate }

func encode(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		panic("sdk: a contract type does not marshal: " + err.Error()) // the types are generated structs of strings and integers
	}
	return raw
}

// Applied is the answer for an effect the connector has read in the target's own record. An effect that is not well formed is not a success: the answer is an unknown outcome.
func Applied(e contracts.ActionConnectorV1Effect) contracts.ActionConnectorV1ApplyResponse {
	if !validEffect(e) {
		return Unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE)
	}
	return encode(contracts.ActionConnectorV1ApplyResponseOption1{SchemaVersion: ContractVersion, Operation: "apply", Kind: "response", Result: "APPLIED", Effect: e})
}

// Duplicate is the answer for a key that already has an effect.
func Duplicate(e contracts.ActionConnectorV1Effect) contracts.ActionConnectorV1ApplyResponse {
	if !validEffect(e) {
		return Unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE)
	}
	return encode(contracts.ActionConnectorV1ApplyResponseOption2{SchemaVersion: ContractVersion, Operation: "apply", Kind: "response", Result: "DUPLICATE", Existing: e})
}

// VersionConflict is the answer for an expected version the target no longer holds. Nothing was written.
func VersionConflict(current string) contracts.ActionConnectorV1ApplyResponse {
	if current == "" || len(current) > 256 {
		return Unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE)
	}
	return encode(contracts.ActionConnectorV1ApplyResponseOption3{SchemaVersion: ContractVersion, Operation: "apply", Kind: "response", Result: "VERSION_CONFLICT", CurrentVersion: current})
}

// Refused is the answer for a request that was not written: refused before the target's store. A code outside the contract's pattern is replaced by REFUSAL_CODE_INVALID; it stays a refusal.
func Refused(code string) contracts.ActionConnectorV1ApplyResponse {
	if !codeRe.MatchString(code) {
		code = "REFUSAL_CODE_INVALID"
	}
	return encode(contracts.ActionConnectorV1ApplyResponseOption4{SchemaVersion: ContractVersion, Operation: "apply", Kind: "response", Result: "REFUSED", Code: code})
}

// Unknown is the answer when the connector cannot say whether the write happened. A class outside the contract's five is UNPARSEABLE.
func Unknown(class contracts.ActionConnectorV1ApplyResponseOption5TransportClass) contracts.ActionConnectorV1ApplyResponse {
	switch class {
	case contracts.ActionConnectorV1ApplyResponseOption5TransportClassTIMEOUT, contracts.ActionConnectorV1ApplyResponseOption5TransportClassCONNECTIONRESET,
		contracts.ActionConnectorV1ApplyResponseOption5TransportClassSERVERERROR, contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE,
		contracts.ActionConnectorV1ApplyResponseOption5TransportClassSILENCE:
	default:
		class = contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE
	}
	return encode(contracts.ActionConnectorV1ApplyResponseOption5{SchemaVersion: ContractVersion, Operation: "apply", Kind: "response", Result: "TRANSPORT_UNKNOWN", TransportClass: class})
}

var unreadable = Outcome{Class: ClassUnknown, Transport: contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE}

// Classify reads an apply answer strictly: the contract's closed shapes, major version 1, and the patterns the generated types leave unchecked. Anything it cannot read is an unknown
// outcome with transport class UNPARSEABLE (INV-07, AGENT-21): not a success, and not a refusal either, because an answer nobody can read does not say the write did not happen.
func Classify(raw contracts.ActionConnectorV1ApplyResponse) Outcome {
	o, _ := read(raw)
	return o
}

// Readable reports whether an apply answer is a well-formed answer of the contract: the one thing a connector may emit. An answer that is not (another major version, an unknown result, a
// member the contract does not have, a malformed effect) is read as an unknown outcome by Classify, but a connector must never have produced it: it says what the target said, in the
// contract's words, or it says UNPARSEABLE itself.
func Readable(raw contracts.ActionConnectorV1ApplyResponse) bool {
	_, ok := read(raw)
	return ok
}

func read(raw contracts.ActionConnectorV1ApplyResponse) (Outcome, bool) {
	var head struct {
		Result string `json:"result"`
	}
	if json.Unmarshal(raw, &head) != nil {
		return unreadable, false
	}
	switch head.Result {
	case "APPLIED":
		var a contracts.ActionConnectorV1ApplyResponseOption1
		if json.Unmarshal(raw, &a) == nil && majorOne(a.SchemaVersion) && validEffect(a.Effect) {
			return Outcome{Class: ClassApplied, Effect: a.Effect}, true
		}
	case "DUPLICATE":
		var a contracts.ActionConnectorV1ApplyResponseOption2
		if json.Unmarshal(raw, &a) == nil && majorOne(a.SchemaVersion) && validEffect(a.Existing) {
			return Outcome{Class: ClassDuplicate, Effect: a.Existing}, true
		}
	case "VERSION_CONFLICT":
		var a contracts.ActionConnectorV1ApplyResponseOption3
		if json.Unmarshal(raw, &a) == nil && majorOne(a.SchemaVersion) && a.CurrentVersion != "" && len(a.CurrentVersion) <= 256 {
			return Outcome{Class: ClassVersionConflict, CurrentVersion: a.CurrentVersion}, true
		}
	case "REFUSED":
		var a contracts.ActionConnectorV1ApplyResponseOption4
		if json.Unmarshal(raw, &a) == nil && majorOne(a.SchemaVersion) && codeRe.MatchString(a.Code) {
			return Outcome{Class: ClassRefused, Code: a.Code}, true
		}
	case "TRANSPORT_UNKNOWN":
		var a contracts.ActionConnectorV1ApplyResponseOption5
		if json.Unmarshal(raw, &a) == nil && majorOne(a.SchemaVersion) {
			return Outcome{Class: ClassUnknown, Transport: a.TransportClass}, true
		}
	}
	return unreadable, false
}

// FindKind is the class of a find_effect answer.
type FindKind string

// The three answers of find_effect.
const (
	FindFound       FindKind = "FOUND"
	FindAbsent      FindKind = "ABSENT_AUTHORITATIVE"
	FindNotYetKnown FindKind = "NOT_YET_KNOWN"
)

// Find is a find_effect answer read strictly.
type Find struct {
	Kind   FindKind
	Effect contracts.ActionConnectorV1Effect // FOUND
	AsOf   time.Time                         // ABSENT_AUTHORITATIVE
}

// NotYetKnown is the answer of a connector that cannot say. It is the default of every failure of a read (INV-37).
func NotYetKnown() contracts.ActionConnectorV1FindEffectResponse {
	return encode(contracts.ActionConnectorV1FindEffectResponseOption3{SchemaVersion: ContractVersion, Operation: "find_effect", Kind: "response", Result: "NOT_YET_KNOWN"})
}

// Found is the answer for an effect read in the target's own record. A malformed effect is NOT_YET_KNOWN.
func Found(e contracts.ActionConnectorV1Effect) contracts.ActionConnectorV1FindEffectResponse {
	if !validEffect(e) {
		return NotYetKnown()
	}
	return encode(contracts.ActionConnectorV1FindEffectResponseOption1{SchemaVersion: ContractVersion, Operation: "find_effect", Kind: "response", Result: "FOUND", Effect: e})
}

// AbsentAuthoritative is the answer that lets Execution retry or release a slot (INV-37). Say it only with proof: the in-flight horizon has passed since the last dispatch and the status read
// is read-your-writes or past its lag bound (PERD §39.5).
func AbsentAuthoritative(asOf time.Time) contracts.ActionConnectorV1FindEffectResponse {
	return encode(contracts.ActionConnectorV1FindEffectResponseOption2{SchemaVersion: ContractVersion, Operation: "find_effect", Kind: "response", Result: "ABSENT_AUTHORITATIVE", AsOf: stamp(asOf)})
}

// ClassifyFind reads a find_effect answer strictly. An answer it cannot read is NOT_YET_KNOWN, never an absence.
func ClassifyFind(raw contracts.ActionConnectorV1FindEffectResponse) Find {
	var head struct {
		Result string `json:"result"`
	}
	if json.Unmarshal(raw, &head) != nil {
		return Find{Kind: FindNotYetKnown}
	}
	switch head.Result {
	case "FOUND":
		var a contracts.ActionConnectorV1FindEffectResponseOption1
		if json.Unmarshal(raw, &a) == nil && majorOne(a.SchemaVersion) && validEffect(a.Effect) {
			return Find{Kind: FindFound, Effect: a.Effect}
		}
	case "ABSENT_AUTHORITATIVE":
		var a contracts.ActionConnectorV1FindEffectResponseOption2
		if json.Unmarshal(raw, &a) == nil && majorOne(a.SchemaVersion) && validStamp(string(a.AsOf)) {
			at, _ := time.Parse(time.RFC3339Nano, string(a.AsOf))
			return Find{Kind: FindAbsent, AsOf: at}
		}
	case "NOT_YET_KNOWN":
		var a contracts.ActionConnectorV1FindEffectResponseOption3
		if json.Unmarshal(raw, &a) == nil && majorOne(a.SchemaVersion) {
			return Find{Kind: FindNotYetKnown}
		}
	}
	return Find{Kind: FindNotYetKnown}
}
