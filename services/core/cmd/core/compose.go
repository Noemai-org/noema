package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/events"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/inputgateway"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	admissionsport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/admissions"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/platform/redaction"
	"github.com/Noemai-org/noema/services/core/record/admission"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// compose.go is the composition root of the G1 slice (EDG-01 slice 3c). It is the only place that plugs the components other tasks build into the orchestrator,
// and the only file that does: the people who build a component give a constructor, and the Engineering Lead plugs it in here (the Architect's order of 11 Nov).
// It holds no product logic. A component that is missing means no composition and a /readyz that names every one that is, so the process never serves half a slice.

// Components is everything the slice needs. Each field is built by another task and handed in:
//   - Ports.Interpreter: the model service client (UND), behind the input gateway;
//   - Ports.Evidence: the Evidence Layer over the stand-in read port (EVD-01, ENV-04, noema#441);
//   - Ports.Trust: the Trust gate and the Decision Record writer (TRU-05, noema#237);
//   - Ports.Explainer: the template explanation renderer (EXP-01);
//   - Ports.Recorder: the Record-backed recorder of state changes (STM-01 slice 2);
//   - Ports.Admissions: the Record read that confirms a turn's INPUT_RECEIVED event (A161; a read as the session's tenant, STM-01 slice 2);
//   - Records: the Record reader, one pool per tenant, each connecting as that tenant's record_read login (REC-03, DEBT-04); the reconstruction route is mounted only
//     with it;
//   - the protected /v1 handler is not a field: buildAPI makes it from the session settings of the environment (EDG-01 slice 3b, edge.Load) and compose takes it as an argument.
type Components struct {
	Ports   orchestrator.Ports
	Records reconstruct.TenantDBs
	// SigningOutage is the signing-outage tracker for each tenant (SEC-24, A2401); nil when its settings are not given, and then no writer reports an outage. It is not a component /readyz names:
	// the core serves without it, as it did before it existed.
	SigningOutage *signingOutagePort
	// Obs is the process's metrics, kept for the surfaces that build a Record appender after the components (the Input Gateway; SEC-24). Nil observes and reports nothing.
	Obs *obsMetrics
	// Gateway is the Input Gateway (UND-02); POST /v1/conversations is mounted only with it.
	Gateway *inputgateway.Gateway
	// Investigations reads the caller's own investigation (the read-only store method of A243); GET /v1/investigations/{id} is mounted only with it.
	Investigations InvestigationReader
	// ServedTenants is every tenant this deployment serves, as the session settings name them (NOEMA_SESSION_TENANTS). It is not a component: the Record reader is checked against
	// it, and a served tenant with no Record login makes /readyz name "record logins" (A434).
	ServedTenants []string
	// TrustLogins is the per-tenant Trust logins of the one shared set (A643), kept so recovery's reader reads the ALLOW decision as Trust's own login. Nil when Trust is not wired.
	TrustLogins map[string]*pgxpool.Pool
	// trustRecordSigner is the core-trust Record ring the Trust wiring built, kept for the exposure sweep (GW1). Nil when the wiring built none.
	trustRecordSigner chain.Signer
	// PackSets is the pack set of each tenant (A1174), read for its bound locale; nil without a pack set.
	PackSets map[string]packset.Set
	// EvidenceRead is the candidate read of the served tenant, answered to the model service's Evidence link on the internal listener (internal_listener.go); nil when the read is not wired.
	EvidenceRead evidenceReader
	// PolicyFacts is the fact source of Trust's policies, for the worker's runnable question (A1047). Nil when Trust's inputs are not wired.
	PolicyFacts intakeadapters.FactSource
	// packRoutes and packFacts are the router of the tenants' pack sets and the policy fact source of each pack (by pack_ref), for the worker's runnable question of a node of a pack other
	// than the single one (GW1, A1359). Nil without a pack set.
	packRoutes *packRouter
	heldSlots  *heldSlots // Trust's view of the effect slots, plugged when the Execution side exists (EXE-05)
	packFacts  map[string]intakeadapters.FactSource
	// ownCapability is the node's own write as Trust reads it for each tenant (A1390), for Mode 2's builder (A2250). Nil when Trust is not wired: none is answered.
	ownCapability ownCapabilityOf
	// PolicyDocuments are the policy versions of the loaded packs, for the control references the reconstruction shows beside an applied rule (PCK-06, A1958). Not a component; nil without a pack.
	PolicyDocuments []reconstruct.PolicyDocument
	// AccessLog is where the RECORD_ACCESSED lines of Record reads go (REQ-AUD-003). It is required whenever Records is set: a Record reader that logs nothing is a startup error.
	AccessLog *slog.Logger
	// TrustUnbuilt names the Trust adapters that are not yet built when Trust is configured but cannot be plugged (the named, expected gaps of UnbuiltAdaptersError). It is not a
	// component: /readyz names each after "trust" as "trust.<Name>" (fixed text, no value). Empty when Trust is built or not asked for.
	TrustUnbuilt []string
	// Confirmations is the confirmation route's ports (POST /v1/confirmations/{confirmation_request_id}, A341, noema#754); the route is mounted only with it.
	Confirmations *confirmationRouteConfig
	// ApprovalPacket is the approver's packet route (GET /v1/confirmations/{confirmation_request_id}/packet, A900, A1336); mounted only with it, which needs the pack's packet labels.
	ApprovalPacket *approvalPacketRouteConfig
	// Messages is the answer route (POST /v1/conversations/{conversation_ref}/messages, AMB-03); the route is mounted only with it.
	Messages *messagesRouteConfig
	// EventLabels are the pack's own labels the events feed words a confirmation card with (A1573); none when no pack gives them, and then the feed emits no card.
	EventLabels packLabels
	// eventQuestions is what the events feed shows an open question with (EDG-02); nil where Trust is not composed, and then the feed emits no question.
	eventQuestions *eventQuestions
	// Events is the events route (GET /v1/conversations/{conversation_ref}/events, EDG-02); the route is mounted only with it.
	Events *events.Handler
	// Understanding is what buildUnderstanding made, for the later Trust and Evidence wiring (RuleSet, Mapping, PackRef, SealTimeout). It is not a component: Ports.Interpreter is the one
	// /readyz names. Zero while the Interpreter is not built.
	Understanding UnderstandingParts
	// UnderstandingUnbuilt names the Understanding settings that are missing when some are given (A486): /readyz names each after "interpreter" as "interpreter: NAME missing" (fixed text,
	// no value). Not a component; empty when the Interpreter is built or none of its settings is given.
	UnderstandingUnbuilt []string
	// EvidenceUnbuilt names the Evidence adapter settings that are missing when some are given (A1000): /readyz names each after "evidence" as "evidence: NAME missing" (fixed text).
	EvidenceUnbuilt []string
	// EvidenceSettings are the slot, resource kind and source roles of the Evidence adapter, kept for its composition (A1000); nil unless all five are given.
	EvidenceSettings *evidenceAdapterSettings
	// InjectionFailures counts noema_injection_record_failures_total (A704): a flagged payload whose Record event failed. It is not a component, and is nil while the injection screen is
	// not built (a limit or the pack's patterns are missing, a named gap of the Trust adapters that read the screen).
	InjectionFailures *recordFailureCounter
	// UnopenableHandoffs counts noema_handoff_not_openable_total (EXE-18, A2121): the handoffs that nobody can open. Not a component.
	UnopenableHandoffs *unopenableHandoffs
	// OutcomeWatch is the sweep loop of the post-remedy watch, the REQ-VER-004 fallback of the Temporal timer (STM-01, A1191); it is required, and nil until it can be built whole.
	OutcomeWatch *outcomeWatch
	// OutcomeWatchUnbuilt names the Outcome watch settings that are missing (A1191): /readyz names each after "outcome watch" as "outcome watch: NAME missing" (fixed text, no value). Not a
	// component; empty when all four are given.
	OutcomeWatchUnbuilt []string
	// Proposals is the Mode 2 agent API (POST /v1/proposals, GET /v1/proposals/{proposal_id}; BEN-39 P6, A1679), its own agent authentication included. The two
	// routes are always mounted with the edge; without it they refuse every request (Mode 2 off, A1499). Not a readiness component: Mode 2 is off by default.
	Proposals http.Handler
	// ConfirmationsUnbuilt names the key settings the confirmation route is missing (A2276): /readyz names each after "confirmation route" as "confirmation route: NAME missing" (fixed text, no value).
	// Not a component.
	ConfirmationsUnbuilt []string
}

