package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"
)

type envMap map[string]string

func (e envMap) get(k string) string { return e[k] }

func full() envMap {
	return envMap{
		EnvListenAddr: "127.0.0.1:9443", EnvDSNDir: "/run/ops-dsn", EnvKeyDir: "/run/ops-keys", EnvKeyMaxActive: "2",
		"NOEMA_OPS_TLS_CERT_FILE": "/run/ops-tls/server.crt", "NOEMA_OPS_TLS_KEY_FILE": "/run/ops-tls/server.key", "NOEMA_OPS_CLIENT_CA_FILE": "/run/ops-tls/operator-ca.crt",
		EnvSwitchTimeoutMS: "5000", EnvHeaderTimeoutMS: "5000", EnvReadTimeoutMS: "10000", EnvIdleTimeoutMS: "30000", EnvMaxHeaderBytes: "8192", EnvWriteTimeoutMS: "10000", EnvMaxCertValidityHours: "24",
		sign.EnvKeyDir: "/run/qualification-keys", qualsig.EnvPublicKeyDir: "/run/qualification-public-keys", qualsig.EnvKeyMaxActive: "2",
	}
}

// REQ-OPS-002, AGENT-16 (A775): every setting is required and none has a default; each missing one is named.
func TestEverySettingIsRequiredAndNamed(t *testing.T) {
	if _, err := loadSettings(Env{Getenv: full().get}); err != nil {
		t.Fatalf("complete settings: %v", err)
	}
	for name := range full() {
		e := full()
		delete(e, name)
		_, err := loadSettings(Env{Getenv: e.get})
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s the error is %v; want it named", name, err)
		}
	}
}

// An invalid setting stops the process and names the setting, never its value.
func TestAnInvalidSettingNamesTheSettingAndNotTheValue(t *testing.T) {
	for name, bad := range map[string]string{EnvListenAddr: "no-port-secret", EnvKeyMaxActive: "none", EnvSwitchTimeoutMS: "zero", EnvHeaderTimeoutMS: "-5", EnvReadTimeoutMS: "x", EnvIdleTimeoutMS: "99999999", EnvMaxHeaderBytes: "none", EnvWriteTimeoutMS: "none", EnvMaxCertValidityHours: "none", qualsig.EnvKeyMaxActive: "none"} {
		e := full()
		e[name] = bad
		_, err := loadSettings(Env{Getenv: e.get})
		if err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), bad) {
			t.Errorf("%s=%q: error %v; want it to name the setting and not the value", name, bad, err)
		}
	}
}

// REQ-OPS-002, INV-29 (A1368): the DSN file the init step writes ends in a newline; the pool maker must read it as the core's reader does (trimmed), so a file as written parses.
func TestAPoolIsMadeFromADSNFileThatEndsInANewline(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ten_alpha"), []byte("postgres://record_emitter__ten_alpha__admin:0123456789abcdef0123@postgres:5432/noema\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	env := Env{Getenv: func(string) string { return "" }, ReadDir: os.ReadDir}
	p, closeAll, err := loadPools(context.Background(), env, dir)
	if err != nil {
		t.Fatalf("a DSN file as the init step writes it must parse: %v", err)
	}
	defer closeAll()
	if _, err := p.For("ten_alpha"); err != nil {
		t.Fatalf("the tenant has a pool: %v", err)
	}
}
