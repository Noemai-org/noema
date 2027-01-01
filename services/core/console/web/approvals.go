package web

// UI-08 slice 4 (REQ-UI-003, REQ-SEC-001, REQ-SEC-004, REQ-TRU-017; INV-04, INV-12, INV-25, AGENT-13, AGENT-21; A1901 item 4, A1903, A2022): the approvals screen's reads.
//
//	GET /console/v1/approvals              approver, audit: the approvals of the tenant, WAITING (soonest expiry first) or ALL (newest first) -> console-approvals-list.v1
//	GET /console/v1/approvals/{id}/packet  approver: what the approver is shown of one request -> approval-packet-view.v1 (the same contract the core's own route serves)
//
// The packet is the stored one, and it is read here only after its text hashes to its stored hash, belongs to this tenant and names this request (INV-25): a packet that fails any of the three is
// never shown, and neither is the item it belongs to (the list is then unavailable, never shorter). Every code is shown as the pack's own label; a code the pack has no label for refuses the
// packet. The console writes nothing here: the answer is another route (answer.go) and goes to the core's confirmation route with the approver's own sign-in.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/console/derive"
	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// PacketLabels gives the pack's own text for a code of an approval packet: the capability, the reason, the effect slot's status, the connector tier, a risk signal and an actor kind.
type PacketLabels interface {
	Label(kind, code string) (string, bool)
}

// ApprovalSource is where the approvals are read from: the database through the console login (console/read), or a test's.
type ApprovalSource interface {
	Approvals(ctx context.Context, filter string, after *read.Cursor, size int) (read.ApprovalPage, error)
	Approval(ctx context.Context, id string) (derive.ApprovalFacts, time.Time, bool, error)
}

var (
	requestRe     = regexp.MustCompile(`\Acfr_[0-9A-Za-z]{2,32}\z`)
	packetPathRe  = regexp.MustCompile(`\A/console/v1/approvals/(cfr_[0-9A-Za-z]{2,32})/packet\z`)
	hashFormRe    = regexp.MustCompile(`\Asha256:[0-9a-f]{64}\z`)
	cursorBodyRe  = regexp.MustCompile(`\A([a-z][0-9]):([0-9]{1,18}):([A-Za-z0-9_]{3,40})\z`)
	maxLabelChars = 80
)

const maxCursorText = 256

func encodeCursor(prefix string, c *read.Cursor) *string {
	if c == nil {
		return nil
	}
	s := base64.RawURLEncoding.EncodeToString([]byte(prefix + ":" + strconv.FormatInt(c.At.UnixMicro(), 10) + ":" + c.ID))
	return &s
}

