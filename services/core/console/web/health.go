package web

// UI-08 console slice 6, screen 7 (REQ-UI-003, REQ-SEC-001, REQ-SEC-004, REQ-AUD-003; INV-12, INV-16, AGENT-13, AGENT-21; A1901 to A1906; design note 8, docs/design/console-metrics.v1.json group health): the System
// health screen. This file turns what console/read gives into console-health.v1 and decides nothing about a connector, a provider or a key. Eight sections, each tied to ONE metric of the definitions file by
// its id and its name. Five say NO_SOURCE and hold their words only: nothing stores that fact yet, so no number, time or row is invented (A1903). An empty source says NO_DATA, never a zero. Every number is
// from stored records, never from logs and never from metrics (none is read yet). An acknowledged write is never called verified (AGENT-21). The page receives no key id, public key, signature, tenant or
// person. A row the page cannot show is never dropped: the whole screen is unavailable and says so (the rule of the handoff list).
//
// Decisions of this slice (status/UI-08-console-6.md): D-1 a command with no stored record is not listed here (the capabilities screen shows it as missing); D-2 the acknowledged time is one fact for the
// tenant, since a receipt names its capability and not the connector's command; D-3 the signing keys are the platform's, with no tenant column, and are shown to every tenant's console; D-4 the voice row is
// shown, saying NO_SOURCE; D-5 an identity with two ACTIVE keys (a rotation overlap) shows the newest; D-6 more rows than the page size maximum is one unavailable.

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// HealthSource is where the System health screen is read from: the database through the console login (console/read), or a test's. The limit is the enterprise's page size maximum.
type HealthSource interface {
	Health(ctx context.Context, clk clock.Clock, limit int) (read.Health, error)
}

// The words of the screen. Each is 1 to 200 characters and holds no run of five digits (console-common PlainText); none names a code, a person, a tenant or a number.
const (
	healthConnectorsText   = "Qualification records as stored. The core checks the signature of a record before it uses a tier; this page does not check the signature."
	healthConnectorsNone   = "No connector command has a stored qualification record."
	healthAckText          = "When the latest write that a target acknowledged was sent. An acknowledgement is not the same as verified."
	healthAckNone          = "No write has been acknowledged."
	healthCircuit          = "The circuit state of a connector is not recorded anywhere yet."
	healthFailoverText     = "Failovers the Record holds for this tenant, and when the latest happened."
	healthFailoverNone     = "No failover has been recorded."
	healthAvailability     = "Whether a provider is up is a metric, and this console does not read metrics yet."
	healthVoice            = "Voice is lab-only and nothing stores its health."
	healthDelivery         = "There is no delivery record yet, so nothing can be shown."
	healthVerification     = "No verification result is stored yet."
	healthAnchoring        = "Nothing runs the anchoring yet, so there is no anchor to show."
	healthAlerts           = "No alert is stored yet, so none can be shown."
	healthKeysText         = "Public keys of the receipt signers. They belong to the platform and are the same for every tenant."
	healthKeysNone         = "No signing key is stored."
	healthOtherKeys        = "The keys that sign grants and decisions are files today and have no stored record, so their state cannot be shown."
	defConnectors          = "One row for each connector command with a stored qualification record: its tier and its window. A command with no record is not listed here."
	defAIProviders         = "How often the interpreter moved to another provider, from the Record. Whether a provider is up is a metric, and nothing here reads metrics yet."
	defVoice               = "Voice availability has no stored fact."
	defDelivery            = "Per configured destination: configured, and the last verified delivery."
	defVerification        = "When the chain was last verified and the result."
	defAnchoring           = "The last anchor written, and whether the chain matches every stored anchor."
	defKeys                = "For each signing identity: whether a key is active, its age, and how many are retired or revoked. Public keys of the receipt signers, shared by the platform."
	defAlerts              = "Open alerts."
	healthTitleConnectors  = "Connectors"
	healthTitleAI          = "AI providers"
	healthTitleVoice       = "Voice providers"
	healthTitleDelivery    = "Delivery channels"
	healthTitleVerify      = "Record verification"
	healthTitleAnchoring   = "Record anchoring"
	healthTitleKeys        = "Key status"
	healthTitleAlerts      = "Alerts"
	sourceStored, sourceNo = "STORED_RECORDS", "NONE"
)

func noSourceSection(id, title, definition, text string) map[string]any {
	return map[string]any{"metric_id": id, "title": title, "definition": definition, "status": "NO_SOURCE", "source": sourceNo, "text": text}
}

func noSourceNote(text string) map[string]any {
	return map[string]any{"status": "NO_SOURCE", "source": sourceNo, "text": text}
}

// words says a stored code as words: its dots, hyphens and underscores become spaces and its first letter is a capital only when asked. The result must still be a Label.
func words(code string, capital bool) (string, bool) {
	t := strings.TrimSpace(strings.NewReplacer(".", " ", "_", " ", "-", " ").Replace(code))
	if capital && t != "" {
		r := []rune(t)
		r[0] = unicode.ToUpper(r[0])
		t = string(r)
	}
	return t, validLabel(t)
}

