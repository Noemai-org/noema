// Package caseconnector is the Action Connector of a case system (EXE-16; REQ-EXE-011, REQ-CAP-007; INV-14; A1860): the four operations of action-connector.v1 over the ports adapters.Case and
// adapters.CaseRecords. The case system's words (its commands, parameters, statuses and the reads a case write rests on) are here and nowhere in Execution, which reaches this connector through the
// pack's descriptor only.
//
// It only translates: one call per write, no retry, no policy. Silence is never an effect and never an absence (INV-07, INV-37).
//
// A connector is made for one planned write (System.For): the principal comes from the grant (INV-12), and a write is refused when its parameters lead to another subject than the grant's.
//
// May import: the standard library, adapters, platform/clock, platform/packdoc (the finished statuses) and internal/contracts.
package caseconnector

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

// The commands this connector serves (a descriptor's adapter_binding.command).
const (
	CommandCreate    = "create_case"
	CommandRoute     = "route_case"
	CommandEvidence  = "append_evidence"
	CommandComplaint = "log_complaint"
)

// The connector's parameter names (the targets of a descriptor's param_map).
const (
	paramTransactionRef  = "transaction_ref"
	paramReasonCode      = "reason_code"
	paramCreatedByIntent = "created_by_intent"
	paramEpoch           = "epoch"
	paramOwnerQueue      = "owner_queue"
	paramPriority        = "priority"
	paramCaseID          = "case_id"
	paramPayload         = "payload"
)

// The facts a planned write rests on, and the two answers for each (execution/bridge, ScopedConnector).
const (
	factCaseStatus        = "case_status"
	factOpenCases         = "open_cases"
	factExistingComplaint = "existing_complaint_reference"

	unchanged = "unchanged"
	changed   = "changed"

	// noVersion is the version of a write that is conditional on none, as a request and as an answer.
	noVersion = "none"
)

const schema contracts.CommonV1SchemaVersion = "1.0"

// Param is one parameter as the contract carries it.
type Param = contracts.ActionConnectorV1ApplyRequestParamsValue

// System is one case system. Records is its evidence and complaint half; with none, those two commands have no path. Description is what the composition states about the system (its horizon,
// its deduplication window): this package holds no such number.
type System struct {
	Case        adapters.Case
	Records     adapters.CaseRecords
	Clock       clock.Clock
	Description contracts.ActionConnectorV1DescribeResponse
	// Finished is the statuses of this system that mean a case is over, by the pack that declares the capability (A2035). Every other status counts as open (A2036).
	Finished packdoc.FinishedStatuses
}

// Unread is the declared revalidation reads this connector does not make, by command. A read of the subject itself belongs to the subject's own system, not to the case system, and the queue of a
// case has no value in the grant to compare with. Neither was read before this connector existed.
func Unread() map[string][]string {
	return map[string][]string{CommandCreate: {"subject_resource.status"}, CommandRoute: {"current_queue"}}
}

// Connector serves one planned write of one principal.
type Connector struct {
	sys       System
	principal string
	command   string
	params    map[string]Param
	timeout   time.Duration
}

// For is the connector of one planned write. Timeout is the capability's own and bounds the write; a read is bounded by its context.
func (s System) For(principalID, command string, params map[string]Param, timeout time.Duration) *Connector {
	return &Connector{sys: s, principal: principalID, command: command, params: params, timeout: timeout}
}

var errRead = errors.New("caseconnector: the state of this write cannot be read")

// ErrNotTheSubjects is a case, or a case list, that is not of the grant's tenant, principal and subject.
var ErrNotTheSubjects = errors.New("caseconnector: the case is not a case of this grant's tenant, principal and subject")

// ErrIncomplete is a page that is not whole: absence cannot be concluded from it.
var ErrIncomplete = errors.New("caseconnector: the list is incomplete, so absence cannot be concluded")

// whole says that a page may prove an absence or an "exactly one" (INV-19): the target says it is complete and names no next page. The two together contradict each other and prove nothing.
func whole(complete bool, next string) bool { return complete && next == "" }

// Describe gives the description the composition stated, once it names exactly the commands served.
func (c *Connector) Describe(context.Context) (contracts.ActionConnectorV1DescribeResponse, error) {
	served := map[string]bool{CommandCreate: true, CommandRoute: true}
	if c.sys.Records != nil {
		served[CommandEvidence], served[CommandComplaint] = true, true
	}
	for _, d := range c.sys.Description.Commands {
		if !served[d.Command] {
			return contracts.ActionConnectorV1DescribeResponse{}, errors.New("caseconnector: the description names a command that is not served, or one twice")
		}
		delete(served, d.Command)
	}
	if len(served) > 0 {
		return contracts.ActionConnectorV1DescribeResponse{}, errors.New("caseconnector: the description does not name every command served")
	}
	return c.sys.Description, nil
}

