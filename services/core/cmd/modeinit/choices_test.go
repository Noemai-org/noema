package main

// EXE-18, A1855 (REQ-TRU-017, REQ-AUD-001, REQ-SEC-004): the provisioning command chooses where handoffs go before it sets a mode, through the settings store and its Record event, and never over an
// operator's choice. SYNTHETIC.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

const (
	consoleChoice   = `{"schema_version":"1.0","capability_id":"","expected_version":0,"destination":"CONSOLE_ONLY","label":"SYNTHETIC console"}`
	connectorChoice = `{"schema_version":"1.0","capability_id":"tst.cap.example_write","expected_version":0,"destination":"CONNECTOR","connector_id":"synthetic_kind","channel_ref":"desk","label":"SYNTHETIC desk"}`
)

func TestTheChoicesAreMadeOnceBeforeTheModesAndAreOnTheRecord(t *testing.T) {
	w := newWorld(t, true)
	w.choices = `[` + consoleChoice + `,` + connectorChoice + `]`
	for i := 0; i < 2; i++ { // the second run changes nothing
		if code, _, errOut := w.runWith(`[`+seedA+`]`, goodArgs(), opens(w)); code != exitDone || errOut != "" {
			t.Fatalf("run %d: exit %d %q", i, code, errOut)
		}
	}
	if n := w.count(`SELECT count(*) FROM handoff_setting WHERE tenant_id = 'ten_aa'`); n != 2 {
		t.Errorf("%d choices, want 2", n)
	}
	var kinds string
	if err := w.admin.QueryRow(context.Background(), `SELECT string_agg(coalesce(payload->>'config', 'MODE') || ' ' || actor, ',' ORDER BY seq) FROM record_event WHERE tenant_id = 'ten_aa' AND event_type = 'CONFIG_CHANGED'`).Scan(&kinds); err != nil {
		t.Fatal(err)
	}
	if want := "HANDOFF_SETTING operator:provisioner_1"; !strings.HasPrefix(kinds, want+","+want+",") || strings.Count(kinds, "HANDOFF_SETTING") != 2 {
		t.Errorf("events %s; want the two choices first and once", kinds)
	}
	if n := w.count(`SELECT count(*) FROM handoff_setting WHERE tenant_id = 'ten_bb'`); n != 0 {
		t.Errorf("another tenant has %d choices", n)
	}
}

func TestAHandoffsFileThatCannotBeUsedTouchesNothing(t *testing.T) {
	w := newWorld(t, true)
	opened := false
	open := func(context.Context, settings) (*modestore.Store, func(), error) {
		opened = true
		return w.store, func() {}, nil
	}
	for name, file := range map[string]string{
		"nothing": ``, "null": `null`, "one object": consoleChoice, "a null item": `[null]`, "text after": `[` + consoleChoice + `] x`, "a choice twice": `[` + consoleChoice + `,` + consoleChoice + `]`,
		"a later version": `[` + strings.Replace(consoleChoice, `"expected_version":0`, `"expected_version":1`, 1) + `]`,
		"a tenant":        `[` + strings.Replace(consoleChoice, `{`, `{"tenant_id":"ten_bb",`, 1) + `]`,
		"no channel":      `[` + strings.Replace(connectorChoice, `"channel_ref":"desk",`, ``, 1) + `]`,
		"too large":       `[` + consoleChoice + strings.Repeat(` `, maxSeedBytes) + `]`,
	} {
		w.choices = file
		if code, out, _ := w.runWith(`[`+seedA+`]`, goodArgs(), open); code != exitUsage || out != "" || opened {
			t.Errorf("%s: exit %d out %q opened %v", name, code, out, opened)
		}
	}
	if n := w.count(`SELECT count(*) FROM record_event WHERE event_type = 'CONFIG_CHANGED'`); n != 0 {
		t.Errorf("%d events", n)
	}
}

func TestAChoiceThatFailsStopsTheRunBeforeAnyMode(t *testing.T) { // fail closed, AGENT-13
	w := newWorld(t, true)
	w.choices = `[` + consoleChoice + `]`
	broken := *w.store
	broken.Logins = brokenLogins{}
	open := func(context.Context, settings) (*modestore.Store, func(), error) { return &broken, func() {}, nil }
	code, out, errOut := w.runWith(`[`+seedA+`]`, goodArgs(), open)
	if code != exitFailure || out != "" || !strings.Contains(errOut, "no mode was set") || strings.Contains(errOut, "SECRET-VALUE") {
		t.Errorf("exit %d out %q err %q", code, out, errOut)
	}
}

type brokenLogins struct{}

func (brokenLogins) For(string) (modestore.Beginner, error) { return nil, errors.New("SECRET-VALUE") }

func TestTheBenchHandoffsFileIsTheConsoleAlone(t *testing.T) { // no outbound route in the bench (A1877)
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "synthetic", "modes", "bench_handoffs.synthetic.json"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseChoices(raw)
	if err != nil || len(got) != 1 || got[0].CapabilityId != "" || got[0].Destination != "CONSOLE_ONLY" || got[0].ConnectorId != nil {
		t.Fatalf("%+v %v", got, err)
	}
}
