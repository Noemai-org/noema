package settings_test

// UI-08 slice 1 (REQ-UI-003, REQ-SEC-001; AGENT-16, A2022, A2028; INV-12): every setting of the console process is required and has no default; a real tenant with a
// missing value, or with a value labelled SYNTHETIC, refuses to start. Values here are SYNTHETIC test values, never a recommendation.

import (
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/settings"
)

// bench is a complete, valid, SYNTHETIC environment for a SYNTHETIC tenant.
func bench() map[string]string {
	return map[string]string{
		settings.EnvTenantID:                "ten_bench1",
		settings.EnvTenantClass:             "SYNTHETIC",
		settings.EnvValuesOrigin:            "SYNTHETIC",
		settings.EnvListenAddr:              "127.0.0.1:8443",
		settings.EnvTLSCertFile:             "/run/console/tls.crt",
		settings.EnvTLSKeyFile:              "/run/console/tls.key",
		settings.EnvDSNFile:                 "/run/console/dsn",
		settings.EnvBundleDir:               "/srv/console",
		settings.EnvOIDCIssuer:              "http://127.0.0.1:9000",
		settings.EnvOIDCClientID:            "console-bench",
		settings.EnvOIDCClientSecretFile:    "/run/console/client_secret",
		settings.EnvOIDCRedirectURI:         "https://127.0.0.1:8443/console/v1/login/callback",
		settings.EnvOIDCAuthorizeURL:        "http://127.0.0.1:9000/authorize",
		settings.EnvOIDCTokenURL:            "http://127.0.0.1:9000/token",
		settings.EnvOIDCKeysFile:            "/run/console/idp_keys.json",
		settings.EnvOIDCAlg:                 "ES256",
		settings.EnvOIDCGroupsClaim:         "groups",
		settings.EnvOIDCGroupMapFile:        "/run/console/groups.json",
		settings.EnvSessionAbsoluteSeconds:  "3600",
		settings.EnvSessionIdleSeconds:      "600",
		settings.EnvFreshLoginMaxAgeSeconds: "300",
		settings.EnvPendingLoginSeconds:     "120",
		settings.EnvCredentialMaxLifetime:   "300",
		settings.EnvClockSkewSeconds:        "60",
		settings.EnvIdPTimeoutMS:            "10000",
		settings.EnvDBTimeoutMS:             "5000",
		settings.EnvMaxSessions:             "100",
		settings.EnvMaxSessionsPerPrincipal: "3",
		settings.EnvPageSize:                "25",
		settings.EnvPageSizeMax:             "50",
		settings.EnvActionScanMax:           "500",
		settings.EnvAnalyticsRowsMax:        "20000",
		settings.EnvHeartbeatSeconds:        "15",
		settings.EnvRefreshSeconds:          "10",
		settings.EnvHeaderTimeoutMS:         "5000",
		settings.EnvReadTimeoutMS:           "10000",
		settings.EnvWriteTimeoutMS:          "10000",
		settings.EnvIdleTimeoutMS:           "60000",
		settings.EnvMaxHeaderBytes:          "16384",

		settings.EnvOIDCActionRedirectURI: "https://127.0.0.1:8443/console/v1/actions/callback",
		settings.EnvOpsURL:                "https://127.0.0.1:9443",
		settings.EnvOpsCAFile:             "/run/console/ops_ca.pem",
		settings.EnvOpsClientCertFile:     "/run/console/ops_client.crt",
		settings.EnvOpsClientKeyFile:      "/run/console/ops_client.key",
		settings.EnvOpsTimeoutMS:          "5000",
		settings.EnvActionPendingSeconds:  "300",
		settings.EnvPackDir:               "/srv/pack",
		settings.EnvPackManifest:          "demo/manifest.v1.json",
		settings.EnvPackMaxBytes:          "1048576",
		settings.EnvFreshAllowedAMR:       "pwd,hwk",
		settings.EnvFreshPossessionAMR:    "hwk",
	}
}

