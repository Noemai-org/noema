package bridge_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// EXE-16 (N4; REQ-EXE-011; INV-14; A849, A850): a ratchet on capability identifiers in execution code.
//
// REQ-EXE-011 ends with "No capability id, parameter name or status literal appears in the execution code", and EXE-16 gets there by binding through the
// pack's capability descriptors. Until that build lands, the literals that exist today are pinned here, so none can be added (report-only in spirit: it blocks
// growth, never removal). EXE-16 empties pinnedCapabilityLiterals and then deletes the pin in favour of a zero assertion.
var capabilityLiteral = regexp.MustCompile(`"[a-z]{2,8}\.cap\.[a-z_]+"`)

// Each entry is the file and the literal with its pack prefix dropped (the part from "cap." on), so this test names no pack.
var pinnedCapabilityLiterals = []string{
	"dispatch.go: cap.create_escalation_case",
	"dispatch.go: cap.log_complaint_reference",
	"dispatch.go: cap.record_investigation_evidence",
	"dispatch.go: cap.route_to_internal_owner",
}

var packPrefix = regexp.MustCompile(`^"[a-z]{2,8}\.`)

func TestNoNewCapabilityLiteralAppearsInExecutionCode(t *testing.T) { // REQ-EXE-011; INV-14
	root := filepath.Join("..") // services/core/execution
	var found []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range capabilityLiteral.FindAllString(string(src), -1) {
			found = append(found, filepath.Base(path)+": "+strings.TrimSuffix(packPrefix.ReplaceAllString(m, ""), `"`))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(found)
	pinned := append([]string(nil), pinnedCapabilityLiterals...)
	sort.Strings(pinned)
	have := map[string]bool{}
	for _, p := range pinned {
		have[p] = true
	}
	for _, f := range found {
		if !have[f] {
			t.Errorf("a new capability literal in execution code: %s (bind through the pack's descriptor, REQ-EXE-011)", f)
		}
	}
}
