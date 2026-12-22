//go:build qualshim

// The qualification shim (ENV-22, BEN-38): it lets the qualification kit, which is Python, drive this adapter against a live SYNTHETIC target. It is compiled only with `-tags qualshim`, as a test binary, so no
// build of the core holds it. It reads one JSON request per line on stdin and writes one line starting "SHIM " per answer. Usage: go test -c -tags qualshim ./adapters/fineract, then run the binary with
// -test.run '^TestQualificationShim$' and FINERACT_SHIM_CONFIG naming a JSON file. Passwords are read from files by the adapter itself and are never printed.
package fineract

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

func TestQualificationShim(t *testing.T) {
	raw, err := os.ReadFile(os.Getenv("FINERACT_SHIM_CONFIG"))
	if err != nil {
		t.Fatal("FINERACT_SHIM_CONFIG: ", err)
	}
	var in struct {
		BaseURL, FineractTenant, Tenant, CAFile, SavingsKind, ClientKind string
		Write, Read                                                      Credential
		Commands                                                         map[string]Op
		PaymentTypeID                                                    int64
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	if in.CAFile != "" {
		pem, err := os.ReadFile(in.CAFile)
		roots := x509.NewCertPool()
		if err != nil || !roots.AppendCertsFromPEM(pem) {
			t.Fatal("the CA file is not readable")
		}
		client.Transport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
	}
	c, err := New(Config{BaseURL: in.BaseURL, FineractTenant: in.FineractTenant, Tenant: contracts.CommonV1TenantId(in.Tenant), Write: in.Write, Read: in.Read, Commands: in.Commands,
		SavingsKind: in.SavingsKind, ClientKind: in.ClientKind, PaymentTypeID: in.PaymentTypeID, Zone: time.UTC, Clock: clock.System{}, HTTP: client})
	if err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(os.Stdin)
	lines.Buffer(make([]byte, 1<<20), 1<<20)
	for lines.Scan() {
		var call struct {
			Op      string          `json:"op"`
			Request json.RawMessage `json:"request"`
		}
		var answer any
		err := json.Unmarshal(lines.Bytes(), &call)
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			switch call.Op {
			case "describe":
				answer = c.Describe()
			case "read_state":
				var r contracts.ActionConnectorV1ReadStateRequest
				if err = json.Unmarshal(call.Request, &r); err == nil {
					answer, err = c.ReadState(ctx, r)
				}
			case "apply":
				var r contracts.ActionConnectorV1ApplyRequest
				if err = json.Unmarshal(call.Request, &r); err == nil {
					answer = c.Apply(ctx, r)
				}
			case "find_effect":
				var r contracts.ActionConnectorV1FindEffectRequest
				if err = json.Unmarshal(call.Request, &r); err == nil {
					answer = c.FindEffect(ctx, r)
				}
			default:
				err = fmt.Errorf("unknown operation")
			}
			cancel()
		}
		if err != nil {
			answer = map[string]string{"shim_error": err.Error()}
		}
		out, err := json.Marshal(answer)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("SHIM %s\n", out)
	}
}