// Env is the process's configuration source, injected so that tests do not touch the real environment. Nothing read through it has a default (AGENT-16).
type Env struct {
	Getenv   func(string) string
	ReadFile func(string) ([]byte, error)
	ReadDir  func(string) ([]os.DirEntry, error)
}

// App is the composed slice. Today it holds the runner; the HTTP handlers that sit behind the protected API are added in buildAPI as they are built.
type App struct {
	Runner *orchestrator.Runner
}

// rolesAudit may read a reconstruction: audit only (PERD 39.4; A110, DEC-2026-11-08: "ops has no path to them"; ruling A20: audit reads only through the tenant-bound Record
// read functions). Widening it needs a decision record that names the class and the tenant rule.
var rolesAudit = []session.Role{session.RoleAudit}

// apiRoutes is the route table of the public API: each route with the roles that may call it. A route exists only when the component behind it does.
func apiRoutes(c Components, ids session.IDs) []edge.Route {
	var routes []edge.Route
	if c.Gateway != nil {
		routes = append(routes, edge.Route{Pattern: inputgateway.Route, Roles: rolesEndUser, Handler: startConversation(c.Gateway.Handler(gatewayIdentity))})
	}
	if c.Investigations != nil {
		routes = append(routes, investigationRoute(c.Investigations))
	}
	if c.Confirmations != nil {
		cfg := *c.Confirmations
		if cfg.Logger == nil {
			cfg.Logger = c.AccessLog // the one redacted process logger (redactedLog); a route with its own logger keeps it
		}
		routes = append(routes, confirmationRoute(cfg))
	}
	if c.ApprovalPacket != nil {
		routes = append(routes, approvalPacketRoute(*c.ApprovalPacket))
	}
	if c.Events != nil {
		routes = append(routes, edge.Route{Pattern: events.Route, Roles: rolesEndUser, Handler: c.Events})
	}
	if c.Messages != nil {
		routes = append(routes, messagesRoute(*c.Messages))
	}
	if c.Records != nil {
		routes = append(routes, edge.Route{
			Pattern: reconstruct.Route,
			Roles:   rolesAudit,
			Handler: &reconstruct.Handler{DBs: c.Records, Auth: reconstruct.SessionAuthorizer{}, IDs: ids, Log: c.AccessLog, Policies: c.PolicyDocuments},
		})
	}
	return routes
}

// buildAPI makes the protected /v1 handler (EDG-01 slice 3b): the verified session, the role gate of each route (deny by default) and the identity-free body guard, then the
// route's handler. It returns nil and no error when none of the session settings is given, and the core then serves health only; with some of them, or any wrong, it returns
// an error and the process does not start. A Record reader without session settings is an error too: its route would be unreachable. Routes are mounted only for the
// components that exist.
func buildAPI(c Components, e Env, clk clock.Clock, ids session.IDs) (http.Handler, error) {
	if c.Records != nil && c.AccessLog == nil {
		return nil, errors.New("the Record reader is configured without an access logger: its reads would not be logged (REQ-AUD-003)")
	}
	if c.Confirmations != nil && c.AccessLog == nil {
		return nil, errors.New("the confirmation route is configured without a logger: its refusals would not be logged (A341, AGENT-13)")
	}
	routes := apiRoutes(c, ids)
	routes = append(append([]edge.Route(nil), routes...), proposalRoutes(c, ids)...) // the agent routes exist whenever the edge does, and refuse until Mode 2 is composed (A1679)
	idp, err := buildIDP(e, clk)                                                     // A2029: the enterprise provider's adapter is the session Authenticator when its settings are all given
	if err != nil {
		return nil, fmt.Errorf("session configuration: %w", err)
	}
	var h http.Handler
	refusals := edge.WithPrincipalRefusals(principalRefusalSink(c), clk) // A2135: a sign-in for a principal whose id holds a colon is refused, and recorded where Trust's logins exist
	if idp != nil {
		h, err = edge.LoadWith(e.Getenv, ids, routes, idp, refusals)
	} else {
		h, err = edge.Load(e.Getenv, e.ReadFile, clk, ids, routes, refusals)
	}
	if err != nil {
		return nil, fmt.Errorf("session configuration: %w", err)
	}
	if h == nil && len(routes) > 0 {
		return nil, errors.New("the Record reader is configured but the session settings are not: its route would be unreachable")
	}
	return h, nil
}

// missing names every component the composition does not have, in the one order of the table below (the ports first, then the rest), or nil when none is missing. It is the
// only place that says what a complete slice is: compose refuses and /readyz is not green exactly when it returns a name, and every field of Components has a line here (a
// test fails for a field without one). A component is one line, so a lane that plugs in a new adapter adds one.
func missing(c Components, api http.Handler) []string {
	parts := []struct {
		name  string
		built bool
	}{
		{"interpreter", c.Ports.Interpreter != nil},
		{"evidence", c.Ports.Evidence != nil},
		{"trust", c.Ports.Trust != nil},
		{"explainer", c.Ports.Explainer != nil},
		{"recorder", c.Ports.Recorder != nil},
		{"admissions", c.Ports.Admissions != nil},
		{"investigations", c.Investigations != nil},
		{"edge chain", api != nil},
		{"record reader", c.Records != nil},
		{"record logins", recordLoginsPresent(c)},
		{"input gateway", c.Gateway != nil},
		{"confirmation route", c.Confirmations != nil},
		{"events route", c.Events != nil},
		{"messages route", c.Messages != nil},
		{"evidence read", c.EvidenceRead != nil},
		{"outcome watch", c.OutcomeWatch != nil},
	}
	var names []string
	for _, p := range parts {
		if p.built {
			continue
		}
		names = append(names, p.name)
		if p.name == "interpreter" {
			for _, n := range c.UnderstandingUnbuilt {
				names = append(names, "interpreter: "+n+" missing")
			}
		}
		if p.name == "evidence" {
			for _, n := range c.EvidenceUnbuilt {
				names = append(names, "evidence: "+n+" missing")
			}
		}
		if p.name == "confirmation route" {
			for _, n := range c.ConfirmationsUnbuilt {
				names = append(names, "confirmation route: "+n+" missing")
			}
		}
		if p.name == "outcome watch" {
			for _, n := range c.OutcomeWatchUnbuilt {
				names = append(names, "outcome watch: "+n+" missing")
			}
		}
		if p.name == "trust" {
			for _, n := range c.TrustUnbuilt {
				names = append(names, "trust."+n)
			}
		}
	}
	return names
}

