// Package settings reads and checks every setting of the console process (UI-08 slice 1; REQ-UI-003, REQ-SEC-001; AGENT-16, A2022, A2028).
//
// Every setting is required and none has a default: the session lengths, the age of a fresh sign-in, the page sizes, the two live intervals and the bounds are the enterprise's values
// (A2028), and the bench's values are labelled SYNTHETIC. A REAL tenant refuses to start on a missing value, and on values labelled SYNTHETIC. One console process serves one tenant
// (A2028), so the tenant, its class and its identity provider are settings, not data. An error names the setting and never a value or a path.
//
// There is no setting for a signing key, a key directory, a connector or an adapter, and a test lists every name to prove it (the console holds no signing key and reaches no connector).
//
// May import: the standard library.
//
// Must never: supply a default for a required value; put a value or a path in an error; name a key or a connector.
package settings

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The names. Each is required.
const (
	EnvTenantID                = "NOEMA_CONSOLE_TENANT_ID"
	EnvTenantClass             = "NOEMA_CONSOLE_TENANT_CLASS"
	EnvValuesOrigin            = "NOEMA_CONSOLE_VALUES_ORIGIN"
	EnvListenAddr              = "NOEMA_CONSOLE_LISTEN_ADDR"
	EnvTLSCertFile             = "NOEMA_CONSOLE_TLS_CERT_FILE"
	EnvTLSKeyFile              = "NOEMA_CONSOLE_TLS_KEY_FILE"
	EnvDSNFile                 = "NOEMA_CONSOLE_DSN_FILE"
	EnvBundleDir               = "NOEMA_CONSOLE_BUNDLE_DIR"
	EnvOIDCIssuer              = "NOEMA_CONSOLE_OIDC_ISSUER"
	EnvOIDCClientID            = "NOEMA_CONSOLE_OIDC_CLIENT_ID"
	EnvOIDCClientSecretFile    = "NOEMA_CONSOLE_OIDC_CLIENT_SECRET_FILE"
	EnvOIDCRedirectURI         = "NOEMA_CONSOLE_OIDC_REDIRECT_URI"
	EnvOIDCAuthorizeURL        = "NOEMA_CONSOLE_OIDC_AUTHORIZE_URL"
	EnvOIDCTokenURL            = "NOEMA_CONSOLE_OIDC_TOKEN_URL"
	EnvOIDCKeysFile            = "NOEMA_CONSOLE_OIDC_KEYS_FILE"
	EnvOIDCAlg                 = "NOEMA_CONSOLE_OIDC_ALG"
	EnvOIDCGroupsClaim         = "NOEMA_CONSOLE_OIDC_GROUPS_CLAIM"
	EnvOIDCGroupMapFile        = "NOEMA_CONSOLE_OIDC_GROUP_MAP_FILE"
	EnvSessionAbsoluteSeconds  = "NOEMA_CONSOLE_SESSION_ABSOLUTE_SECONDS"
	EnvSessionIdleSeconds      = "NOEMA_CONSOLE_SESSION_IDLE_SECONDS"
	EnvFreshLoginMaxAgeSeconds = "NOEMA_CONSOLE_FRESH_LOGIN_MAX_AGE_SECONDS"
	EnvPendingLoginSeconds     = "NOEMA_CONSOLE_PENDING_LOGIN_SECONDS"
	EnvCredentialMaxLifetime   = "NOEMA_CONSOLE_CREDENTIAL_MAX_LIFETIME_SECONDS"
	EnvClockSkewSeconds        = "NOEMA_CONSOLE_CLOCK_SKEW_SECONDS"
	EnvIdPTimeoutMS            = "NOEMA_CONSOLE_IDP_TIMEOUT_MS"
	EnvDBTimeoutMS             = "NOEMA_CONSOLE_DB_TIMEOUT_MS"
	EnvMaxSessions             = "NOEMA_CONSOLE_MAX_SESSIONS"
	EnvMaxSessionsPerPrincipal = "NOEMA_CONSOLE_MAX_SESSIONS_PER_PRINCIPAL"
	EnvPageSize                = "NOEMA_CONSOLE_PAGE_SIZE"
	EnvPageSizeMax             = "NOEMA_CONSOLE_PAGE_SIZE_MAX"
	EnvActionScanMax           = "NOEMA_CONSOLE_ACTION_SCAN_MAX" // the most rows one request of the actions list reads while it looks for a full page (UI-08 slice 4; the enterprise's value, no default)
	EnvAnalyticsRowsMax        = "NOEMA_CONSOLE_ANALYTICS_ROWS_MAX"
	EnvHeartbeatSeconds        = "NOEMA_CONSOLE_HEARTBEAT_SECONDS"
	EnvRefreshSeconds          = "NOEMA_CONSOLE_REFRESH_SECONDS"
	EnvHeaderTimeoutMS         = "NOEMA_CONSOLE_HEADER_TIMEOUT_MS"
	EnvReadTimeoutMS           = "NOEMA_CONSOLE_READ_TIMEOUT_MS"
	EnvWriteTimeoutMS          = "NOEMA_CONSOLE_WRITE_TIMEOUT_MS"
	EnvIdleTimeoutMS           = "NOEMA_CONSOLE_IDLE_TIMEOUT_MS"
	EnvMaxHeaderBytes          = "NOEMA_CONSOLE_MAX_HEADER_BYTES"

	// The write side (UI-08 slice 2). The console's only way to write is the ops process over mutual TLS: its address, the CA that signed its certificate, the console's own client certificate (a
	// transport identity: it names the backend and never a person, and it is not a Noema signing key), the time one call may take, where an action's sign-in returns, and how long a begun action lives.
	EnvOIDCActionRedirectURI = "NOEMA_CONSOLE_OIDC_ACTION_REDIRECT_URI"
	EnvOpsURL                = "NOEMA_CONSOLE_OPS_URL"
	EnvOpsCAFile             = "NOEMA_CONSOLE_OPS_CA_FILE"
	EnvOpsClientCertFile     = "NOEMA_CONSOLE_OPS_CLIENT_CERT_FILE"
	EnvOpsClientKeyFile      = "NOEMA_CONSOLE_OPS_CLIENT_KEY_FILE"
	EnvOpsTimeoutMS          = "NOEMA_CONSOLE_OPS_TIMEOUT_MS"
	// The core's confirmation route, where an approver's answer goes (UI-08 slice 4). All three are given or none: with none, answering from the console is off.
	EnvCoreURL       = "NOEMA_CONSOLE_CORE_URL"
	EnvCoreCAFile    = "NOEMA_CONSOLE_CORE_CA_FILE"
	EnvCoreTimeoutMS = "NOEMA_CONSOLE_CORE_TIMEOUT_MS"
	// UI-08 slice 3: the pack the page's reason words come from.
	// EnvHeldReasonMax is the most characters of the operator's words on a decision on a held action (UI-08, O9 of docs#485): the enterprise's value, with no default (AGENT-16). It is optional as a whole, as
	// the ops process's own bound is: without it the console serves no hold route; with a value that is not a whole positive number it does not start.
	EnvHeldReasonMax = "NOEMA_CONSOLE_HELD_REASON_MAX"
	// EnvHoldPageSize is how many open holds one page of the operator's list holds (UI-08, R20 of 2 Jan 2027 and the Founder's configuration decision of the same day): the enterprise's value, with no default (AGENT-16). It is
	// optional as a whole, as EnvHeldReasonMax is: without it the console serves no list of holds; with it, it must be a whole positive number (the parse limit is the setting's own, not a policy value).
	EnvHoldPageSize = "NOEMA_CONSOLE_HOLD_PAGE_SIZE"
	// The rest of the list of open holds (R27 of 2 Jan 2027): the largest page a request may ask for (a larger one is refused, never clamped), how long a cursor lives, and the file holding the key that seals the
	// cursors. With the page size they are given together or none, and none has a default.
	EnvHoldPageMax          = "NOEMA_CONSOLE_HOLD_PAGE_MAX"
	EnvHoldCursorTTLSeconds = "NOEMA_CONSOLE_HOLD_CURSOR_TTL_SECONDS"
	EnvHoldCursorKeyFile    = "NOEMA_CONSOLE_HOLD_CURSOR_KEY_FILE"

	EnvPackDir              = "NOEMA_CONSOLE_PACK_DIR"
	EnvPackManifest         = "NOEMA_CONSOLE_PACK_MANIFEST"
	EnvPackMaxBytes         = "NOEMA_CONSOLE_PACK_MAX_BYTES"
	EnvActionPendingSeconds = "NOEMA_CONSOLE_ACTION_PENDING_SECONDS"
	// The three-part fresh-login policy (A2138.2): the age is EnvFreshLoginMaxAgeSeconds; these are the factors the token must name. Both required, no default.
	EnvFreshAllowedAMR    = "NOEMA_CONSOLE_FRESH_LOGIN_ALLOWED_AMR"
	EnvFreshPossessionAMR = "NOEMA_CONSOLE_FRESH_LOGIN_POSSESSION_AMR"
)