func decodeCursor(prefix, s string) (*read.Cursor, bool) {
	if s == "" || len(s) > maxCursorText {
		return nil, false
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(s)
	if err != nil {
		return nil, false
	}
	m := cursorBodyRe.FindStringSubmatch(string(raw))
	if m == nil || m[1] != prefix {
		return nil, false
	}
	n, err := strconv.ParseInt(m[2], 10, 64)
	if err != nil || n < 1 {
		return nil, false
	}
	return &read.Cursor{At: time.UnixMicro(n).UTC(), ID: m[3]}, true
}

// closedQuery returns the query of a list when it holds only the allowed keys, each once; anything else is refused before the database is asked.
func closedQuery(r *http.Request, allowed ...string) (map[string]string, bool) {
	out := map[string]string{}
	for k, v := range r.URL.Query() {
		ok := false
		for _, a := range allowed {
			ok = ok || a == k
		}
		if !ok || len(v) != 1 || len(v[0]) > maxCursorText {
			return nil, false
		}
		out[k] = v[0]
	}
	return out, true
}

func (h *handler) pageSize(q map[string]string) (int, bool) {
	v, has := q["limit"]
	if !has {
		return h.c.PageSize, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || strconv.Itoa(n) != v {
		return 0, false
	}
	return min(n, h.c.PageSizeMax), true
}

func (h *handler) approvalsOn() bool { return h.c.Approvals != nil }

// verifiedPacket is the stored packet of a row, or false. It is the packet only if the text hashes to the stored hash, names this tenant and this request and belongs to this correlation.
func (h *handler) verifiedPacket(f derive.ApprovalFacts) (contracts.ApprovalPacketV2, bool) {
	sum := sha256.Sum256([]byte(f.PacketJSON))
	if !hashFormRe.MatchString(f.PacketHash) || f.PacketHash != "sha256:"+hex.EncodeToString(sum[:]) || f.PacketJSON == "" {
		return contracts.ApprovalPacketV2{}, false
	}
	var pkt contracts.ApprovalPacketV2
	if json.Unmarshal([]byte(f.PacketJSON), &pkt) != nil {
		return contracts.ApprovalPacketV2{}, false
	}
	if string(pkt.TenantId) != h.c.TenantID || string(pkt.ConfirmationRequestId) != f.RequestID || (f.CorrelationID != "" && string(pkt.CorrelationId) != f.CorrelationID) {
		return contracts.ApprovalPacketV2{}, false
	}
	return pkt, true
}

func (h *handler) capabilityLabel(code string) string {
	if l, ok := h.c.Labels.Label("capability", code); ok && validLabel(l) {
		return l
	}
	return label("", code)
}

func (h *handler) approvalItem(f derive.ApprovalFacts) (contracts.ConsoleApprovalsListV1ItemsItem, bool) {
	pkt, ok := h.verifiedPacket(f)
	if !ok || !requestRe.MatchString(f.RequestID) || !investigation.MatchString(f.InvestigationID) {
		return contracts.ConsoleApprovalsListV1ItemsItem{}, false
	}
	state := derive.ApprovalOf(f)
	total := pkt.Value.Total
	it := contracts.ConsoleApprovalsListV1ItemsItem{
		ConfirmationRequestId: contracts.CommonV2ConfirmationRequestId(f.RequestID), ActionRef: contracts.CommonV2InvestigationId(f.InvestigationID),
		Capability: contracts.ConsoleApprovalsListV1ItemsItemCapability{Code: contracts.CommonV2PackId(f.Capability), Label: contracts.ConsoleCommonV1Label(h.capabilityLabel(f.Capability))},
		Summary:    contracts.ConsoleCommonV1PlainText(pkt.Action.Summary), TargetMasked: contracts.ConsoleCommonV1MaskedReference(pkt.Action.Target), Money: &total,
		RequestedAt: stamp(f.RequestedAt), ExpiresAt: stamp(f.ExpiresAt), State: contracts.ConsoleApprovalsListV1ItemsItemState(state),
		StateText: contracts.ConsoleCommonV1Label(derive.ApprovalWords(state)), PacketAvailable: true,
	}
	return it, true
}

func (h *handler) approvals(w http.ResponseWriter, r *http.Request) {
	s, _, ok := h.current(w, r)
	if !ok {
		return
	}
	if !hasScreen(s.Role, contracts.ConsoleCommonV1ScreenApprovals) {
		h.notFound(w)
		return
	}
	q, ok := closedQuery(r, "filter", "cursor", "limit")
	size, okSize := h.pageSize(q)
	filter := "WAITING"
	if v, has := q["filter"]; has {
		filter = v
	}
	var after *read.Cursor
	if v, has := q["cursor"]; has {
		after, ok = decodeCursor("a1", v)
	}
	if !ok || !okSize || (filter != "WAITING" && filter != "ALL") {
		h.problem(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, "This request is not valid.", false)
		return
	}
	pg, err := h.c.Approvals.Approvals(r.Context(), filter, after, size)
	if err != nil {
		h.unavailable(w, "approvals")
		return
	}
	items := make([]contracts.ConsoleApprovalsListV1ItemsItem, 0, len(pg.Rows))
	for _, f := range pg.Rows {
		it, ok := h.approvalItem(f)
		if !ok { // an approval the page cannot show is never dropped: the whole list is unavailable and the log says why
			h.c.Log.Warn("an approval cannot be shown", "reason", "row")
			h.unavailable(w, "approvals")
			return
		}
		items = append(items, it)
	}
	sh, err := h.c.Shell.Shell(r.Context())
	if err != nil {
		h.unavailable(w, "shell")
		return
	}
	var since *contracts.CommonV2Timestamp
	if sh.KillSwitchOn && sh.KillSince != nil {
		ts := stamp(*sh.KillSince)
		since = &ts
	}
	var key strings.Builder
	for _, it := range items {
		key.WriteString(string(it.ConfirmationRequestId) + ":" + string(it.State) + ",")
	}
	out := contracts.ConsoleApprovalsListV1{SchemaVersion: contracts.ConsoleApprovalsListV1SchemaVersion10, AsOf: stamp(pg.Now), ListVersion: contracts.ConsoleCommonV1ListVersion(listVersionOf(filter + "|" + key.String())),
		KillSwitch: contracts.ConsoleCommonV1KillSwitchView{On: sh.KillSwitchOn, Since: since, ScopedBrakes: sh.ScopedBrakes}, Items: items, Page: contracts.ConsoleCommonV1Page{Returned: int64(len(items)), NextCursor: encodeCursor("a1", pg.Next)}}
	h.sendTyped(w, out, &contracts.ConsoleApprovalsListV1{})
}

// packet is what the approver is shown of one request. A request of another tenant, one that does not exist and a role that has no packet are one answer.
func (h *handler) packet(w http.ResponseWriter, r *http.Request, id string) {
	s, _, ok := h.current(w, r)
	if !ok {
		return
	}
	if s.Role != access.Approver {
		h.notFound(w)
		return
	}
	f, _, found, err := h.c.Approvals.Approval(r.Context(), id)
	if err != nil {
		h.unavailable(w, "packet")
		return
	}
	if !found {
		h.notFound(w)
		return
	}
	pkt, ok := h.verifiedPacket(f)
	if !ok {
		h.c.Log.Warn("a packet cannot be shown", "reason", "packet")
		h.unavailable(w, "packet")
		return
	}
	view, ok := h.packetView(pkt, f)
	if !ok {
		h.c.Log.Warn("a packet cannot be shown", "reason", "label")
		h.unavailable(w, "packet")
		return
	}
	h.sendTyped(w, view, &contracts.ApprovalPacketViewV1{})
}

func (h *handler) packetLabel(kind, code string) (string, bool) {
	l, ok := h.c.Labels.Label(kind, code)
	if !ok || l == "" || utf8.RuneCountInString(l) > maxLabelChars || digitRun.MatchString(l) {
		return "", false
	}
	return l, true
}

// packetView projects the checked packet into approval-packet-view.v1, as the core's own route does: every code with the pack's label, every text free of a run of five digits. A code with no label
// refuses the whole view.
func (h *handler) packetView(pkt contracts.ApprovalPacketV2, f derive.ApprovalFacts) (contracts.ApprovalPacketViewV1, bool) {
	view := contracts.ApprovalPacketViewV1{SchemaVersion: "1.0", ConfirmationRequestId: pkt.ConfirmationRequestId, DecisionId: pkt.DecisionId, PacketHash: contracts.CommonV2Hash(f.PacketHash), ExpiresAt: pkt.ExpiresAt,
		NextStep: contracts.ApprovalPacketViewV1NextStep{OnApprove: pkt.NextStep.OnApprove, OnDecline: pkt.NextStep.OnDecline}}
	var ok bool
	if view.Action.Capability.Label, ok = h.packetLabel("capability", string(pkt.Action.CapabilityId)); !ok {
		return view, false
	}
	view.Action.Capability.Code = pkt.Action.CapabilityId
	view.Action.Summary, view.Action.Target = pkt.Action.Summary, pkt.Action.Target
	view.Value.Total = pkt.Value.Total
	for _, d := range pkt.Value.Derivation {
		view.Value.Derivation = append(view.Value.Derivation, contracts.ApprovalPacketViewV1ValueDerivationItem{Label: d.Label, Op: contracts.ApprovalPacketViewV1ValueDerivationItemOp(d.Op), Part: d.Part})
	}
	if view.Eligibility.Reason.Label, ok = h.packetLabel("reason", pkt.Eligibility.ReasonCode); !ok {
		return view, false
	}
	view.Eligibility.Reason.Code = pkt.Eligibility.ReasonCode
	if view.Safety.SlotStatus.Label, ok = h.packetLabel("slot_status", pkt.Safety.SlotStatus); !ok {
		return view, false
	}
	view.Safety.SlotStatus.Code = pkt.Safety.SlotStatus
	if view.Safety.ConnectorTier.Label, ok = h.packetLabel("connector_tier", string(pkt.Safety.ConnectorTier)); !ok {
		return view, false
	}
	view.Safety.ConnectorTier.Code = contracts.ApprovalPacketViewV1SafetyConnectorTierCode(pkt.Safety.ConnectorTier)
	view.Safety.RiskSignals = []contracts.ApprovalPacketViewV1SafetyRiskSignalsItem{}
	for _, sig := range pkt.Safety.RiskSignals {
		l, ok := h.packetLabel("risk_signal", sig)
		if !ok {
			return view, false
		}
		view.Safety.RiskSignals = append(view.Safety.RiskSignals, contracts.ApprovalPacketViewV1SafetyRiskSignalsItem{Code: sig, Label: l})
	}
	if d := pkt.Safety.Delegation; d != nil {
		l, ok := h.packetLabel("actor_kind", string(d.ActorKind))
		if !ok {
			return view, false
		}
		view.Safety.Delegation = &contracts.ApprovalPacketViewV1SafetyDelegation{ActorKind: contracts.ApprovalPacketViewV1SafetyDelegationActorKind{Code: d.ActorKind, Label: l}, DelegationId: d.DelegationId}
	}
	texts := []string{view.Action.Summary, view.Action.Target, view.NextStep.OnApprove, view.NextStep.OnDecline}
	for _, d := range view.Value.Derivation {
		texts = append(texts, d.Label)
	}
	for _, t := range texts {
		if digitRun.MatchString(t) {
			return view, false
		}
	}
	return view, true
}

// sendTyped writes a contract answer from a typed value: it is encoded and decoded into the contract's own type before a byte leaves, so a shape the contract does not allow is never sent.
func (h *handler) sendTyped(w http.ResponseWriter, v any, into any) {
	b, err := json.Marshal(v)
	if err != nil || json.Unmarshal(b, into) != nil {
		h.c.Log.Error("an answer did not fit its contract", "reason", "contract")
		h.problem(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "This is unavailable right now.", true)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

func listVersionOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "lv_" + hex.EncodeToString(sum[:8])
}