// recordLoginsPresent is false when the deployment serves a tenant that the Record reader has no login for (A434, DEC-2026-11-20-architect-rulings-a358-a453: a deployment defect,
// so /readyz is not green). It asks the reader what the reconstruction handler asks it, For, so the two cannot disagree; For dials nothing. With no reader there is nothing to
// check here: "record reader" names that. Nothing about the tenant is returned: the name is fixed.
func recordLoginsPresent(c Components) bool {
	if c.Records == nil {
		return true
	}
	for _, tenant := range c.ServedTenants {
		if db, err := c.Records.For(tenant); err != nil || db == nil {
			return false
		}
	}
	return true
}

// servedTenants is the tenants the one source of sessions names, split as edge.Load splits them: NOEMA_SESSION_TENANTS for the synthetic session verifier, NOEMA_IDP_TENANTS for the identity provider
// (a deployment has one source, so at most one of them is set; the provider's builder refuses both, A2022). Unset means none are served.
func servedTenants(env Env) []string {
	v := env.Getenv(edge.EnvTenants)
	if v == "" {
		v = env.Getenv(EnvIdpTenants)
	}
	if v == "" {
		return nil
	}
	return strings.Split(v, ",")
}

// notConfigured is the sentence of a refusal and of /readyz for the names missing returned: the names and nothing else, never a setting's value, a path or a driver's text.
func notConfigured(names []string) string {
	return "not configured: " + strings.Join(names, ", ")
}

// compose builds the runner from the real transition table, or refuses when a component is missing.
func compose(c Components, api http.Handler) (*App, error) {
	if names := missing(c, api); len(names) > 0 {
		return nil, fmt.Errorf("compose: %s", notConfigured(names))
	}
	tab, err := orchestrator.LoadTable()
	if err != nil {
		return nil, fmt.Errorf("compose: the transition table: %w", err)
	}
	r, err := orchestrator.NewRunner(&orchestrator.Machine{Table: tab}, c.Ports)
	if err != nil {
		return nil, fmt.Errorf("compose: %w", err)
	}
	return &App{Runner: r}, nil
}

// composeReadiness is the /readyz check for a composition: ready only when compose would succeed, and otherwise it names every component that is missing.
func composeReadiness(c Components, api http.Handler) readiness {
	return func() (bool, string) {
		if names := missing(c, api); len(names) > 0 {
			return false, notConfigured(names)
		}
		return true, ""
	}
}

// redactedLog is the access log: the process logger behind the mandatory redactor (REQ-SEC-003, AGENT-13, ruling A154), so that a RECORD_ACCESSED line never carries a digit run of
// more than four, whatever a caller wrote in the correlation it asked for. A nil logger stays nil: a Record reader with no access log is a startup error (buildAPI).
func redactedLog(l *slog.Logger) *slog.Logger {
	if l == nil {
		return nil
	}
	return slog.New(redaction.New().Handler(l.Handler()))
}

// buildComponents builds what main composes, in one place, and returns it with one function that closes every pool opened (safe to call more than once, and returned with an error
// too). Only adapters that are merged are plugged in: the Record reader, the Admissions port over it (one reader, so a turn's input is confirmed as the session's tenant) and the
// orchestrator's Recorder and, over the same per-tenant stores, the investigation reader (A243), which needs NOEMA_READ_TIMEOUT_MS as well (A319). With none of the settings there is nothing and no error; any setting that cannot be applied is an error that names it and leaves no pool open. The ports
// whose adapters are not built stay nil, so /readyz names them (missing). Nothing is dialled here.
func buildComponents(ctx context.Context, env Env, clk clock.Clock, ids chain.IDSource, logger *slog.Logger) (Components, func(), error) {
	c, _, closer, err := buildComponentsWith(ctx, env, clk, ids, logger, productionDeps())
	return c, closer, err
}

