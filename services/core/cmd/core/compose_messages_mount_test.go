package main

import "testing"

// REQ-API-001: the route is mounted with its part and is not there without it.
func TestAMB03TheRouteIsMountedOnlyWhenItIsBuilt(t *testing.T) {
	const pattern = "POST /v1/conversations/{conversation_ref}/messages"
	for want, c := range map[bool]Components{true: {Messages: &messagesRouteConfig{}}, false: {}} {
		got := false
		for _, r := range apiRoutes(c, nil) {
			got = got || r.Pattern == pattern
		}
		if got != want {
			t.Errorf("built %v: mounted %v", want, got)
		}
	}
}