func (h *handler) health(w http.ResponseWriter, r *http.Request) {
	s, _, ok := h.current(w, r)
	if !ok {
		return
	}
	if !hasScreen(s.Role, contracts.ConsoleCommonV1ScreenHealth) {
		h.notFound(w)
		return
	}
	if r.URL.RawQuery != "" { // the screen takes no tenant, no filter and no page: nothing in the address changes what is read
		h.problem(w, http.StatusBadRequest, contracts.ErrorsV3ErrorCodeINPUTINVALID, "This request is not valid.", false)
		return
	}
	hl, err := h.c.Health.Health(r.Context(), h.c.Clock, h.c.PageSizeMax)
	if err != nil {
		h.unavailable(w, "health")
		return
	}
	sh, err := h.c.Shell.Shell(r.Context())
	if err != nil || !validLabel(sh.TenantName) {
		h.unavailable(w, "shell")
		return
	}
	connectors, ok := healthConnectors(hl)
	if !ok {
		h.c.Log.Warn("a connector record cannot be shown", "reason", "connector")
		h.unavailable(w, "health")
		return
	}
	ai, ok := healthAI(hl)
	if !ok {
		h.c.Log.Warn("the failovers cannot be shown", "reason", "failovers")
		h.unavailable(w, "health")
		return
	}
	keys, ok := healthKeys(hl)
	if !ok {
		h.c.Log.Warn("a signing identity cannot be shown", "reason", "key")
		h.unavailable(w, "health")
		return
	}
	ks := map[string]any{"on": sh.KillSwitchOn, "since": nil, "scoped_brakes": sh.ScopedBrakes}
	if sh.KillSwitchOn && sh.KillSince != nil {
		ks["since"] = string(stamp(*sh.KillSince))
	}
	sections := map[string]any{
		"connectors": connectors, "ai_providers": ai, "keys": keys,
		"voice_providers":     noSourceSection("health.voice_providers", healthTitleVoice, defVoice, healthVoice),
		"delivery_channels":   noSourceSection("health.delivery_channels", healthTitleDelivery, defDelivery, healthDelivery),
		"record_verification": noSourceSection("health.record_verification", healthTitleVerify, defVerification, healthVerification),
		"anchoring":           noSourceSection("health.anchoring", healthTitleAnchoring, defAnchoring, healthAnchoring),
		"alerts":              noSourceSection("health.alerts", healthTitleAlerts, defAlerts, healthAlerts),
	}
	body := map[string]any{"schema_version": "1.0", "as_of": string(stamp(hl.AsOf)), "list_version": listVersion([]map[string]any{sections}), "kill_switch": ks}
	for k, v := range sections {
		body[k] = v
	}
	h.send(w, http.StatusOK, body, &contracts.ConsoleHealthV1{})
}

func healthConnectors(hl read.Health) (map[string]any, bool) {
	items := make([]map[string]any, 0, len(hl.Connectors))
	for _, c := range hl.Connectors {
		conn, okC := c.Connector, validLabel(c.Connector) // the tenant's own id of the connector, as the capabilities screen shows it
		cmd, okM := words(c.Command, false)
		if !okC || !okM || (c.Tier != "A" && c.Tier != "B" && c.Tier != "C") || !c.ValidUntil.After(c.QualifiedAt) {
			return nil, false
		}
		qualification := "EXPIRED"
		if hl.AsOf.Before(c.ValidUntil) { // the tier gate's own rule (modegate: Now().Before(validUntil))
			qualification = "QUALIFIED"
		}
		items = append(items, map[string]any{"connector_label": conn, "command_label": cmd, "tier": c.Tier, "qualification": qualification, "qualified_at": string(stamp(c.QualifiedAt)), "valid_until": string(stamp(c.ValidUntil))})
	}
	status, text := "SHOWN", healthConnectorsText
	if len(items) == 0 {
		status, text = "NO_DATA", healthConnectorsNone
	}
	ack := map[string]any{"status": "NO_DATA", "at": nil, "text": healthAckNone}
	if hl.Acknowledged != nil {
		ack = map[string]any{"status": "SHOWN", "at": string(stamp(*hl.Acknowledged)), "text": healthAckText}
	}
	return map[string]any{"metric_id": "health.connectors", "title": healthTitleConnectors, "definition": defConnectors, "status": status, "source": sourceStored, "text": text, "items": items,
		"circuit": noSourceNote(healthCircuit), "last_acknowledged": ack}, true
}

func healthAI(hl read.Health) (map[string]any, bool) {
	f := map[string]any{"status": "NO_DATA", "source": sourceStored, "recorded_total": nil, "latest_at": nil, "text": healthFailoverNone}
	if hl.Failovers != nil {
		if hl.Failovers.Total < 1 || hl.Failovers.Latest.IsZero() {
			return nil, false // a count of zero is "no data", never a shown value
		}
		f = map[string]any{"status": "SHOWN", "source": sourceStored, "recorded_total": hl.Failovers.Total, "latest_at": string(stamp(hl.Failovers.Latest)), "text": healthFailoverText}
	}
	return map[string]any{"metric_id": "health.ai_providers", "title": healthTitleAI, "definition": defAIProviders, "availability": noSourceNote(healthAvailability), "failovers": f}, true
}

func healthKeys(hl read.Health) (map[string]any, bool) {
	items := make([]map[string]any, 0, len(hl.Keys))
	for _, k := range hl.Keys {
		id, ok := words(k.Identity, true)
		if !ok || k.Retired < 0 || k.Revoked < 0 {
			return nil, false
		}
		it := map[string]any{"identity_label": id, "state": "NO_ACTIVE_KEY", "active_since": nil, "age": nil, "retired": k.Retired, "revoked": k.Revoked}
		if k.ActiveSince != nil {
			age := max(hl.AsOf.Sub(*k.ActiveSince), 0)
			it["state"], it["active_since"] = "ACTIVE", string(stamp(*k.ActiveSince))
			it["age"] = map[string]any{"seconds": int64(age / time.Second), "text": ageText(age)}
		}
		items = append(items, it)
	}
	status, text := "SHOWN", healthKeysText
	if len(items) == 0 {
		status, text = "NO_DATA", healthKeysNone
	}
	return map[string]any{"metric_id": "health.key_status", "title": healthTitleKeys, "definition": defKeys, "status": status, "source": sourceStored, "text": text, "items": items,
		"other_keys": noSourceNote(healthOtherKeys)}, true
}