// buildComponentsWith is buildComponents with its seams, and it also returns the Trust parts the write path needs later (the Bindings, the grant keys, the intake service). Trust is
// built here, once, with buildTrust, and only when one of the Trust settings is given (trustRequested): with none there is nothing and no error, and /readyz names "trust"; with
// any, buildTrust requires the rest and names the one that is missing (A330, AGENT-16). When the adapters are not yet built (UnbuiltAdaptersError) Trust is not plugged and is no error:
// the settings are still checked, and /readyz names "trust" and each adapter (Components.TrustUnbuilt). The grant keys are loaded by buildTrust from NOEMA_GRANT_KEY_DIR and nowhere else (INV-29).
func buildComponentsWith(ctx context.Context, env Env, clk clock.Clock, ids chain.IDSource, logger *slog.Logger, d composeDeps) (Components, TrustParts, func(), error) {
	var closers []func()
	closeAll := func() {
		for i := len(closers) - 1; i >= 0; i-- {
			closers[i]()
		}
	}
	records, closeRecords, err := buildRecordReader(ctx, env)
	if err != nil {
		return Components{}, TrustParts{}, closeAll, err
	}
	closers = append(closers, closeRecords)
	recorder, closeRecorder, err := buildRecorder(ctx, env, clk, ids, records, d.Obs)
	if err != nil {
		closeAll()
		return Components{}, TrustParts{}, closeAll, err
	}
	closers = append(closers, closeRecorder)
	// SEC-24, A2401: the signing-outage tracker, one for each tenant, signed with the orchestrator's key. Built before any writer, so that every writer is given its port.
	var outageSigner chain.Signer
	if recorder != nil {
		outageSigner = recorder.signer
	}
	outagePort, closeOutage, err := buildSigningOutage(ctx, env, clk, ids, outageSigner)
	if err != nil {
		closeAll()
		return Components{}, TrustParts{}, closeAll, err
	}
	closers = append(closers, closeOutage)
	if outagePort != nil && d.Obs != nil {
		d.Obs.setOutage(outagePort)
	}
	c := Components{Obs: d.Obs, SigningOutage: outagePort, Records: records, ServedTenants: servedTenants(env), AccessLog: redactedLog(logger)}
	if records != nil {
		c.Ports.Admissions = admissionsport.Port{Reader: &admission.Reader{DBs: records}}
	}
	if recorder != nil {
		reader, err := buildInvestigationReader(env, recorder) // reads over the same per-tenant orchestrator logins; the bound is NOEMA_READ_TIMEOUT_MS (A243, A319, noema#715)
		if err != nil {
			closeAll()
			return Components{}, TrustParts{}, closeAll, err
		}
		c.Ports.Recorder = recorder
		if c.Investigations, err = withAnswers(env, reader, records); err != nil {
			closeAll()
			return Components{}, TrustParts{}, closeAll, err
		}
	}
	// The Understanding half (A506, A512): built when its settings are complete, a named gap when some are missing (A486), fatal when one that is present is invalid (A469).
	if und, gap, err := composeUnderstanding(env, clk, recorder, c.Ports.Admissions, d.Obs.compilerWrap()); err != nil {
		closeAll()
		return Components{}, TrustParts{}, closeAll, err
	} else if und.Interpreter != nil {
		und.Interpreter = reportStalledTurns(und.Interpreter, logger)
		c.Understanding, c.Ports.Interpreter = und, d.Obs.interpreter(und.Interpreter) // OBS-06: the intent compile stage; the hop is timed inside und by the compiler wrap
	} else {
		c.UnderstandingUnbuilt = gap
	}
	// A1000: the Evidence adapter's slot, resource kind and source roles. Some but not all is a named gap; a present one of a wrong shape stops the process.
	if es, gap, err := buildEvidenceAdapterSettings(env.Getenv); err != nil {
		closeAll()
		return Components{}, TrustParts{}, closeAll, err
	} else {
		c.EvidenceSettings, c.EvidenceUnbuilt = es, gap
	}
	// A612: a pack whose trust limits are not exactly trust-limits.v3 starts nothing; there is no default.
	if err := checkPackLimits(env); err != nil {
		closeAll()
		return Components{}, TrustParts{}, closeAll, err
	}
	// A704: the injection screen of the payload reader. An absent limit is a named gap, an invalid one stops the process; no Record port is wired here (nil).
	evRec, closeEvRec, err := buildEvidenceRecorder(ctx, env, clk, ids, d.Obs)
	if err != nil {
		closeAll()
		return Components{}, TrustParts{}, closeAll, err
	}
	if closeEvRec != nil {
		closers = append(closers, closeEvRec)
	}
	// A1191: the Outcome watch's four settings are required with no default; an absent one is a named gap, an invalid one stops the process.
	if gap, err := checkOutcomeWatch(env); err != nil {
		closeAll()
		return Components{}, TrustParts{}, closeAll, err
	} else {
		c.OutcomeWatchUnbuilt = gap
	}
	screen, err := buildInjectionScreen(env, d.Verified, c.AccessLog, evRec)
	if err != nil {
		closeAll()
		return Components{}, TrustParts{}, closeAll, err
	}
	c.InjectionFailures = screen.Failures
	c.UnopenableHandoffs = &unopenableHandoffs{log: c.AccessLog}
	var parts TrustParts
	var clar clarificationsIn        // what the composed Trust records its questions with; the answers read the same (AMB-03)
	var ev evidenceFromTrust         // what the Trust wiring leaves for the Evidence adapter (A1022)
	var approvalSigner grants.Signer // Trust's signer, for the evidence of an approval (TRU-15)
	if trustRequested(env) {
		if d.TrustAdapters == nil {
			closeAll()
			return Components{}, TrustParts{}, closeAll, errors.New("cmd/core: the Trust adapters are not configured")
		}
		adapters, err := d.TrustAdapters(env, records, clk)
		var unbuilt *UnbuiltAdaptersError
		switch {
		case errors.As(err, &unbuilt) && len(unbuilt.Names) > 0:
			// A named, expected gap (interim, relayed, not yet committed: EL's decision of 20 Nov, with A445): the process starts, Trust is not plugged (the orchestrator's Trust
			// stays the one that refuses) and /readyz names it. The settings are still checked: an invalid one stops the process whether or not Trust can be plugged yet.
			timeout, signer, err := trustSettings(env, records, d.LoadKeys)
			if err != nil {
				closeAll()
				return Components{}, TrustParts{}, closeAll, err
			}
			c.TrustUnbuilt, approvalSigner = unbuilt.Names, signer
			if d.WireTrust == nil || d.Pack == nil {
				break
			}
			// The final composition (A643): the Trust inputs and the decisions are built over the ONE verified pack and the ONE set of Trust logins, and what is still missing is named.
			logins, closeLogins, err := loginPools(ctx, env, EnvTrustDSNDir)
			if err != nil {
				closeAll()
				return Components{}, TrustParts{}, closeAll, err
			}
			closers = append(closers, closeLogins)
			c.TrustLogins = logins // the one shared set, kept for recovery's reader (A696)
			if err := buildConfirmationRoute(ctx, env, clk, ids, logins, logger, d.StandingStart, d.RouteStart, d.Obs, &c); err != nil {
				closeAll()
				return Components{}, TrustParts{}, closeAll, err
			}
			pack, err := d.Pack(env) // the same memoized answer the adapter source got: never a second read of the pack
			if err != nil && !errors.Is(err, errPackNotConfigured) {
				closeAll()
				return Components{}, TrustParts{}, closeAll, fmt.Errorf("cmd/core: the pack: %w", err)
			}
			var verified packload.Pack // the one verified load the pack above was built from, with the files the manifest pins (A722)
			if d.Verified != nil {
				if verified, err = d.Verified(env); err != nil && !errors.Is(err, errPackNotConfigured) {
					closeAll()
					return Components{}, TrustParts{}, closeAll, fmt.Errorf("cmd/core: the pack: %w", err)
				}
			}
			reads, readMissing, err := standInReads(env, clk) // A935: Candidates and Ownership read the source Evidence reads; A1402: one per tenant when the deployment lists them
			if err != nil {
				closeAll()
				return Components{}, TrustParts{}, closeAll, err
			}
			wired, err := d.WireTrust(trustWiringIn{Env: env, Clock: clk, Obs: d.Obs, Pack: pack, Verified: verified, RecordReads: c.Records, Tenants: c.ServedTenants, Pools: logins, Signer: signer, Understanding: c.Understanding, Screen: screen.Deps, Unopenable: c.UnopenableHandoffs,
				Read: firstRead(reads), MoreReads: moreReads(reads), ReadMissing: readMissing, ReadReport: reportCandidateReads(logger)})
			if err != nil {
				closeAll()
				return Components{}, TrustParts{}, closeAll, err
			}
			if c.ApprovalPacket, err = buildApprovalPacketRoute(env, logins, verified.PacketLabels); err != nil {
				closeAll()
				return Components{}, TrustParts{}, closeAll, err
			}
			screen.annotate(&wired)
			ev = evidenceFromTrust{Signer: wired.TrustSigner(), Classifier: wired.Classifier(), Logins: logins, Held: wired.heldEvidence(c.Understanding.Packs)}
			c.trustRecordSigner = wired.TrustSigner()
			if pack != nil {
				ev.Pack = pack.PackBytes()
				if ev.Circuits, err = circuitLimitsOf([]*trustpack.Pack{pack}); err != nil { // CAP-01, A1580: the read circuits' limits
					closeAll()
					return Components{}, TrustParts{}, closeAll, err
				}
				reportCircuitLimits(logger, circuitSideReads, []*trustpack.Pack{pack}, ev.Circuits)
			}
			c.PolicyFacts = wired.Inputs.PolicyFacts
			if wired.RoutedInputs != nil {
				c.packRoutes, c.packFacts = wired.RoutedInputs.router, make(map[string]intakeadapters.FactSource, len(wired.RoutedInputs.byRef))
				for ref, in := range wired.RoutedInputs.byRef {
					c.packFacts[ref] = in.PolicyFacts
				}
			}
			c.PackSets = wired.PackSets
			c.ownCapability = ownCapabilityFrom(pack, c.packRoutes) // A2250: Mode 2's builder reads a node's own write as Trust does
			if c.PolicyDocuments, err = heldPolicyDocuments(env, d.Pack, wired.PackSets); err != nil {
				closeAll()
				return Components{}, TrustParts{}, closeAll, err
			}
			if c.EventLabels, err = eventLabelsOf(verified.PacketLabels, wired.PackSets); err != nil { // A1573: the single pack's labels and every pack of every tenant's set
				closeAll()
				return Components{}, TrustParts{}, closeAll, err
			}
			c.EvidenceRead = wired.read.reader
			adapters = wired.fill(adapters)
			if c.TrustUnbuilt = stillUnbuilt(unbuilt.Names, adapters); len(c.TrustUnbuilt) > 0 {
				break
			}
			if err := checkTrustAdapters(adapters); err != nil {
				closeAll()
				return Components{}, TrustParts{}, closeAll, err
			}
			ev.Gate = evidenceGate{Intents: adapters.Intents, Capabilities: adapters.Capabilities, Scope: adapters.Scope} // UND-07: a request Trust refuses at T4 or T5 reads nothing
			if parts, err = buildTrustOver(records, adapters, timeout, signer, logins); err != nil {
				closeAll()
				return Components{}, TrustParts{}, closeAll, err
			}
			if err := composeGovernedGate(pack, logins, timeout, parts.Service, logger); err != nil {
				closeAll()
				return Components{}, TrustParts{}, closeAll, err
			}
			if c.heldSlots, err = newHeldSlots(pack, c.packRoutes, timeout); err != nil {
				closeAll()
				return Components{}, TrustParts{}, closeAll, err
			}
			clar = clarificationsIn{Records: records, Verified: verified, Router: wired.packRoutes(), IDs: ids, Logger: logger, Questions: packQuestions(wordsOfTenants(wired.PackSets, d.Explainer.TemplatesOfSets, nil))}
			if err := composeClarifications(clar, parts.Service); err != nil { // AMB-02
				closeAll()
				return Components{}, TrustParts{}, closeAll, err
			}
			c.eventQuestions = newEventQuestions(eventQuestionsIn{Clock: clk, Logins: logins, Sets: wired.PackSets, Texts: d.Explainer.TemplatesOfSets, Clar: clar, Logger: c.AccessLog}) // EDG-02

			// A2156: where a refusal at T1 with no admitted intent is recorded.
			if parts.Refusals, parts.Trust, err = composeRefusals(refusalsIn{Clock: clk, IDs: ids, Signer: c.trustRecordSigner, Logins: logins, TxTimeout: timeout, Obs: d.Obs, Logger: logger}, parts.Service, parts.Trust); err != nil {
				closeAll()
				return Components{}, TrustParts{}, closeAll, err
			}
			c.Ports.Trust = d.Obs.trust(reportUnrecordedDecisions(parts.Trust, logger)) // OBS-06: the Trust decision stage; the Bindings face is kept
		case err != nil && !errors.As(err, &unbuilt):
			closeAll()
			return Components{}, TrustParts{}, closeAll, err
		default:
			var closeTrust func()
			parts, closeTrust, err = buildTrust(ctx, env, records, adapters, d.LoadKeys)
			if err != nil {
				closeAll()
				return Components{}, TrustParts{}, closeAll, err
			}
			closers = append(closers, closeTrust)
			c.Ports.Trust = d.Obs.trust(reportUnrecordedDecisions(parts.Trust, logger)) // OBS-06: the Trust decision stage; the Bindings face is kept
			// The healthy path builds the confirmation route as well (A798), over the one set of Trust logins buildTrust opened.
			c.TrustLogins, approvalSigner = parts.Logins, parts.Signer
			if len(parts.Logins) > 0 {
				if cerr := buildConfirmationRoute(ctx, env, clk, ids, parts.Logins, logger, d.StandingStart, d.RouteStart, d.Obs, &c); cerr != nil {
					closeAll()
					return Components{}, TrustParts{}, closeAll, cerr
				}
			}
		}
		c.Understanding.Packs.judgeNamesBy(adapters.Ownership) // AMB-01: whichever way Trust was composed
	}
	if c.Confirmations != nil && d.Verified != nil {
		// TRU-15, A1810: the approval-evidence gate is composed over the tenants' pack sets, or over the one verified pack when there are none. No gate (the settings unset) leaves the route refusing every approver approval.
		verified, verr := d.Verified(env)
		if verr != nil && !errors.Is(verr, errPackNotConfigured) {
			closeAll()
			return Components{}, TrustParts{}, closeAll, fmt.Errorf("cmd/core: the pack: %w", verr)
		}
		if err := composeApprovalEvidence(env, clk, verified, c.PackSets, approvalSigner, c.Confirmations); err != nil {
			closeAll()
			return Components{}, TrustParts{}, closeAll, err
		}
	}
	ev.Obs = d.Obs
	if err := composeEvidenceAdapters(env, clk, ids, evRec, ev, &c); err != nil {
		closeAll()
		return Components{}, TrustParts{}, closeAll, err
	}
	if c.Messages, err = buildMessagesRoute(env, clk, clar, parts, recorder, c); err != nil { // AMB-03: after Trust and Evidence, which an answer runs again
		closeAll()
		return Components{}, TrustParts{}, closeAll, err
	}
	return c, parts, closeAll, nil
}