// ActionCallbackPath is the one path the identity provider returns to from a sign-in for an action.
const ActionCallbackPath = "/console/v1/actions/callback"

// CallbackPath is the one path the identity provider returns to.
const CallbackPath = "/console/v1/login/callback"

// CredentialCeiling is the longest an identity provider's credential may live and the longest a fresh sign-in may be old: the 15 minutes already ruled for a session token (ruling A1, item 4;
// edge/session.CeilingLifetime). It is a ceiling that a setting stays under, not a default.
const CredentialCeiling = 900 * time.Second

// Class is whether the tenant is REAL or SYNTHETIC.
type Class string

// The two classes (migration 0083).
const (
	Real      Class = "REAL"
	Synthetic Class = "SYNTHETIC"
)

// OIDC is the identity provider's settings.
type OIDC struct {
	Issuer, ClientID, ClientSecretFile, RedirectURI, AuthorizeURL, TokenURL string
	KeysFile, Alg, GroupsClaim, GroupMapFile                                string
	ActionRedirectURI                                                       string
}

// Pack is the pack whose reason catalogue gives the page its words, loaded through the manifest that pins every file.
type Pack struct {
	Dir, Manifest string
	MaxBytes      int64
}

// Settings is every setting, once all are given and valid.
type Settings struct {
	TenantID     string
	Class        Class
	ValuesOrigin string
	ListenAddr   string
	TLSCertFile  string
	TLSKeyFile   string
	DSNFile      string
	BundleDir    string
	OIDC         OIDC
	Pack         Pack

	SessionAbsolute, SessionIdle, FreshLoginMaxAge, PendingLogin time.Duration
	CredentialMaxLifetime, ClockSkew, IdPTimeout, DBTimeout      time.Duration
	MaxSessions, MaxSessionsPerPrincipal                         int
	PageSize, PageSizeMax, ActionScanMax                         int
	AnalyticsRowsMax                                             int // the most rows of one kind that a dashboard or analytics read may hold; a longer window is refused whole (CONSOLE-5)
	HeartbeatSeconds, RefreshSeconds                             int

	HeaderTimeout, ReadTimeout, WriteTimeout, IdleTimeout time.Duration
	MaxHeaderBytes                                        int

	OpsURL, OpsCAFile, OpsClientCertFile, OpsClientKeyFile string
	OpsTimeout, ActionPending                              time.Duration
	CoreURL, CoreCAFile                                    string // empty when answering from the console is off
	CoreTimeout                                            time.Duration
	FreshAllowedAMR, FreshPossessionAMR                    []string
	HeldReasonMax                                          int // 0 when the control on a held action is off
	HoldPageSize                                           int // 0 when the list of open holds is off
	HoldPageMax                                            int
	HoldCursorTTL                                          time.Duration
	HoldCursorKeyFile                                      string
}

