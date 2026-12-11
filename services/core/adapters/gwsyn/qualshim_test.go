//go:build qualshim

// The qualification harness drives the connector through this: one JSON request per line on standard input, one "SHIM <json>" answer per line on standard output. Test-only, SYNTHETIC.
package gwsyn_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/gwsyn"
	"github.com/Noemai-org/noema/services/core/adapters/native"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func TestQualShim(t *testing.T) {
	target := func(prefix string) native.Target {
		return native.Target{BaseURL: os.Getenv(prefix + "_URL"), ReadTokenFile: os.Getenv(prefix + "_READ_FILE"), WriteTokenFile: os.Getenv(prefix + "_WRITE_FILE"), HTTP: &http.Client{Timeout: 20 * time.Second}}
	}
	c, err := gwsyn.New(contracts.CommonV1TenantId(os.Getenv("SHIM_TENANT")), target("SHIM_LEDGER"), target("SHIM_RECORDS"))
	if err != nil {
		t.Fatal(err)
	}
	say := func(v any) {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("SHIM %s\n", raw)
	}
	ctx := context.Background()
	lines := bufio.NewScanner(os.Stdin)
	lines.Buffer(make([]byte, 1<<20), 1<<20)
	for lines.Scan() {
		var in struct {
			Op      string          `json:"op"`
			Request json.RawMessage `json:"request"`
		}
		if err := json.Unmarshal(lines.Bytes(), &in); err != nil {
			t.Fatal(err)
		}
		switch in.Op {
		case "describe":
			d, err := c.Describe(ctx)
			if err != nil {
				t.Fatal(err)
			}
			say(d)
		case "read_state":
			var req contracts.ActionConnectorV1ReadStateRequest
			if err := json.Unmarshal(in.Request, &req); err != nil {
				t.Fatal(err)
			}
			s, err := c.ReadState(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			say(s)
		case "apply":
			var req contracts.ActionConnectorV1ApplyRequest
			if err := json.Unmarshal(in.Request, &req); err != nil {
				t.Fatal(err)
			}
			say(json.RawMessage(c.Apply(ctx, req)))
		case "find_effect":
			var req contracts.ActionConnectorV1FindEffectRequest
			if err := json.Unmarshal(in.Request, &req); err != nil {
				t.Fatal(err)
			}
			say(json.RawMessage(c.FindEffect(ctx, req)))
		default:
			t.Fatalf("no such operation %q", in.Op)
		}
	}
}