// trustRequested says whether any setting that only Trust uses is given. NOEMA_TRUST_DSN_DIR is not one: the payload reader reads it too, so it alone does not ask for Trust.
func trustRequested(env Env) bool {
	for _, n := range []string{EnvTrustDBTimeout, EnvGrantSigningKeyDir, EnvGrantPublicKeyDir, EnvGrantKeyMaxActive, EnvRetiredGrantKeyDir} { // the retired setting counts: a stack that still names it must be refused, not ignored
		if env.Getenv(n) != "" {
			return true
		}
	}
	return false
}

// composeDeps are the seams of the process composition (STM-01 main): what the production build gets from adapter packages and the real loaders, and what a test replaces.
type composeDeps struct {
	// StandingStart is the start-up check of A1787 (a real tenant in ASSISTED or GOVERNED and no real standing source stops the core). nil is the real check, checkStandingAtStart; only a test whose pools
	// cannot answer replaces it.
	StandingStart standingStartCheck
	// RouteStart is the start-up check of A2136 (a real tenant and no confirmation route stops the core). nil is the real check, checkConfirmationRouteAtStart; only a test whose pool cannot answer replaces it.
	RouteStart routeStartCheck
	// LoadKeys opens Trust's signing keys (trust/custody); LoadVerifier loads what Execution holds of them, the public key directory (SEC-20). Neither is given the other's directory.
	LoadKeys     KeyLoader
	LoadVerifier VerifierLoader
	// LoadQualKeys loads the connector qualification key ring's verifying half (A1024); nil is the write path's named gap.
	LoadQualKeys  QualKeyLoader
	TrustAdapters func(env Env, records reconstruct.TenantDBs, clk clock.Clock) (TrustAdapters, error)
	WorkerDial    func(context.Context, *WorkerConfig) (Connection, error)
	// WorkerRegisters is what is registered on the worker besides the composition's own timer; production gives none.
	WorkerRegisters []func(registry)
	// Pack is the one source of the manifest-verified pack for the whole composition (A548, INV-16): the same call the TrustAdapters source makes, so the pack is loaded and verified once.
	Pack PackSource
	// Verified is the same single load as Pack (A722), with the pinned bytes the injection screen reads: the screen carries this pack and loads none of its own. Nil means the screen has no pack.
	Verified VerifiedSource
	// WireTrust builds the Trust inputs and the decisions over the pack and the shared Trust logins (compose_trust_wiring.go). Nil means the composition builds none of them.
	WireTrust func(trustWiringIn) (trustWired, error)
	// Surfaces are the parts the surfaces lane takes from other tasks (compose_surfaces.go); the zero value names each as a gap.
	Surfaces SurfaceSeams
	// WritePath are the parts of the write path that other lanes still build (A707's Dispatcher and Revalidator, the intent and plan sources, the Outcome verifier); the zero value names each as a gap.
	WritePath writePathSeams
	// Explainer is what the template explainer needs that no merged code supplies yet (compose_explainer.go); the zero value names each as a gap.
	Explainer explainerSeams
	// Obs is the process's metrics (obs_metrics.go, OBS-06): newProcess makes one when none is given, and a nil one (a test of one builder) observes nothing and changes no behaviour.
	Obs *obsMetrics
	// Dependencies lists what the process stands on, for /readyz (readiness_dependencies.go, OBS-05). Nil means none: the composition tests dial nothing. liveDeps sets it for main.
	Dependencies func(Components, *RunningWorker) []dependency
}

