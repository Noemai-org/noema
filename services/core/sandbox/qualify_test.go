package sandbox

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// DPT-03 (REQ-ENV-001, REQ-API-001; INV-34, INV-37, INV-38, AGENT-21, E13): the connector qualification in the sandbox. The route names a connector and a command; the tier comes from the job, which measured it with the
// qualification kit on the sandbox's target. Nothing the developer says about the connector can name or raise a tier, and nothing reads a tier that is not one of A, B, C.

func TestTheQualifierPortAsksForExactlyTheConnectorAndCommandAndReadsOnlyTheMeasuredAnswer(t *testing.T) {
	dir := jobDir(t)
	got := answerOnce(t, dir, func(id string, _ map[string]any) string {
		return `{` + head(id) + `,"connector_id":"c1","command":"fin.cmd.reverse","tier":"B","qualified_at":"2027-01-01T00:00:00Z","valid_until":"2027-01-31T00:00:00Z","observations":{"atomic":"held","dedup":"broken"},"missing":["NO_DEDUP_WINDOW"]}`
	})
	q, err := JobPorts{J: newJob(dir, 5*time.Second)}.Qualifiers().Qualify(context.Background(), dep, "c1", "fin.cmd.reverse")
	if err != nil || q.Tier != "B" || q.Observations["dedup"] != "broken" || len(q.Missing) != 1 || q.Missing[0] != "NO_DEDUP_WINDOW" || q.ConnectorID != "c1" {
		t.Fatalf("%+v %v", q, err)
	}
	req := <-got
	args, _ := req["args"].(map[string]any)
	if req["kind"] != "qualify" || len(args) != 2 || args["connector_id"] != "c1" || args["command"] != "fin.cmd.reverse" {
		t.Fatalf("%v", req)
	}
}

func TestAnAnswerWithAnUnknownTierOrProbeWordIsAnErrorAndNeverATier(t *testing.T) {
	for name, body := range map[string]string{
		"tier":        `"tier":"S","observations":{"atomic":"held"},"missing":[]`,
		"no tier":     `"observations":{"atomic":"held"},"missing":[]`,
		"probe word":  `"tier":"A","observations":{"atomic":"great"},"missing":[]`,
		"no probes":   `"tier":"A","missing":[]`,
		"wrong conn.": `"tier":"A","observations":{"atomic":"held"},"missing":[],"connector_id":"other"`,
	} {
		dir := jobDir(t)
		answerOnce(t, dir, func(id string, _ map[string]any) string {
			extra := ""
			if !strings.Contains(body, "connector_id") {
				extra = `"connector_id":"c1",`
			}
			return `{` + head(id) + `,` + extra + `"command":"fin.cmd.reverse","qualified_at":"2027-01-01T00:00:00Z","valid_until":"2027-01-31T00:00:00Z",` + body + `}`
		})
		if q, err := (JobPorts{J: newJob(dir, 5*time.Second)}).Qualifiers().Qualify(context.Background(), dep, "c1", "fin.cmd.reverse"); err == nil || q.Tier != "" {
			t.Errorf("%s: %+v %v", name, q, err)
		}
	}
}

func TestACommandTheTargetDoesNotOfferIsNamedAndOtherRefusalsAreJobRefusals(t *testing.T) {
	for word, want := range map[string]error{"COMMAND_NOT_OFFERED": ErrCommandNotOffered, "BAD_ARGUMENTS": ErrBadQualifyArguments, "QUALIFY_NOT_CONNECTED": ErrNoStack, "TARGET_UNREACHABLE": ErrTargetUnreachable} {
		dir := jobDir(t)
		answerOnce(t, dir, func(id string, _ map[string]any) string { return `{` + head(id) + `,"error":"` + word + `"}` })
		if _, err := (JobPorts{J: newJob(dir, 5*time.Second)}).Qualifiers().Qualify(context.Background(), dep, "c1", "fin.cmd.reverse"); !errors.Is(err, want) {
			t.Errorf("%s became %v", word, err)
		}
	}
}