var (
	wholeRe  = regexp.MustCompile(`\A[1-9][0-9]{0,8}\z`)
	tenantRe = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	claimRe  = regexp.MustCompile(`\A[A-Za-z0-9_.:/-]{1,64}\z`)
	// manifestRe is a plain relative path, as the pack manifest's own paths are: components of letters, digits, underscore, dot and hyphen, the first of each a letter, digit or underscore.
	manifestRe = regexp.MustCompile(`\A[A-Za-z0-9_][A-Za-z0-9_.-]*(/[A-Za-z0-9_][A-Za-z0-9_.-]*)*\z`)
)

const maxMilliseconds = 600000

// Names is every setting name, in order.
func Names() []string {
	return []string{EnvTenantID, EnvTenantClass, EnvValuesOrigin, EnvListenAddr, EnvTLSCertFile, EnvTLSKeyFile, EnvDSNFile, EnvBundleDir,
		EnvOIDCIssuer, EnvOIDCClientID, EnvOIDCClientSecretFile, EnvOIDCRedirectURI, EnvOIDCAuthorizeURL, EnvOIDCTokenURL, EnvOIDCKeysFile, EnvOIDCAlg, EnvOIDCGroupsClaim, EnvOIDCGroupMapFile,
		EnvSessionAbsoluteSeconds, EnvSessionIdleSeconds, EnvFreshLoginMaxAgeSeconds, EnvPendingLoginSeconds, EnvCredentialMaxLifetime, EnvClockSkewSeconds, EnvIdPTimeoutMS, EnvDBTimeoutMS,
		EnvMaxSessions, EnvMaxSessionsPerPrincipal, EnvPageSize, EnvPageSizeMax, EnvActionScanMax, EnvAnalyticsRowsMax, EnvHeartbeatSeconds, EnvRefreshSeconds,
		EnvHeaderTimeoutMS, EnvReadTimeoutMS, EnvWriteTimeoutMS, EnvIdleTimeoutMS, EnvMaxHeaderBytes,
		EnvOIDCActionRedirectURI, EnvOpsURL, EnvOpsCAFile, EnvOpsClientCertFile, EnvOpsClientKeyFile, EnvOpsTimeoutMS, EnvActionPendingSeconds, EnvPackDir, EnvPackManifest, EnvPackMaxBytes, EnvFreshAllowedAMR, EnvFreshPossessionAMR}
}