// productionDeps is the real build: Trust's signing keys through custody.Open and Execution's verifier through keydir.Load (INV-29, SEC-20) and the Temporal dial of worker_dial.go. The intake adapters other tasks build, and the worker's
// activities, are added here as each merges and never from a fake; until then the Trust adapter source gives only the clock, so a process asked for Trust starts without it and /readyz names each adapter
// it lacks (UnbuiltAdaptersError), and a configured worker without activities is not started (A442). Nothing is dialled here.
func productionDeps() composeDeps {
	verified := memoVerified(loadVerified) // loaded and verified once: the adapter source, the wiring and the injection screen share the one answer (A548, A722, INV-16)
	pack := memoPackSource(packFromVerified(verified))
	return composeDeps{
		LoadKeys:      loadGrantSigner,
		LoadVerifier:  loadGrantVerifier,
		LoadQualKeys:  loadQualificationKeys,
		TrustAdapters: trustAdaptersSource(pack),
		WorkerDial:    dialTemporal,
		Pack:          pack,
		Verified:      verified,
		WireTrust:     wireTrustInputs,
		Explainer:     explainerSeams{Templates: templatesFromVerified(verified), TemplatesOfSets: templatesFromSets, Facts: factsFromVerified(verified)},
	}
}

// EnvInvestigationStartTimeout is how long the dial and the start of the worker may take, in whole milliseconds (A472, interim, relayed, not yet committed). Required once a worker is configured;
// no default in code (A330, AGENT-16).
const EnvInvestigationStartTimeout = "NOEMA_INVESTIGATION_START_TIMEOUT_MS"

// EnvInvestigationRunTimeout is the bound of one investigation run, in whole milliseconds (A477, interim, relayed, not yet committed). The loader only compares it with the activity timeout.
const EnvInvestigationRunTimeout = "NOEMA_INVESTIGATION_RUN_TIMEOUT_MS"

// workerSettings are every setting that asks for a worker. Any one of them present means a worker is wanted; the settings that are then absent are a gap (A486).
var workerSettings = []string{EnvTemporalAddress, EnvTemporalNamespace, EnvTemporalTaskQueue, EnvTemporalActivityTimeout, EnvTemporalTLSCert, EnvTemporalTLSKey, EnvTemporalTLSCA, EnvInvestigationStartTimeout, envWorkerShutdownDrain}

// workerMissing names the worker settings that are missing, in a fixed order, and nothing else (A486, interim, relayed, recorded in docs#216; it replaces the earlier reading that a
// configured worker with a missing setting is fatal). It is empty when no worker setting is present (the plain "worker" gap) and when the set is complete. The three TLS files
// are one set (STM-04): each one that is absent is named.
func workerMissing(env Env) []string {
	found := false
	for _, n := range workerSettings {
		if env.Getenv(n) != "" {
			found = true
		}
	}
	if !found {
		return nil
	}
	var m []string
	for _, n := range []string{EnvTemporalAddress, EnvTemporalNamespace, EnvTemporalTaskQueue, EnvTemporalActivityTimeout, EnvTemporalTLSCA, EnvTemporalTLSCert, EnvTemporalTLSKey, EnvInvestigationStartTimeout, envWorkerShutdownDrain} {
		if env.Getenv(n) == "" {
			m = append(m, n)
		}
	}
	return m
}

// readMillis reads a present setting as a positive whole number of milliseconds. The error names the setting and never its value.
func readMillis(env Env, name string) (time.Duration, error) {
	ms, err := strconv.ParseInt(env.Getenv(name), 10, 64)
	if err != nil || ms <= 0 || ms > int64(1<<31) {
		return 0, fmt.Errorf("%s: a positive whole number of milliseconds is required", name)
	}
	return time.Duration(ms) * time.Millisecond, nil
}

// readStartTimeout reads the bound of the dial and the start of the worker: NOEMA_INVESTIGATION_START_TIMEOUT_MS, required, no default (A472, AGENT-16).
func readStartTimeout(env Env) (time.Duration, error) {
	return readMillis(env, EnvInvestigationStartTimeout)
}

