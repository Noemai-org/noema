// Package config reads mock_record's settings (deploy/compose/services/mock-record.yml). Secrets are given as *_FILE paths only and are read from those files (AGENTS section 10). SYNTHETIC.
package config

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

var tenantRe = regexp.MustCompile(`^ten_[0-9A-Za-z]{2,32}$`)

// Config is the service's settings, secrets already read.
type Config struct {
	Read, Write, Bench, DSN, Addr, BenchAddr string
	TenantID, BenchBindVia, BenchPort        string
}

// Load reads the settings through getenv. The three credentials must be present and all different.
func Load(getenv func(string) string) (Config, error) {
	c := Config{Addr: ":8108", BenchPort: "8109"}
	for _, s := range []struct {
		name string
		into *string
	}{{"MOCK_RECORD_READ_CREDENTIAL_FILE", &c.Read}, {"MOCK_RECORD_WRITE_CREDENTIAL_FILE", &c.Write}, {"MOCK_RECORD_BENCH_CREDENTIAL_FILE", &c.Bench}, {"MOCK_RECORD_DSN_FILE", &c.DSN}} {
		b, err := os.ReadFile(getenv(s.name))
		if err != nil {
			return Config{}, fmt.Errorf("%s: %w", s.name, err)
		}
		if *s.into = strings.TrimSpace(string(b)); *s.into == "" {
			return Config{}, fmt.Errorf("%s: the file is empty", s.name)
		}
	}
	if c.Read == c.Write || c.Read == c.Bench || c.Write == c.Bench {
		return Config{}, errors.New("the read, write and bench credentials must all differ")
	}
	if v := getenv("MOCK_RECORD_ADDR"); v != "" {
		c.Addr = v
	}
	// The truth listener never defaults (A959): exactly one of an address (either name) and a host to bind beside.
	addr, lis := getenv("MOCK_RECORD_BENCH_ADDR"), getenv("MOCK_RECORD_BENCH_LISTEN")
	c.BenchAddr, c.BenchBindVia = addr+lis, getenv("MOCK_RECORD_BENCH_BIND_VIA")
	if (addr != "" && lis != "") || (c.BenchAddr == "") == (c.BenchBindVia == "") {
		return Config{}, errors.New("set exactly one of MOCK_RECORD_BENCH_LISTEN, MOCK_RECORD_BENCH_ADDR and MOCK_RECORD_BENCH_BIND_VIA")
	}
	if v := getenv("MOCK_RECORD_BENCH_PORT"); v != "" {
		c.BenchPort = v
	}
	// The one tenant this build serves; no default (AGENT-16, A958).
	if c.TenantID = getenv("MOCK_RECORD_TENANT_ID"); !tenantRe.MatchString(c.TenantID) {
		return Config{}, errors.New("MOCK_RECORD_TENANT_ID must be a tenant id (ten_...)")
	}
	return c, nil
}
