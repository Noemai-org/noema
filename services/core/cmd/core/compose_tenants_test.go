package main

// A2222 (A2029; REQ-SEC-001, INV-12): the tenants a deployment serves come from its one source of sessions. With the identity provider (NOEMA_IDP_*) that is NOEMA_IDP_TENANTS; with the synthetic session
// verifier it is NOEMA_SESSION_TENANTS. A core given only the provider's settings, as the bench stack's core now is, serves its tenants and is not left with none. SYNTHETIC values.

import (
	"reflect"
	"testing"
)

func TestTheServedTenantsComeFromTheOneSourceOfSessions(t *testing.T) {
	for name, c := range map[string]struct {
		env  map[string]string
		want []string
	}{
		"the synthetic session verifier": {map[string]string{"NOEMA_SESSION_TENANTS": "ten_a,ten_b"}, []string{"ten_a", "ten_b"}},
		"the identity provider":          {map[string]string{EnvIdpTenants: "ten_a,ten_b"}, []string{"ten_a", "ten_b"}},
		"neither":                        {map[string]string{}, nil},
	} {
		if got := servedTenants(mcEnvOf(envMap(c.env))); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: served %v; want %v", name, got, c.want)
		}
	}
}