// checkWorkerSettings refuses a present value that is invalid (A469), whatever else is missing: each present setting is checked by LoadWorkerConfig over an environment in which only the
// absent ones are filled with valid placeholders, so that a gap is never an error here and the loader's own checks stay the one place a worker setting is judged. It then refuses an
// activity timeout that is not above the run timeout when both are present, since a live run could be picked up twice (A477).
func checkWorkerSettings(env Env) error {
	filled := map[string]string{EnvTemporalAddress: "placeholder.invalid:1", EnvTemporalNamespace: "placeholder", EnvTemporalTaskQueue: "placeholder", EnvTemporalActivityTimeout: "1", EnvTemporalTLSCA: "placeholder", EnvTemporalTLSCert: "placeholder", EnvTemporalTLSKey: "placeholder"}
	over := env
	over.Getenv = func(n string) string {
		if v := env.Getenv(n); v != "" {
			return v
		}
		return filled[n]
	}
	if _, err := LoadWorkerConfig(over); err != nil {
		return err
	}
	if env.Getenv(EnvInvestigationStartTimeout) != "" {
		if _, err := readStartTimeout(env); err != nil {
			return err
		}
	}
	if env.Getenv(envWorkerShutdownDrain) != "" {
		if _, err := readMillis(env, envWorkerShutdownDrain); err != nil {
			return err
		}
	}
	if env.Getenv(EnvInvestigationRunTimeout) == "" {
		return nil
	}
	run, err := readMillis(env, EnvInvestigationRunTimeout)
	if err != nil {
		return err
	}
	if env.Getenv(EnvTemporalActivityTimeout) == "" {
		return nil
	}
	act, err := readMillis(env, EnvTemporalActivityTimeout)
	if err != nil {
		return err
	}
	if act <= run {
		return fmt.Errorf("%s must be greater than %s", EnvTemporalActivityTimeout, EnvInvestigationRunTimeout)
	}
	return nil
}

// buildComposedWorker starts the Temporal worker through startWorker, with what the composition registers on it (the clarification timer, AMB-05). A worker setting that is missing (A486), or a
// composition with nothing to register, is a gap, not an error: there is no worker, /readyz names it, and the process starts. A present value that is invalid, or an activity timeout not above the
// run timeout, is an error that names the settings and never a value (A469, A477); one that was asked to start and cannot is an error and the process does not run without it (A442). Every activity
// is behind one activityGate (EXE-19): a deadline of the activity timeout on each port call (REQ-EXE-005, AGENT-16), refused once Stop began (AGENT-08) and drained by Stop within
// NOEMA_TEMPORAL_SHUTDOWN_DRAIN_MS (REQ-EXE-006, INV-07). An activities value the gate does not know is refused before a dial.
func buildComposedWorker(ctx context.Context, env Env, d composeDeps, register ...func(registry)) (*RunningWorker, error) {
	if err := checkWorkerSettings(env); err != nil {
		return nil, err
	}
	if len(workerMissing(env)) > 0 {
		return nil, nil
	}
	cfg, err := LoadWorkerConfig(env)
	if err != nil || cfg == nil {
		return nil, err
	}
	timeout, err := readStartTimeout(env)
	if err != nil {
		return nil, err
	}
	register = append(slices.Clip(d.WorkerRegisters), register...)
	if len(register) == 0 {
		return nil, nil
	}
	drain, err := readMillis(env, envWorkerShutdownDrain)
	if err != nil {
		return nil, err
	}
	gate, err := newActivityGate(drain, clock.System{}) // newProcess gives it the process's clock (RunningWorker.plug)
	if err != nil {
		return nil, err
	}
	bound := activityBound{gate, cfg.ActivityTimeout}
	gated, err := gatedRegistrations(bound, register)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	rw, err := startWorker(ctx, cfg, d.WorkerDial, gated...)
	if err != nil {
		return nil, err
	}
	rw.gate = gate
	return rw, nil
}

// Process is the composed core: the redacting logger every component received, the trace attribute filter (the core has no tracer yet; the filter is the one a tracer must use), what
// buildComponentsWith made, the protected API, the handler of the health routes and the API, and the worker. Close stops the worker and closes every pool, safe to call more than once.
type Process struct {
	Logger      *slog.Logger
	TraceFilter func(map[string]string) map[string]string
	Components  Components
	Trust       TrustParts
	API         http.Handler
	Handler     http.Handler
	Worker      *RunningWorker
	Surfaces    *Surfaces
	Close       func()
	stopping    stopState // set when shutdown begins; /readyz reads it (stopping.go)
	// Obs is the process's metrics (OBS-06): main serves its registry on the metrics listener.
	Obs *obsMetrics
	// ExecutionRecovery is the loop that calls the Execution sweeper (A2030); nil until the Execution side is built and both its settings are given.
	ExecutionRecovery *executionRecovery
}

// newProcessLogger makes the one logger of the process: JSON to w through the redactor (SEC-03; REQ-SEC-003, AGENT-13). No message or attribute reaches w with a secret-looking
// value or a digit run longer than four.
func newProcessLogger(w io.Writer) (*slog.Logger, *redaction.Redactor) {
	red := redaction.New()
	return slog.New(red.Handler(slog.NewJSONHandler(w, nil))), red
}

// processReadiness is the /readyz check of the process: the composition's, plus a "worker" line while no worker runs. Liveness of a running worker is the next commit (noema#794).
func processReadiness(c Components, api http.Handler, rw *RunningWorker) readiness {
	return processReadinessGap(c, api, rw, nil)
}

// processReadinessGap is processReadiness with the worker settings that are missing (A486): each is named as "worker: NAME missing", fixed text, never a value. With none, the gap is the
// plain "worker" (nothing configured, or the activities not built).
func processReadinessGap(c Components, api http.Handler, rw *RunningWorker, missingSettings []string) readiness {
	base := composeReadiness(c, api)
	gaps := []string{"worker"}
	if len(missingSettings) > 0 {
		gaps = nil
		for _, n := range missingSettings {
			gaps = append(gaps, "worker: "+n+" missing")
		}
	}
	return func() (bool, string) {
		ok, reason := base()
		switch {
		case rw != nil:
			return ok, reason
		case ok:
			return false, notConfigured(gaps)
		}
		return false, reason + ", " + strings.Join(gaps, ", ")
	}
}