// loader collects the first invalid setting by name; it never keeps a value.
type loader struct {
	get  func(string) string
	errs []string
}

func (l *loader) bad(name, why string) { l.errs = append(l.errs, fmt.Sprintf("%s %s", name, why)) }

func (l *loader) whole(name string, max int) int {
	raw := l.get(name)
	n, err := strconv.Atoi(raw)
	if !wholeRe.MatchString(raw) || err != nil || n > max {
		l.bad(name, "must be a whole positive number within its limit")
		return 0
	}
	return n
}

func (l *loader) seconds(name string) time.Duration {
	return time.Duration(l.whole(name, 31536000)) * time.Second
}

func (l *loader) millis(name string) time.Duration {
	return time.Duration(l.whole(name, maxMilliseconds)) * time.Millisecond
}

// Load reads every setting. A setting that is absent is named (all of them, in order); one that is present and invalid is named too. Nothing has a default.
func Load(get func(string) string) (Settings, error) {
	var missing []string
	for _, n := range Names() {
		if get(n) == "" {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		return Settings{}, fmt.Errorf("console: required settings are missing: %s", strings.Join(missing, " "))
	}
	l := &loader{get: get}
	var s Settings
	s.TenantID = get(EnvTenantID)
	if !tenantRe.MatchString(s.TenantID) {
		l.bad(EnvTenantID, "must be a tenant ID")
	}
	switch Class(get(EnvTenantClass)) {
	case Real, Synthetic:
		s.Class = Class(get(EnvTenantClass))
	default:
		l.bad(EnvTenantClass, "must be REAL or SYNTHETIC")
	}
	s.ValuesOrigin = get(EnvValuesOrigin)
	switch s.ValuesOrigin {
	case "SYNTHETIC", "ENTERPRISE":
	default:
		l.bad(EnvValuesOrigin, "must be SYNTHETIC or ENTERPRISE")
	}
	if s.Class == Real && s.ValuesOrigin != "ENTERPRISE" {
		l.bad(EnvValuesOrigin, "must be ENTERPRISE for a REAL tenant: the values of the bench are never used for one")
	}
	s.ListenAddr = get(EnvListenAddr)
	if _, _, err := net.SplitHostPort(s.ListenAddr); err != nil {
		l.bad(EnvListenAddr, "must be host:port")
	}
	s.TLSCertFile, s.TLSKeyFile, s.DSNFile, s.BundleDir = get(EnvTLSCertFile), get(EnvTLSKeyFile), get(EnvDSNFile), get(EnvBundleDir)

	o := &s.OIDC
	o.ClientID, o.ClientSecretFile, o.KeysFile, o.GroupMapFile = get(EnvOIDCClientID), get(EnvOIDCClientSecretFile), get(EnvOIDCKeysFile), get(EnvOIDCGroupMapFile)
	o.Alg = get(EnvOIDCAlg)
	if o.Alg != "ES256" && o.Alg != "RS256" {
		l.bad(EnvOIDCAlg, "must be ES256 or RS256")
	}
	o.GroupsClaim = get(EnvOIDCGroupsClaim)
	if !claimRe.MatchString(o.GroupsClaim) {
		l.bad(EnvOIDCGroupsClaim, "must be a claim name")
	}
	o.Issuer = l.url(EnvOIDCIssuer, s.Class, "")
	o.AuthorizeURL = l.url(EnvOIDCAuthorizeURL, s.Class, "")
	o.TokenURL = l.url(EnvOIDCTokenURL, s.Class, "")
	// the console's own address is served over TLS (the process has no plain listener), so the redirect is https for a SYNTHETIC tenant as for a real one
	o.RedirectURI = l.url(EnvOIDCRedirectURI, Real, CallbackPath)

	s.SessionAbsolute = l.seconds(EnvSessionAbsoluteSeconds)
	s.SessionIdle = l.seconds(EnvSessionIdleSeconds)
	s.FreshLoginMaxAge = l.seconds(EnvFreshLoginMaxAgeSeconds)
	s.PendingLogin = l.seconds(EnvPendingLoginSeconds)
	s.CredentialMaxLifetime = l.seconds(EnvCredentialMaxLifetime)
	s.ClockSkew = l.seconds(EnvClockSkewSeconds)
	s.IdPTimeout = l.millis(EnvIdPTimeoutMS)
	s.DBTimeout = l.millis(EnvDBTimeoutMS)
	s.MaxSessions = l.whole(EnvMaxSessions, 1000000)
	s.MaxSessionsPerPrincipal = l.whole(EnvMaxSessionsPerPrincipal, 1000000)
	s.PageSize = l.whole(EnvPageSize, 100000)
	s.PageSizeMax = l.whole(EnvPageSizeMax, 100000)
	s.ActionScanMax = l.whole(EnvActionScanMax, 1000000)
	s.AnalyticsRowsMax = l.whole(EnvAnalyticsRowsMax, 1000000)
	s.HeartbeatSeconds = l.whole(EnvHeartbeatSeconds, 86400)
	s.RefreshSeconds = l.whole(EnvRefreshSeconds, 86400)
	s.HeaderTimeout = l.millis(EnvHeaderTimeoutMS)
	s.ReadTimeout = l.millis(EnvReadTimeoutMS)
	s.WriteTimeout = l.millis(EnvWriteTimeoutMS)
	s.IdleTimeout = l.millis(EnvIdleTimeoutMS)
	s.MaxHeaderBytes = l.whole(EnvMaxHeaderBytes, 1<<20)
	o.ActionRedirectURI = l.url(EnvOIDCActionRedirectURI, Real, ActionCallbackPath)
	// A2138.3: the action's return address is the exact registered one, compared as text: the console's own origin as written in the login's return address, and the fixed path. No case folding,
	// no trailing slash, no prefix, no wildcard.
	if rr := mustParse(o.RedirectURI); rr != nil {
		if o.RedirectURI != "https://"+rr.Host+CallbackPath {
			l.bad(EnvOIDCRedirectURI, "must be exactly https://host:port"+CallbackPath)
		} else if o.ActionRedirectURI != "https://"+rr.Host+ActionCallbackPath {
			l.bad(EnvOIDCActionRedirectURI, "must be exactly the console's own origin and "+ActionCallbackPath+", character for character")
		}
	}
	s.OpsURL, s.OpsCAFile, s.OpsClientCertFile, s.OpsClientKeyFile = l.opsURL(EnvOpsURL), get(EnvOpsCAFile), get(EnvOpsClientCertFile), get(EnvOpsClientKeyFile)
	s.OpsTimeout = l.millis(EnvOpsTimeoutMS)
	l.core(&s)
	if l.get(EnvHeldReasonMax) != "" {
		s.HeldReasonMax = l.whole(EnvHeldReasonMax, 999999)
	}
	if given := []string{l.get(EnvHoldPageSize), l.get(EnvHoldPageMax), l.get(EnvHoldCursorTTLSeconds), l.get(EnvHoldCursorKeyFile)}; slices.ContainsFunc(given, func(v string) bool { return v != "" }) {
		for i, name := range []string{EnvHoldPageSize, EnvHoldPageMax, EnvHoldCursorTTLSeconds, EnvHoldCursorKeyFile} {
			if given[i] == "" {
				l.bad(name, "is required when any setting of the list of holds is given: the list has no default")
			}
		}
		if slices.Contains(given, "") == false {
			s.HoldPageSize, s.HoldPageMax = l.whole(EnvHoldPageSize, 999999), l.whole(EnvHoldPageMax, 999999)
			s.HoldCursorTTL = l.seconds(EnvHoldCursorTTLSeconds)
			s.HoldCursorKeyFile = given[3]
			if s.HoldPageMax < s.HoldPageSize {
				l.bad(EnvHoldPageMax, "must not be below the page size")
			}
		}
	}
	s.ActionPending = time.Duration(l.whole(EnvActionPendingSeconds, 86400)) * time.Second

	s.Pack = Pack{Dir: get(EnvPackDir), Manifest: get(EnvPackManifest), MaxBytes: int64(l.whole(EnvPackMaxBytes, 1<<30))}
	if !manifestRe.MatchString(s.Pack.Manifest) {
		l.bad(EnvPackManifest, "must be a plain relative path inside the pack directory")
	}

	s.FreshAllowedAMR, s.FreshPossessionAMR = l.factors(EnvFreshAllowedAMR), l.factors(EnvFreshPossessionAMR)
	for _, f := range s.FreshPossessionAMR {
		if !slices.Contains(s.FreshAllowedAMR, f) {
			l.bad(EnvFreshPossessionAMR, "must list only factors that are also allowed")
			break
		}
	}
	if len(l.errs) == 0 { // the relations hold only between valid numbers
		switch {
		case s.SessionIdle > s.SessionAbsolute:
			l.bad(EnvSessionIdleSeconds, "must not exceed the absolute length")
		case s.FreshLoginMaxAge > CredentialCeiling:
			l.bad(EnvFreshLoginMaxAgeSeconds, "must not exceed the 15 minute credential ceiling")
		case s.CredentialMaxLifetime > CredentialCeiling:
			l.bad(EnvCredentialMaxLifetime, "must not exceed the 15 minute credential ceiling")
		case s.ClockSkew >= s.CredentialMaxLifetime:
			l.bad(EnvClockSkewSeconds, "must be below the credential lifetime")
		case s.PageSize > s.PageSizeMax:
			l.bad(EnvPageSize, "must not exceed the page size maximum")
		case s.MaxSessionsPerPrincipal > s.MaxSessions:
			l.bad(EnvMaxSessionsPerPrincipal, "must not exceed the session bound")
		}
	}
	if len(l.errs) > 0 {
		return Settings{}, errors.New("console: invalid settings: " + strings.Join(l.errs, "; "))
	}
	return s, nil
}

// url checks an address setting: absolute, https (http only for a SYNTHETIC tenant on a loopback host), no user information, no fragment, no query for the redirect, and, when wantPath is
// set, exactly that path. It returns the value as given.
func (l *loader) url(name string, class Class, wantPath string) string {
	raw := l.get(name)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" || u.Opaque != "" || (wantPath != "" && (u.RawQuery != "" || u.ForceQuery)) {
		l.bad(name, "must be an absolute address without user information or fragment")
		return raw
	}
	switch u.Scheme {
	case "https":
	case "http":
		if class == Real || !loopback(u.Hostname()) {
			l.bad(name, "must be https (plain http only for a SYNTHETIC tenant on a loopback host)")
		}
	default:
		l.bad(name, "must be https")
	}
	if wantPath != "" && u.Path != wantPath {
		l.bad(name, "must name the console's callback path")
	}
	return raw
}

