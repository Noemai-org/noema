package handoffconn

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// EnvTargetsFile names the one deployment file that lists the destinations.
const EnvTargetsFile = "NOEMA_HANDOFF_TARGETS_FILE"

// schemaVersion is the only version of the file that is read.
const schemaVersion = "1.0"

// Builder makes the connector of one kind for one tenant from its own closed configuration. It is an alias of a plain function type, so the package that lists the kinds imports nothing from here.
// Its error text is never repeated: it may hold a value of the configuration.
type Builder = func(cfg json.RawMessage, tenant contracts.CommonV1TenantId, clk clock.Clock) (connectorsdk.Connector, error)

// ErrTargets is a targets file that cannot be used. The text names the setting and the position of the target, never a value.
var ErrTargets = errors.New(EnvTargetsFile + " cannot be used")

var (
	tenantRe    = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	connectorRe = regexp.MustCompile(`\A[a-z][a-z0-9_-]{1,63}\z`)
)

type pair struct {
	tenant    contracts.CommonV1TenantId
	connector string
}

// Registry holds the connectors of a deployment by tenant and connector ID. It never changes after New.
type Registry struct {
	connectors map[pair]connectorsdk.Connector
}

// Connector returns the tenant's connector of that ID. Another tenant's is not found.
func (r *Registry) Connector(tenant contracts.CommonV1TenantId, id string) (connectorsdk.Connector, bool) {
	if r == nil {
		return nil, false
	}
	c, ok := r.connectors[pair{tenant, id}]
	return c, ok
}

// Len is how many connectors the deployment names.
func (r *Registry) Len() int { return len(r.connectors) }

// Load reads the file the setting names. An unset setting is an empty registry, through which nothing can be sent, and is reported in missing; a setting that cannot be used is an error.
func Load(getenv func(string) string, builders map[string]Builder, clk clock.Clock) (r *Registry, missing []string, err error) {
	path := getenv(EnvTargetsFile)
	if path == "" {
		return &Registry{}, []string{EnvTargetsFile}, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: the file cannot be read", ErrTargets) // the cause names the path
	}
	r, err = New(raw, builders, clk)
	return r, nil, err
}

// New builds every connector of a targets file, or none: one target that cannot be used refuses the file.
func New(raw []byte, builders map[string]Builder, clk clock.Clock) (*Registry, error) {
	doc, ok := closed(raw, "schema_version", "targets")
	version, isText := text(doc["schema_version"])
	var targets []json.RawMessage
	if !ok || !isText || version != schemaVersion || json.Unmarshal(doc["targets"], &targets) != nil || targets == nil || clk == nil {
		return nil, fmt.Errorf("%w: it is not a targets file of version %s", ErrTargets, schemaVersion)
	}
	r := &Registry{connectors: map[pair]connectorsdk.Connector{}}
	for i, t := range targets {
		if err := r.add(t, builders, clk); err != nil {
			return nil, fmt.Errorf("%w: target %d %w", ErrTargets, i+1, err)
		}
	}
	return r, nil
}

func (r *Registry) add(raw json.RawMessage, builders map[string]Builder, clk clock.Clock) error {
	doc, ok := closed(raw, "tenant_id", "connector_id", "kind", "config")
	tenant, okTenant := text(doc["tenant_id"])
	id, okID := text(doc["connector_id"])
	kind, okKind := text(doc["kind"])
	at := pair{contracts.CommonV1TenantId(tenant), id}
	switch {
	case !ok || !okTenant || !okID || !okKind:
		return errors.New("does not have exactly the members tenant_id, connector_id, kind and config")
	case !tenantRe.MatchString(tenant) || !connectorRe.MatchString(id):
		return errors.New("has a tenant_id or connector_id of another shape")
	case r.connectors[at] != nil:
		return errors.New("repeats the tenant_id and connector_id of an earlier one")
	case builders[kind] == nil:
		return errors.New("has a kind this build does not have")
	}
	c, err := builders[kind](doc["config"], at.tenant, clk)
	if err != nil || c == nil {
		return errors.New("has a config its kind does not accept")
	}
	r.connectors[at] = c
	return nil
}

func text(raw json.RawMessage) (string, bool) {
	var s *string
	if json.Unmarshal(raw, &s) != nil || s == nil {
		return "", false
	}
	return *s, true
}

// closed reads one JSON object that has exactly these members, each once and spelled exactly. The library's own decoder takes a repeated member and another letter case.
func closed(raw []byte, names ...string) (map[string]json.RawMessage, bool) {
	allowed := map[string]bool{}
	for _, n := range names {
		allowed[n] = true
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if start, err := dec.Token(); err != nil || start != json.Delim('{') {
		return nil, false
	}
	out := map[string]json.RawMessage{}
	for dec.More() {
		key, err := dec.Token()
		name, isName := key.(string)
		var v json.RawMessage
		if err != nil || !isName || !allowed[name] || out[name] != nil || dec.Decode(&v) != nil {
			return nil, false
		}
		out[name] = v
	}
	if _, err := dec.Token(); err != nil {
		return nil, false
	}
	_, err := dec.Token()
	return out, err == io.EOF && len(out) == len(names)
}
