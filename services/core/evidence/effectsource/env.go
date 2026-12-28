package effectsource

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// The three settings that name a governed connector (GW1, A1330; AGENT-13: a setting names a file or a tenant, never a secret). Each is a path or an ID; the credentials are in the files the targets file names.
const (
	EnvBindingFile = "NOEMA_GOVERNED_BINDING_FILE" // the binding data (kinds, commands, entities), as adapters/native.ParseBinding reads it
	EnvTargetsFile = "NOEMA_GOVERNED_TARGETS_FILE" // {"<target>": {"base_url", "read_token_file", "write_token_file"}}: where each system is and which files hold its two credentials
	EnvTenant      = "NOEMA_GOVERNED_TENANT_ID"    // the tenant this connector serves; several, separated by spaces or commas, are served by one connector each (A1343)
)

type targetFile struct {
	BaseURL        string `json:"base_url"`
	ReadTokenFile  string `json:"read_token_file"`
	WriteTokenFile string `json:"write_token_file"`
}

// FromEnv builds the connector from the three settings. With none of them it returns no connector and no error; with some, the names of the missing ones (fixed text, never a value); with all, the
// connector, or an error that names the settings and quotes no value. Nothing is dialled here.
func FromEnv(getenv func(string) string) (*Connector, []string, error) {
	names := []string{EnvBindingFile, EnvTargetsFile, EnvTenant}
	var missing []string
	for _, n := range names {
		if getenv(n) == "" {
			missing = append(missing, n)
		}
	}
	switch len(missing) {
	case len(names):
		return nil, nil, nil
	case 0:
	default:
		return nil, missing, nil
	}
	binding, err := os.ReadFile(getenv(EnvBindingFile))
	if err != nil {
		return nil, nil, fmt.Errorf("effectsource: the governed binding cannot be read (%s)", EnvBindingFile)
	}
	raw, err := os.ReadFile(getenv(EnvTargetsFile))
	if err != nil {
		return nil, nil, fmt.Errorf("effectsource: the governed targets cannot be read (%s)", EnvTargetsFile)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var in map[string]targetFile
	if dec.Decode(&in) != nil || len(in) == 0 {
		return nil, nil, fmt.Errorf("effectsource: the governed targets are not valid (%s)", EnvTargetsFile)
	}
	targets := make(map[string]Target, len(in))
	for name, t := range in {
		targets[name] = Target{BaseURL: t.BaseURL, ReadTokenFile: t.ReadTokenFile, WriteTokenFile: t.WriteTokenFile, HTTP: &http.Client{}}
	}
	var tenants []contracts.CommonV1TenantId
	for _, t := range strings.FieldsFunc(getenv(EnvTenant), func(r rune) bool { return r == ' ' || r == ',' }) {
		tenants = append(tenants, contracts.CommonV1TenantId(t))
	}
	c, err := BuildFor(tenants, binding, targets)
	if err != nil {
		return nil, nil, fmt.Errorf("effectsource: the governed settings cannot be applied (%s, %s, %s)", EnvBindingFile, EnvTargetsFile, EnvTenant)
	}
	return c, nil, nil
}