// ReadState reads, fresh, what the planned write rests on.
func (c *Connector) ReadState(ctx context.Context, req contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	if c.sys.Case == nil || c.sys.Clock == nil || c.principal == "" || req.TenantId == "" || req.SubjectRef == "" {
		return contracts.ActionConnectorV1ReadStateResponse{}, errRead
	}
	tenant, subject := string(req.TenantId), string(req.SubjectRef)
	version, facts := noVersion, map[string]bool{}
	var err error
	switch c.command {
	case CommandCreate:
		facts[factOpenCases], err = c.noOpenCase(ctx, tenant, subject)
	case CommandRoute, CommandEvidence, CommandComplaint:
		var rec adapters.CaseRecord
		if rec, err = c.subjectsCase(ctx, tenant, subject); err != nil {
			break
		}
		facts[factCaseStatus] = rec.Status != "" && !c.sys.Finished.Has(rec.Status) // a follow-up goes on unless the case is finished, or has no status at all
		if c.command == CommandRoute {                                              // the one write conditional on a version: the case's own, read now (A1315)
			version = rec.VersionToken
		}
		if c.command == CommandComplaint {
			facts[factExistingComplaint], err = c.noComplaint(ctx, tenant, rec.CaseID)
		}
	default:
		err = errRead
	}
	if err != nil {
		return contracts.ActionConnectorV1ReadStateResponse{}, err
	}
	state := make(map[string]contracts.ActionConnectorV1ReadStateResponseStateValue, len(facts))
	for name, holds := range facts {
		state[name] = contracts.ActionConnectorV1ReadStateResponseStateValue(`"` + changed + `"`)
		if holds {
			state[name] = contracts.ActionConnectorV1ReadStateResponseStateValue(`"` + unchanged + `"`)
		}
	}
	return contracts.ActionConnectorV1ReadStateResponse{SchemaVersion: schema, Operation: "read_state", Kind: "response", AsOf: stamp(c.sys.Clock.Now()), VersionToken: version, State: state,
		Corrections: []contracts.ActionConnectorV1ReadStateResponseCorrectionsItem{}}, nil
}

// owned reports whether a case is of the grant's tenant, principal and subject, by the whole reference (A1313).
func (c *Connector) owned(rec adapters.CaseRecord, tenant, subject string) bool {
	return rec.TenantID == tenant && rec.PrincipalID == c.principal && rec.TransactionRef == subject
}

// noOpenCase reports whether the subject has no case that is still open in the planned epoch. A row that is not the subject's makes the whole answer unreadable.
func (c *Connector) noOpenCase(ctx context.Context, tenant, subject string) (bool, error) {
	ref, _ := text(c.params[paramTransactionRef])
	epoch, ok := epochOf(c.params[paramEpoch])
	if ref == "" || !ok {
		return false, errors.New("caseconnector: the planned create names no transaction or no readable epoch")
	}
	if ref != subject {
		return false, ErrNotTheSubjects
	}
	page, err := c.sys.Case.FindCases(ctx, adapters.CaseQuery{TenantID: tenant, PrincipalID: c.principal, TransactionRef: ref})
	if err != nil {
		return false, err
	}
	if !whole(page.Complete, page.NextCursor) {
		return false, ErrIncomplete
	}
	none := true
	for _, rec := range page.Items {
		if !c.owned(rec, tenant, subject) {
			return false, ErrNotTheSubjects
		}
		if !c.sys.Finished.Has(rec.Status) && rec.Epoch == epoch { // an unknown status, and no status, count as open (A2036)
			none = false
		}
	}
	return none, nil
}

// subjectsCase is the planned case, when it is the grant's own.
func (c *Connector) subjectsCase(ctx context.Context, tenant, subject string) (adapters.CaseRecord, error) {
	id, _ := text(c.params[paramCaseID])
	if id == "" {
		return adapters.CaseRecord{}, errors.New("caseconnector: the planned write names no case")
	}
	rec, err := c.sys.Case.GetCase(ctx, tenant, id)
	if err != nil {
		return adapters.CaseRecord{}, err
	}
	if rec.CaseID != id || !c.owned(rec, tenant, subject) {
		return adapters.CaseRecord{}, ErrNotTheSubjects
	}
	if rec.VersionToken == "" || rec.VersionToken == noVersion {
		return adapters.CaseRecord{}, errors.New("caseconnector: the case has no usable version")
	}
	return rec, nil
}

// noComplaint reports whether the case holds no complaint. The target's conditional create is the guard; this is the first line (A185).
func (c *Connector) noComplaint(ctx context.Context, tenant, caseID string) (bool, error) {
	if c.sys.Records == nil {
		return false, errors.New("caseconnector: the complaints of the case cannot be read")
	}
	page, err := c.sys.Records.FindComplaints(ctx, adapters.RecordQuery{TenantID: tenant, CaseID: caseID})
	if err != nil {
		return false, err
	}
	if !whole(page.Complete, page.NextCursor) {
		return false, ErrIncomplete
	}
	return len(page.Items) == 0, nil
}

// text is a parameter that is text. An absent one is "" and true; one of another type is "" and false.
func text(p Param) (string, bool) {
	if len(p) == 0 {
		return "", true
	}
	var s *string
	if json.Unmarshal(p, &s) != nil || s == nil {
		return "", false
	}
	return *s, true
}

// maxEpoch is the largest integer every contract carries exactly (2^53-1).
const maxEpoch = 1<<53 - 1

var (
	epochTextRe = regexp.MustCompile(`\A(0|[1-9][0-9]{0,15})\z`)
	stampRe     = regexp.MustCompile(`\A[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z\z`)
)

// epochOf reads the epoch: an integer, or the canonical decimal text a plan carries it as (A1303). The text is bounded; an integer is the target client's to refuse.
func epochOf(p Param) (int64, bool) {
	if s, ok := text(p); ok {
		if !epochTextRe.MatchString(s) {
			return 0, false
		}
		var n int64
		return n, json.Unmarshal([]byte(s), &n) == nil && n <= maxEpoch
	}
	var n *int64
	if json.Unmarshal(p, &n) != nil || n == nil {
		return 0, false
	}
	return *n, true
}

func stamp(t time.Time) contracts.CommonV1Timestamp {
	return contracts.CommonV1Timestamp(t.UTC().Format(time.RFC3339Nano))
}