func get(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func realEnv(m map[string]string) map[string]string {
	m[settings.EnvTenantClass] = "REAL"
	m[settings.EnvValuesOrigin] = "ENTERPRISE"
	m[settings.EnvOIDCIssuer] = "https://idp.example.invalid"
	m[settings.EnvOIDCAuthorizeURL] = "https://idp.example.invalid/authorize"
	m[settings.EnvOIDCTokenURL] = "https://idp.example.invalid/token"
	return m
}

func TestTheBenchEnvironmentLoads(t *testing.T) {
	s, err := settings.Load(get(bench()))
	if err != nil {
		t.Fatal(err)
	}
	if s.TenantID != "ten_bench1" || s.Class != settings.Synthetic || s.OIDC.Alg != "ES256" || s.PageSize != 25 || s.SessionAbsolute.Seconds() != 3600 || s.FreshLoginMaxAge.Seconds() != 300 {
		t.Fatalf("settings not read as given: %+v", s)
	}
}

// A2028: session lengths, sign-in age and page sizes have no default. One missing value, for each name, refuses to start, and the error names the setting and never a value.
func TestEverySettingIsRequiredAndNamedWhenMissing(t *testing.T) {
	for name := range bench() {
		m := bench()
		delete(m, name)
		_, err := settings.Load(get(m))
		if err == nil {
			t.Errorf("%s missing: the console started", name)
			continue
		}
		if !strings.Contains(err.Error(), name) {
			t.Errorf("%s missing: the error does not name it: %v", name, err)
		}
	}
}

func TestARealTenantWithAnyMissingValueRefusesToStart(t *testing.T) {
	for name := range realEnv(bench()) {
		m := realEnv(bench())
		m[name] = ""
		if _, err := settings.Load(get(m)); err == nil {
			t.Errorf("REAL tenant, %s empty: started", name)
		}
	}
	if _, err := settings.Load(get(realEnv(bench()))); err != nil {
		t.Fatalf("a complete REAL environment must load: %v", err)
	}
}

// A real tenant never runs on values the bench labelled SYNTHETIC (AGENT-16).
func TestARealTenantRefusesValuesLabelledSynthetic(t *testing.T) {
	m := realEnv(bench())
	m[settings.EnvValuesOrigin] = "SYNTHETIC"
	if _, err := settings.Load(get(m)); err == nil || !strings.Contains(err.Error(), settings.EnvValuesOrigin) {
		t.Fatalf("a REAL tenant with SYNTHETIC values started or the error does not name the setting: %v", err)
	}
}

func TestARealTenantRefusesPlainHTTPToTheIdentityProvider(t *testing.T) {
	for _, name := range []string{settings.EnvOIDCIssuer, settings.EnvOIDCAuthorizeURL, settings.EnvOIDCTokenURL, settings.EnvOIDCRedirectURI} {
		m := realEnv(bench())
		m[name] = strings.Replace(m[name], "https://", "http://", 1)
		if _, err := settings.Load(get(m)); err == nil {
			t.Errorf("REAL tenant with %s over http started", name)
		}
	}
}

func TestASyntheticTenantMayUseHTTPOnlyOnLoopback(t *testing.T) {
	m := bench()
	m[settings.EnvOIDCTokenURL] = "http://idp.example.invalid/token"
	if _, err := settings.Load(get(m)); err == nil {
		t.Fatal("a SYNTHETIC tenant used plain http to a non-loopback host")
	}
}

// A2022: each identity provider has one fixed algorithm, ES256 or RS256. Nothing else is configurable.
func TestTheAlgorithmIsOneOfTwoAndNothingElse(t *testing.T) {
	for _, alg := range []string{"ES256", "RS256"} {
		m := bench()
		m[settings.EnvOIDCAlg] = alg
		if _, err := settings.Load(get(m)); err != nil {
			t.Errorf("%s refused: %v", alg, err)
		}
	}
	for _, alg := range []string{"none", "NONE", "HS256", "HS512", "ES384", "RS512", "PS256", "EdDSA", "es256", "rs256", "ES256,RS256", " ES256", "ES256 ", ""} {
		m := bench()
		m[settings.EnvOIDCAlg] = alg
		if _, err := settings.Load(get(m)); err == nil {
			t.Errorf("algorithm %q accepted", alg)
		}
	}
}

func TestNumbersAreWholeAndPositive(t *testing.T) {
	for _, name := range []string{settings.EnvSessionAbsoluteSeconds, settings.EnvSessionIdleSeconds, settings.EnvFreshLoginMaxAgeSeconds, settings.EnvPageSize, settings.EnvPageSizeMax, settings.EnvActionScanMax, settings.EnvAnalyticsRowsMax, settings.EnvMaxSessions, settings.EnvHeartbeatSeconds, settings.EnvRefreshSeconds, settings.EnvMaxHeaderBytes} {
		for _, bad := range []string{"0", "-1", "1.5", "1e3", "abc", " 5", "5 ", "0x10", "99999999999", "05"} {
			m := bench()
			m[name] = bad
			if _, err := settings.Load(get(m)); err == nil {
				t.Errorf("%s=%q accepted", name, bad)
			}
		}
	}
}

func TestTheRelationsBetweenValuesAreChecked(t *testing.T) {
	actions := map[string]map[string]string{
		"idle above absolute":            {settings.EnvSessionIdleSeconds: "7200"},
		"fresh age above the ceiling":    {settings.EnvFreshLoginMaxAgeSeconds: "901"},
		"credential lifetime above 900":  {settings.EnvCredentialMaxLifetime: "901"},
		"skew not below the lifetime":    {settings.EnvClockSkewSeconds: "900"},
		"page size above the page max":   {settings.EnvPageSize: "51"},
		"per principal above the total":  {settings.EnvMaxSessionsPerPrincipal: "101"},
		"redirect is not the callback":   {settings.EnvOIDCRedirectURI: "https://127.0.0.1:8443/elsewhere"},
		"tenant id is not a tenant id":   {settings.EnvTenantID: "bench1"},
		"class is neither real nor syn":  {settings.EnvTenantClass: "real"},
		"origin is neither of the two":   {settings.EnvValuesOrigin: "DEFAULT"},
		"listen is not host:port":        {settings.EnvListenAddr: "8443"},
		"claim name has a space":         {settings.EnvOIDCGroupsClaim: "my groups"},
		"redirect carries a query":       {settings.EnvOIDCRedirectURI: "https://127.0.0.1:8443/console/v1/login/callback?x=1"},
		"redirect carries a fragment":    {settings.EnvOIDCRedirectURI: "https://127.0.0.1:8443/console/v1/login/callback#x"},
		"authorize url carries userinfo": {settings.EnvOIDCAuthorizeURL: "http://user:pw@127.0.0.1:9000/authorize"},
	}
	for name, change := range actions {
		m := bench()
		for k, v := range change {
			m[k] = v
		}
		if _, err := settings.Load(get(m)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The error never carries a value (a setting may be a path or a secret's location).
func TestAnErrorNeverCarriesAValue(t *testing.T) {
	m := bench()
	m[settings.EnvDSNFile] = "/very/secret/path/dsn"
	m[settings.EnvPageSize] = "abc-secret-value"
	_, err := settings.Load(get(m))
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, leak := range []string{"abc-secret-value", "/very/secret/path"} {
		if strings.Contains(err.Error(), leak) {
			t.Fatalf("the error carries a value: %v", err)
		}
	}
}

// Design note 4.4 item 4: the settings have no key directory, no signing key and no connector address. Every name is NOEMA_CONSOLE_ and none names a key, a signer or a connector.
func TestNoSettingNamesAKeyASignerOrAConnector(t *testing.T) {
	names := settings.Names()
	if len(names) < 30 {
		t.Fatalf("only %d names: the list is not the settings", len(names))
	}
	sorted := append([]string{}, names...)
	sort.Strings(sorted)
	for i := 1; i < len(sorted); i++ {
		if sorted[i] == sorted[i-1] {
			t.Errorf("%s is listed twice", sorted[i])
		}
	}
	for _, n := range names {
		if !strings.HasPrefix(n, "NOEMA_CONSOLE_") {
			t.Errorf("%s is not a console setting name", n)
		}
		for _, banned := range []string{"SIGNING", "SIGNER", "KEY_DIR", "PRIVATE", "CONNECTOR", "ADAPTER", "KMS", "ED25519", "HMAC", "GRANT"} {
			if strings.Contains(n, banned) {
				t.Errorf("%s names %s: the console holds no signing key and reaches no connector", n, banned)
			}
		}
	}
}

// UI-08 slice 2 (A2021, A2023, A2028): the write side's settings are required and have no default, the ops process is reached over https only (mutual TLS, never plain, even for a SYNTHETIC tenant), and an
// action's return address is the console's own callback path.
func TestTheWriteSettingsAreRequiredAndTheOpsAddressIsHTTPSAndTheActionReturnIsTheCallbackPath(t *testing.T) {
	for _, name := range []string{settings.EnvOIDCActionRedirectURI, settings.EnvOpsURL, settings.EnvOpsCAFile, settings.EnvOpsClientCertFile, settings.EnvOpsClientKeyFile, settings.EnvOpsTimeoutMS, settings.EnvActionPendingSeconds, settings.EnvFreshAllowedAMR, settings.EnvFreshPossessionAMR, settings.EnvFreshLoginMaxAgeSeconds} {
		m := bench()
		delete(m, name)
		if _, err := settings.Load(get(m)); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s: %v", name, err)
		}
	}
	for name, mut := range map[string]func(map[string]string){
		"plain http to ops":         func(m map[string]string) { m[settings.EnvOpsURL] = "http://127.0.0.1:9443" },
		"ops with a path":           func(m map[string]string) { m[settings.EnvOpsURL] = "https://127.0.0.1:9443/v1" },
		"ops with user information": func(m map[string]string) { m[settings.EnvOpsURL] = "https://u:p@127.0.0.1:9443" },
		"the login callback as return": func(m map[string]string) {
			m[settings.EnvOIDCActionRedirectURI] = "https://127.0.0.1:8443/console/v1/login/callback"
		},
		"another origin for return": func(m map[string]string) {
			m[settings.EnvOIDCActionRedirectURI] = "https://evil.example.invalid/console/v1/actions/callback"
		},
		"a possession factor not allowed": func(m map[string]string) { m[settings.EnvFreshPossessionAMR] = "sms" },
		"an empty factor":                 func(m map[string]string) { m[settings.EnvFreshAllowedAMR] = "pwd,,hwk" },
		"a repeated factor":               func(m map[string]string) { m[settings.EnvFreshAllowedAMR] = "pwd,pwd" },
		"a zero pending length":           func(m map[string]string) { m[settings.EnvActionPendingSeconds] = "0" },
		"a pending length over a day":     func(m map[string]string) { m[settings.EnvActionPendingSeconds] = "86401" },
	} {
		m := bench()
		mut(m)
		if _, err := settings.Load(get(m)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	s, err := settings.Load(get(bench()))
	if err != nil || s.OpsURL != "https://127.0.0.1:9443" || s.ActionPending != 300*time.Second || s.OpsTimeout != 5*time.Second {
		t.Fatalf("%+v %v", s, err)
	}
}

// UI-08 slice 3 (REQ-TRU-010; AGENT-16): the pack's three settings are required, the manifest is a plain relative path, and the size is a positive number; a wrong value names its setting.
func TestThePackSettingsAreCheckedAndLoaded(t *testing.T) {
	s, err := settings.Load(get(bench()))
	if err != nil {
		t.Fatal(err)
	}
	if s.Pack.Dir != "/srv/pack" || s.Pack.Manifest != "demo/manifest.v1.json" || s.Pack.MaxBytes != 1048576 {
		t.Errorf("pack: %+v", s.Pack)
	}
	for name, bad := range map[string]string{settings.EnvPackManifest: "../manifest.json", settings.EnvPackMaxBytes: "0"} {
		m := bench()
		m[name] = bad
		if _, err := settings.Load(get(m)); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s=%q: %v", name, bad, err)
		}
	}
	for _, bad := range []string{"/abs/manifest.json", "a//b.json", "a/./b.json", ".hidden/m.json", "a b/m.json", "m.json\n"} {
		m := bench()
		m[settings.EnvPackManifest] = bad
		if _, err := settings.Load(get(m)); err == nil {
			t.Errorf("%q was accepted as the manifest path", bad)
		}
	}
	for _, name := range []string{settings.EnvPackDir, settings.EnvPackManifest, settings.EnvPackMaxBytes} {
		m := bench()
		delete(m, name)
		if _, err := settings.Load(get(m)); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s: %v", name, err)
		}
	}
}

// A2138.3: the action's return address is allowed only as the exact registered address: scheme, host, port and path, character for character. Every near miss is refused.
func TestTheActionReturnAddressIsTheExactRegisteredOneAndEveryNearMissIsRefused(t *testing.T) {
	const good = "https://127.0.0.1:8443/console/v1/actions/callback"
	if _, err := settings.Load(get(withAction(good))); err != nil {
		t.Fatal(err)
	}
	for name, a := range map[string]string{
		"a trailing slash":       good + "/",
		"upper-case scheme":      "HTTPS://127.0.0.1:8443/console/v1/actions/callback",
		"upper-case path":        "https://127.0.0.1:8443/Console/v1/actions/callback",
		"another port":           "https://127.0.0.1:8444/console/v1/actions/callback",
		"no port":                "https://127.0.0.1/console/v1/actions/callback",
		"another host":           "https://127.0.0.2:8443/console/v1/actions/callback",
		"upper-case host":        "https://LOCALHOST:8443/console/v1/actions/callback",
		"a wildcard host":        "https://*.example.invalid:8443/console/v1/actions/callback",
		"a wildcard path":        "https://127.0.0.1:8443/console/v1/actions/*",
		"a prefix of the path":   "https://127.0.0.1:8443/console/v1/actions",
		"a longer path":          good + "/x",
		"a dot segment":          "https://127.0.0.1:8443/console/v1/actions/../actions/callback",
		"a double slash":         "https://127.0.0.1:8443//console/v1/actions/callback",
		"an encoded slash":       "https://127.0.0.1:8443/console%2Fv1/actions/callback",
		"a query":                good + "?x=1",
		"an empty query":         good + "?",
		"a fragment":             good + "#x",
		"user information":       "https://u@127.0.0.1:8443/console/v1/actions/callback",
		"plain http":             "http://127.0.0.1:8443/console/v1/actions/callback",
		"the login's own return": "https://127.0.0.1:8443/console/v1/login/callback",
		"a space":                good + " ",
	} {
		if _, err := settings.Load(get(withAction(a))); err == nil {
			t.Errorf("%s: accepted %q", name, a)
		}
	}
}

func withAction(a string) map[string]string {
	m := bench()
	m[settings.EnvOIDCActionRedirectURI] = a
	return m
}

// UI-08 slice 4 (REQ-TRU-009; AGENT-16, A2022): the core's confirmation route is where an approver's answer goes. Its address, its certificate authority and its timeout are all given or none: with none,
// answering from the console is off (the answer is refused in plain words before any sign-in), and a partial set refuses to start, naming the missing setting and no value. A real tenant takes https only.
func TestTheCoreRouteSettingsAreAllGivenOrNone(t *testing.T) {
	s, err := settings.Load(get(bench()))
	if err != nil || s.CoreURL != "" || s.CoreCAFile != "" || s.CoreTimeout != 0 {
		t.Fatalf("no core settings: %+v %v", s, err)
	}
	e := bench()
	e[settings.EnvCoreURL], e[settings.EnvCoreCAFile], e[settings.EnvCoreTimeoutMS] = "https://127.0.0.1:9443", "/run/console/core_ca.pem", "4000"
	s, err = settings.Load(get(e))
	if err != nil || s.CoreURL != "https://127.0.0.1:9443" || s.CoreCAFile != "/run/console/core_ca.pem" || s.CoreTimeout.Milliseconds() != 4000 {
		t.Fatalf("all three: %+v %v", s, err)
	}
	for _, drop := range []string{settings.EnvCoreURL, settings.EnvCoreCAFile, settings.EnvCoreTimeoutMS} {
		p := bench()
		for k, v := range e {
			p[k] = v
		}
		delete(p, drop)
		if _, err := settings.Load(get(p)); err == nil || !strings.Contains(err.Error(), "core") && !strings.Contains(err.Error(), "CORE") {
			t.Errorf("without %s: %v", drop, err)
		}
	}
	for name, url := range map[string]string{"plain http": "http://127.0.0.1:9443", "a path": "https://127.0.0.1:9443/v1", "a user": "https://u@127.0.0.1:9443", "a query": "https://127.0.0.1:9443?x=1"} {
		p := bench()
		for k, v := range e {
			p[k] = v
		}
		p[settings.EnvCoreURL] = url
		if _, err := settings.Load(get(p)); err == nil {
			t.Errorf("%s: accepted", name)
		} else if strings.Contains(err.Error(), url) {
			t.Errorf("%s: the error names the value: %v", name, err)
		}
	}
}

// UI-08 CONSOLE-5 (AGENT-16, A2028): the most rows of one kind that one dashboard or analytics read may hold is the enterprise's own bound; a longer window is refused whole, never cut. It has no default.
func TestTheAnalyticsRowBoundIsRequiredWithNoDefaultAndIsRead(t *testing.T) {
	m := bench()
	s, err := settings.Load(get(m))
	if err != nil || s.AnalyticsRowsMax != 20000 {
		t.Fatalf("%v %d", err, s.AnalyticsRowsMax)
	}
	delete(m, settings.EnvAnalyticsRowsMax)
	if _, err := settings.Load(get(m)); err == nil || !strings.Contains(err.Error(), settings.EnvAnalyticsRowsMax) || strings.Contains(err.Error(), "20000") {
		t.Fatalf("a missing bound must be refused by name and never by value: %v", err)
	}
	if !slices.Contains(settings.Names(), settings.EnvAnalyticsRowsMax) {
		t.Error("the bound is not in the list of every setting")
	}
}