// newProcess composes the process. The Process is never nil: on an error it still holds the logger (the caller logs the error through it) and a Close that releases what was opened.
func newProcess(ctx context.Context, env Env, clk clock.Clock, ids chain.IDSource, sink io.Writer, d composeDeps) (*Process, error) {
	logger, red := newProcessLogger(sink)
	p := &Process{Logger: logger, TraceFilter: red.FilterAttributes, Close: func() {}}
	if d.Obs == nil { // OBS-06: one registry for the process, made before any component so that every call site is given it
		obs, err := newObsMetrics(clk)
		if err != nil {
			return p, err
		}
		d.Obs = obs
	}
	p.Obs = d.Obs
	c, parts, closeComponents, err := buildComponentsWith(ctx, env, clk, ids, logger, d)
	p.Close = closeComponents
	if err != nil {
		return p, err
	}
	ingress, closeIngress, err := buildAgentIngress(ctx, env, clk, ids, recordReadPools(c.Records)) // Mode 2's parts, the seeded agent key list first (A1679, A1674); none without its two settings
	if err != nil {
		closeComponents()
		return p, err
	}
	closeComponents = closeBoth(closeComponents, closeIngress)
	p.Close = closeComponents
	execParts, closeExec, err := buildExecution(ctx, env) // the Execution side's pools and receipt ring (LANE-5 slice 1); none without its four settings
	if err != nil {
		closeExec()
		closeComponents()
		return p, err
	}
	orch, _ := c.Ports.Recorder.(*orchestratorRecorder)
	watch, closeWatch, err := buildOutcomeWatch(ctx, env, clk, ids, execParts, exposureIn{Signer: c.trustRecordSigner, Logins: c.TrustLogins, Refusals: parts.Refusals, Obs: d.Obs}, orch, deliverersOfServed(env, d.Pack, c.PackSets), logger) // A1191, A1323: the Outcome watch from its seven settings
	if err != nil {
		closeExec()
		closeComponents()
		return p, err
	}
	if watch != nil {
		c.OutcomeWatch, c.OutcomeWatchUnbuilt = watch, nil
		closeComponents = closeBoth(closeComponents, closeWatch)
		p.Close = closeComponents
	}
	seams, effects, governedGaps, err := completeGovernedSeamsFor(env, d.Pack, c.PackSets, completeWriteSeams(d.WritePath, execParts)) // the governed capabilities' write, fresh read and effect read, from the pack and the three connector settings (GW1, A1330)
	if err != nil {
		closeExec()
		closeComponents()
		return p, err
	}
	seams, verifierGaps, err := completeVerifierSeam(env, verifierIn{Parts: execParts, Clock: clk, IDs: ids, Pack: d.Pack, Sets: c.PackSets, Effects: effects, Log: c.AccessLog, Obs: d.Obs}, seams) // the Outcome verifier from its required settings (A1046, A1047)
	if err != nil {
		closeExec()
		closeComponents()
		return p, err
	}
	var readers map[string]*pgxpool.Pool
	if len(effects) > 0 && execParts != nil && env.Getenv(EnvRecordReadDSNDir) != "" {
		var closeReaders func()
		readers, closeReaders, err = loginPools(ctx, env, EnvRecordReadDSNDir) // the tenants' record_read logins, for the finding and the slot settle (GW1)
		if err != nil {
			closeExec()
			closeComponents()
			return p, err
		}
		closeComponents = closeBoth(closeComponents, closeReaders)
		p.Close = closeComponents
	}
	seams, outcomeGaps, err := completeGovernedOutcome(env, governedOutcomeIn{Parts: execParts, Clock: clk, IDs: ids, Pack: d.Pack, Sets: c.PackSets, Effects: effects, QualKeys: d.LoadQualKeys, Watch: watch, Readers: readers, Obs: d.Obs}, seams) // the governed write's finding and slot settle (GW1, A1326 gap 8)
	if err != nil {
		closeExec()
		closeComponents()
		return p, err
	}
	wpath, err := buildWritePath(ctx, writePathIn{Env: env, Clock: clk, IDs: ids, Parts: execParts, Components: c, Verifier: d.LoadVerifier, QualKeys: d.LoadQualKeys, Pack: d.Pack, Seams: seams, AgentKeys: agentKeysOf(ingress), Log: c.AccessLog, Obs: d.Obs})
	if err != nil {
		closeExec()
		closeComponents()
		return p, err
	}
	if wpath != nil && wpath.side != nil {
		plugGovernedSlots(parts.Service, wpath.side.Slots)          // A1437: the governed gate reads the action's effect slot over the tenant's own execution login
		plugHeldSlots(parts.Service, c.heldSlots, wpath.side.Slots) // EXE-05: T12 allows no write whose slot an earlier one holds
		// EXE-13: each tenant's tripwire stops before its login closes.
		closeExec = closeBoth(wpath.side.startTripwires(ctx), closeExec)
	}
	surfSeams := surfaceSeamsWith(d.Surfaces, wpath)
	surfSeams.Write = d.Obs.writeSeam(surfSeams.Write) // OBS-06: the Outcome verification stage (the Executor is timed at the Controller, inside the Execution side)
	explainer, explainerGaps, closeExplainer, err := composeExplainer(ctx, env, clk, ids, c, d)
	if err != nil {
		closeExec()
		closeComponents()
		return p, err
	}
	if surfSeams.Explainer == nil && explainer != nil { // only a built explainer: a nil one in the interface would not be nil
		surfSeams.Explainer = explainer
	}
	closeComponents = closeBoth(closeComponents, closeExplainer)
	p.Close = closeComponents
	c, surf, closeSurfaces, err := buildSurfaces(ctx, env, clk, ids, c, surfSeams, logger)
	if err != nil {
		closeSurfaces()
		closeExec()
		closeComponents()
		return p, err
	}
	surf.Gaps = append(surf.Gaps, slices.Concat(governedGaps, verifierGaps, outcomeGaps)...)
	surf.Gaps = append(surf.Gaps, wpath.Gaps()...)
	surf.Gaps = append(surf.Gaps, explainerGaps...)
	closeSurfaces = closeBoth(closeSurfaces, closeExec)
	var side *executionSide
	if wpath != nil {
		side = wpath.side
	}
	execRec, recGaps, closeExecRec, err := buildExecutionRecovery(ctx, env, clk, side, logger) // A2030: the Execution sweeper's caller, from its two required settings
	if err != nil {
		closeSurfaces()
		closeComponents()
		return p, err
	}
	surf.Gaps = append(surf.Gaps, recGaps...)
	closeSurfaces = closeBoth(closeSurfaces, closeExecRec)
	if err := plugRunnable(d, env, c, parts); err != nil {
		closeSurfaces()
		closeComponents()
		return p, err
	}
	timers, more := lapsesOf(c)
	rw, err := buildComposedWorker(ctx, env, d, more...)
	if err != nil {
		closeSurfaces()
		closeComponents()
		return p, err
	}
	rw.plug(clk, logger)
	if c.Proposals, err = modeTwoHandler(ingress, c, surf, env, clk, ids); err != nil {
		logger.Warn("Mode 2 is configured but not composed; the proposal routes refuse every request", "reason", err.Error()) // fixed text, no value
		c.Proposals = nil
	}
	api, err := buildAPI(c, env, clk, ids)
	if err != nil {
		rw.Stop()
		closeSurfaces()
		closeComponents()
		return p, err
	}
	stopObserver, err := startRecordObserver(ctx, env, d.Obs, c, logger) // OBS-06: the scheduled Record observer; an invalid interval stops the process, an absent one leaves the gate NO SOURCE
	if err != nil {
		rw.Stop()
		closeSurfaces()
		closeComponents()
		return p, err
	}
	p.Components, p.Trust, p.Worker, p.API, p.Surfaces = c, parts, rw, api, surf
	p.ExecutionRecovery = execRec
	p.Handler = newMux(p.stopping.readiness(ctx, withLiveDependencies(withSurfaceReadiness(processReadinessGap(c, api, rw, workerMissing(env)), surf), d, c, rw)), api)
	p.Close = closeBoth(p.stopping.begin, closeBoth(timers.Stop, processCloser(rw, surf.Recovery, closeBoth(stopObserver, closeSurfaces), closeComponents)))
	if err := startLapses(ctx, env, timers, rw); err != nil {
		p.Close()
		return p, err
	}
	if surf.Recovery != nil {
		surf.Recovery.Start(ctx)
	}
	surf.Waits.Start(ctx)
	return p, nil
}
