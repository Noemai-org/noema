package main

// TRU-22 (REQ-TRU-017; SoT v1.18 §39 "a capability is inactive until enabled"; AGENT-16): the seed file. It is a JSON array of mode-change-request.v1, read through the contract's own decoder, and it names every
// setting: there is no default mode, no wildcard and no "all capabilities". SYNTHETIC.

import (
	"strings"
	"testing"
)

const seedA = `{"schema_version":"1.0","capability_id":"tst.cap.example_write","segment":"","expected_version":0,"read_enabled":true,"write_mode":"ASSISTED"}`
const seedB = `{"schema_version":"1.0","capability_id":"tst.cap.other_write","segment":"","expected_version":0,"read_enabled":true,"write_mode":"SHADOW","not_before":"2026-12-23T00:00:00Z"}`

func TestTheSeedFileIsAnArrayOfModeChangeRequests(t *testing.T) {
	got, err := parseSeeds([]byte(`[` + seedA + `,` + seedB + `]`))
	if err != nil || len(got) != 2 || got[0].CapabilityId != "tst.cap.example_write" || got[1].NotBefore == nil {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err := parseSeeds([]byte(`[]`)); err != nil || len(got) != 0 {
		t.Errorf("an empty list seeds nothing and is valid: %+v %v", got, err)
	}
}

func TestASeedFileThatCouldSetMoreThanItNamesIsRefused(t *testing.T) { // never a default of GOVERNED
	for name, in := range map[string]string{
		"an object, not a list":       seedA,
		"not json":                    `[`,
		"empty":                       ``,
		"null":                        `null`,
		"a null item":                 `[null]`,
		"text after":                  `[` + seedA + `] x`,
		"two documents":               `[` + seedA + `][` + seedA + `]`,
		"a default member":            `[{"schema_version":"1.0","capability_id":"*","segment":"","expected_version":0,"read_enabled":true,"write_mode":"GOVERNED"}]`,
		"a tenant":                    `[` + strings.Replace(seedA, `"segment"`, `"tenant_id":"ten_bb","segment"`, 1) + `]`,
		"a waiver":                    `[` + strings.Replace(seedA, `"segment"`, `"founder_waiver":"DEC-2026-12-22-x","segment"`, 1) + `]`,
		"a default write mode":        `[{"schema_version":"1.0","capability_id":"tst.cap.a_b","segment":"","expected_version":0,"read_enabled":true}]`,
		"an expected version of one":  `[` + strings.Replace(seedA, `"expected_version":0`, `"expected_version":1`, 1) + `]`,
		"a capability twice":          `[` + seedA + `,` + seedA + `]`,
		"a capability that is no ID":  `[` + strings.Replace(seedA, `tst.cap.example_write`, `*`, 1) + `]`,
		"a capability with a segment": `[` + strings.Replace(seedA, `"segment":""`, `"segment":"gold"`, 1) + `]`,
		"write without read":          `[` + strings.Replace(seedA, `"read_enabled":true`, `"read_enabled":false`, 1) + `]`,
		"a time that is not UTC":      `[` + strings.Replace(seedB, `Z"`, `+01:00"`, 1) + `]`,
		"too large":                   `[` + seedA + strings.Repeat(` `, maxSeedBytes) + `]`,
	} {
		if _, err := parseSeeds([]byte(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestTheSeedErrorNamesNothingOfTheFile(t *testing.T) { // AGENT-13
	_, err := parseSeeds([]byte(`[{"capability_id":"SECRET-VALUE"}]`))
	if err == nil || strings.Contains(err.Error(), "SECRET-VALUE") {
		t.Fatalf("%v", err)
	}
}