type qualStub struct {
	q   Qualification
	err error
	got []string
}

func (s *qualStub) Qualify(_ context.Context, _ Deployment, c, cmd string) (Qualification, error) {
	s.got = append(s.got, c+"|"+cmd)
	return s.q, s.err
}

const quals = "/sandbox/api/v1/connectors/qualifications"

func TestTheRouteReturnsWhatWasMeasuredAndTakesNoTierOrDescription(t *testing.T) {
	s := &qualStub{q: Qualification{ConnectorID: "c1", Command: "fin.cmd.reverse", Tier: "A", QualifiedAt: "2027-01-01T00:00:00Z", ValidUntil: "2027-01-31T00:00:00Z", Observations: map[string]string{"atomic": "held"}, Missing: []string{}}}
	w := do(withPorts(Ports{Qualifier: s}), "POST", quals, `{"deployment_id":"dep_sbx","connector_id":"c1","command":"fin.cmd.reverse"}`)
	b := w.Body.String()
	for _, want := range []string{`"tier":"A"`, `"measured":true`, `"deployment_id":"dep_sbx"`, `"valid_until":"2027-01-31T00:00:00Z"`, `"sandbox_only":true`} {
		if w.Code != 200 || !strings.Contains(b, want) {
			t.Fatalf("%q: %d %s", want, w.Code, b)
		}
	}
	for _, bad := range []string{`{"deployment_id":"dep_sbx","connector_id":"c1","command":"x","tier":"A"}`, `{"deployment_id":"dep_sbx","connector_id":"c1","command":"x","declared":{"atomic":true}}`, `{"deployment_id":"dep_sbx","connector_id":"","command":"x"}`, `{"deployment_id":"dep_sbx","connector_id":"a b","command":"x"}`, `{"deployment_id":"dep_sbx","connector_id":"c"}`} {
		if w := do(withPorts(Ports{Qualifier: s}), "POST", quals, bad); w.Code != 400 {
			t.Errorf("%s: %d", bad, w.Code)
		}
	}
	if len(s.got) != 1 {
		t.Fatalf("a bad body reached the port: %v", s.got)
	}
}

func TestTheRouteRefusesProductionAndOtherWorkspacesAndMapsTheRefusals(t *testing.T) {
	ok := `{"deployment_id":"dep_sbx","connector_id":"c1","command":"fin.cmd.reverse"}`
	s := &qualStub{}
	if w := do(withPorts(Ports{Qualifier: s}), "POST", quals, `{"deployment_id":"dep_prod","connector_id":"c1","command":"x"}`); w.Code != 403 || len(s.got) != 0 {
		t.Errorf("production: %d", w.Code)
	}
	if w := do(withPorts(Ports{Qualifier: s}), "POST", quals, `{"deployment_id":"dep_else","connector_id":"c1","command":"x"}`); w.Code != 404 || len(s.got) != 0 {
		t.Errorf("another workspace: %d", w.Code)
	}
	if w := do(withPorts(Ports{}), "POST", quals, ok); w.Code != 503 {
		t.Errorf("no port: %d", w.Code)
	}
	for _, c := range []struct {
		err  error
		code int
		word string
	}{{ErrCommandNotOffered, 409, "COMMAND_NOT_OFFERED"}, {ErrTargetUnreachable, 503, "SANDBOX_UNAVAILABLE"}, {ErrNoStack, 503, "SANDBOX_UNAVAILABLE"}, {errors.New("x"), 503, "SANDBOX_UNAVAILABLE"}} {
		w := do(withPorts(Ports{Qualifier: &qualStub{err: c.err}}), "POST", quals, ok)
		if w.Code != c.code || !strings.Contains(w.Body.String(), c.word) || strings.Contains(w.Body.String(), `"tier"`) {
			t.Errorf("%v: %d %s", c.err, w.Code, w.Body.String())
		}
	}
}
