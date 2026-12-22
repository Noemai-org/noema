package config

import (
	"strings"
	"testing"
)

// A894: the run's environment record is benchmark data read from the same one directory as the route table; it is optional.
func TestA894TheEnvironmentFileIsOptionalAndConfined(t *testing.T) {
	c, err := Load(env(nil), files(good))
	if err != nil || c.EnvironmentFile != "" {
		t.Fatalf("unset must be allowed: %v", err)
	}
	ok := RoutesDir + "/environment.synthetic.json"
	if c, err = Load(env(map[string]string{"HOSTILITY_PROXY_ENVIRONMENT_FILE": ok}), files(good)); err != nil || c.EnvironmentFile != ok {
		t.Fatalf("want %s, got %q %v", ok, c.EnvironmentFile, err)
	}
	for _, p := range []string{"/etc/passwd", RoutesDir + "/../x", RoutesDir + "/a/b.json"} {
		if _, err := Load(env(map[string]string{"HOSTILITY_PROXY_ENVIRONMENT_FILE": p}), files(good)); err == nil || !strings.Contains(err.Error(), "ENVIRONMENT_FILE") {
			t.Errorf("%s must be refused, got %v", p, err)
		}
	}
}