var factorRe = regexp.MustCompile(`\A[A-Za-z0-9._:-]{1,64}\z`)

// factors reads a comma-separated list of authentication factors: no empty item, no space, no repeat.
func (l *loader) factors(name string) []string {
	items := strings.Split(l.get(name), ",")
	seen := map[string]bool{}
	for _, f := range items {
		if !factorRe.MatchString(f) || seen[f] {
			l.bad(name, "must be a comma-separated list of distinct factor names with no space")
			return nil
		}
		seen[f] = true
	}
	return items
}

func mustParse(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil {
		return nil
	}
	return u
}

// opsURL checks the address of the ops process: https only, whatever the class (the listener requires mutual TLS), a host and no path, user information, query or fragment.
func (l *loader) opsURL(name string) string {
	raw := l.get(name)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		l.bad(name, "must be https://host:port with no path, user information, query or fragment")
	}
	return raw
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// core reads the three settings of the core's confirmation route: all given, or none. A partial set names the missing setting; the address is https://host[:port] and nothing more, for a SYNTHETIC tenant
// as for a real one.
func (l *loader) core(s *Settings) {
	names := []string{EnvCoreURL, EnvCoreCAFile, EnvCoreTimeoutMS}
	given := 0
	for _, n := range names {
		if l.get(n) != "" {
			given++
		}
	}
	if given == 0 {
		return
	}
	for _, n := range names {
		if l.get(n) == "" {
			l.bad(n, "is required when any setting of the core's confirmation route is given")
		}
	}
	if given != len(names) {
		return
	}
	s.CoreURL, s.CoreCAFile = l.opsURL(EnvCoreURL), l.get(EnvCoreCAFile)
	s.CoreTimeout = l.millis(EnvCoreTimeoutMS)
}
