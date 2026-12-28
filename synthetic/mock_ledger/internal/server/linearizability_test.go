package server

// D7 (DEC-2026-10-20), PERD §27.3; INV-07, INV-17, REQ-EXE-003: concurrent operation histories of the write target, recorded under its own faults, are checked by a Porcupine-style checker. Any history that
// is not linearizable fails the build. Moved here from the retired case system (EXE-16, A2307 to A2310). SYNTHETIC.
//
// One subject is one record of the ledger with one correction slot. Two idempotency keys race for the slot (`main` and `rival`), each with two payloads, so a key can also be reused with another payload.
// The operations are the ones the core's connector performs (apply with a key and an expected version, find an effect by its key, read the record), and an outside writer that moves the version.
// Operations on different subjects are independent, so each subject's history is checked alone.

import (
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_ledger/internal/lincheck"
)

type lIn struct {
	subject  string
	kind     string // apply, find, read, touch
	key      string // apply, find
	variant  int    // apply: which payload
	expected int64  // apply
}

type lOut struct {
	result  string // the contract's result of an apply or a find
	code    string // the refusal's code
	effect  string // the effect's reference
	version int64  // read: the version; a version conflict: the current one it names
	holder  string // read: the key of the one correction, "" for none
}

type subjectState struct {
	version int64
	holder  string // the key whose effect took the slot
	variant int
	effect  string // "" until some answer reveals it
}

// adopt records the effect's reference the first time an answer shows it, and reports a contradiction afterwards.
func (s *subjectState) adopt(ref string) bool {
	if s.effect == "" {
		s.effect = ref
	}
	return ref != "" && s.effect == ref
}

// applied is the specification of one apply: the order of the checks is the contract's.
func (s subjectState) applied(in lIn, out lOut, pending bool) (any, bool) {
	ok := true
	switch {
	case s.holder == in.key && s.variant == in.variant:
		ok = pending || out.result == "DUPLICATE" && s.adopt(out.effect)
	case s.holder == in.key:
		ok = pending || out.result == "REFUSED" && out.code == "IDEMPOTENCY_CONFLICT"
	case s.holder != "":
		ok = pending || out.result == "REFUSED" && out.code == "REMEDY_SLOT_TAKEN"
	case in.expected != s.version:
		ok = pending || out.result == "VERSION_CONFLICT" && out.version == s.version
	default:
		s.holder, s.variant, s.version = in.key, in.variant, s.version+1
		ok = pending || out.result == "APPLIED" && s.adopt(out.effect)
	}
	return s, ok
}

var ledgerModel = lincheck.Model{
	Init: func() any { return subjectState{version: 1} },
	Key:  func(s any) string { return fmt.Sprintf("%+v", s.(subjectState)) },
	Step: func(state, input, output any, pending bool) (any, bool) {
		st, in := state.(subjectState), input.(lIn)
		var out lOut
		if !pending {
			out = output.(lOut)
		}
		switch in.kind {
		case "apply":
			return st.applied(in, out, pending)
		case "touch":
			st.version++
			return st, true
		case "read":
			return st, pending || out.version == st.version && out.holder == st.holder
		}
		switch { // find: NOT_YET_KNOWN claims nothing, so it is always allowed here; the quiet run shows it is never given for a key with nothing in flight
		case pending || out.result == "NOT_YET_KNOWN":
			return st, true
		case st.holder == in.key:
			return st, out.result == "FOUND" && st.adopt(out.effect)
		}
		return st, out.result == "ABSENT_AUTHORITATIVE"
	},
}

type recorder struct {
	tick atomic.Int64
	mu   sync.Mutex
	ops  []lincheck.Operation
	seen map[string]int // how often each answer was given; "" is an operation with no definitive answer
	lost []string
}

func (r *recorder) add(client int, in lIn, out lOut, lost string, call int64) {
	op := lincheck.Operation{ClientID: client, Input: in, Output: out, Call: call, Pending: lost != ""}
	if !op.Pending {
		op.Return = r.tick.Add(1)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ops = append(r.ops, op)
	if op.Pending {
		r.lost = append(r.lost, in.kind+": "+lost)
		r.seen[""]++
		return
	}
	r.seen[strings.TrimSpace(out.result+" "+out.code)]++
}

// lKey is the idempotency key of one name on one subject.
func lKey(subject, name string) string {
	return "idk_v1_" + fmt.Sprintf("%064x", []byte(name+subject))[:64]
}

type client struct {
	http       *http.Client
	ts, truth  *httptest.Server
	touchCount atomic.Int64
}

// send gives the decoded answer, or why there is no definitive one.
func (c *client) send(method, url, cred, body string) (map[string]any, string) {
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		return nil, err.Error()
	}
	req.Header.Set("Authorization", "Bearer "+cred)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err.Error()
	}
	defer func() { _ = resp.Body.Close() }() // read to the end below; a close error changes no answer
	raw, err := io.ReadAll(resp.Body)
	var out map[string]any
	if err != nil || resp.StatusCode != 200 || json.Unmarshal(raw, &out) != nil {
		return nil, fmt.Sprintf("status %d %s", resp.StatusCode, raw)
	}
	return out, ""
}

func (c *client) fault(kind, subject string) string {
	_, lost := c.send("POST", c.truth.URL+"/control/v1/faults", benchCred, faultBody(fmt.Sprintf("fp-%d", c.touchCount.Add(1)), kind, subject, map[string]any{}, 1))
	return lost
}

func number(token any) int64 {
	s, _ := token.(string)
	n, _ := strconv.ParseInt(strings.TrimPrefix(s, "v"), 10, 64)
	return n
}

func refOf(effect any) string {
	m, _ := effect.(map[string]any)
	s, _ := m["effect_ref"].(string)
	return s
}

// perform makes one operation and reads its answer.
func (c *client) perform(in lIn) (lOut, string) {
	switch in.kind {
	case "touch":
		return lOut{result: "TOUCHED"}, c.fault("outside_writer", in.subject)
	case "read":
		b, lost := c.send("GET", c.ts.URL+"/v1/records/"+in.subject+"?tenant_id="+tenant, readCred, "")
		out := lOut{result: "READ", version: number(b["version_token"])}
		if list, _ := b["corrections"].([]any); len(list) > 0 {
			out.holder, _ = list[0].(map[string]any)["idempotency_key"].(string)
			if len(list) > 1 {
				out.holder = "more than one correction"
			}
		}
		return out, lost
	case "find":
		b, lost := c.send("GET", c.ts.URL+"/v1/effects/"+in.key+"?tenant_id="+tenant+"&subject_ref="+in.subject, readCred, "")
		result, _ := b["result"].(string)
		return lOut{result: result, effect: refOf(b["effect"])}, lost
	}
	params := probeParams(subjectID(in.subject))
	if in.variant == 1 {
		params["optional_note"] = nil // the same key with another payload
	}
	body, _ := json.Marshal(map[string]any{"schema_version": "1.0", "operation": "apply", "kind": "request", "tenant_id": tenant, "subject_ref": in.subject, "command": probeCommand, "params": params,
		"idempotency_key": in.key, "expected_version": "v" + strconv.FormatInt(in.expected, 10), "slot_key": "fin.debit:" + subjectID(in.subject)})
	b, lost := c.send("POST", c.ts.URL+"/v1/apply", writeCred, string(body))
	out := lOut{version: number(b["current_version"]), effect: refOf(b["effect"]) + refOf(b["existing"])}
	out.result, _ = b["result"].(string)
	out.code, _ = b["code"].(string)
	return out, lost
}

func freshSubjects(t *testing.T, n int) (*client, []string) {
	t.Helper()
	ts, truth := newServer(t)
	c := &client{http: &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}, ts: ts, truth: truth}
	refs := make([]string, n)
	for i := range refs {
		b, lost := c.send("POST", truth.URL+"/control/v1/subjects", benchCred, "")
		if refs[i], _ = b["subject_ref"].(string); refs[i] == "" {
			t.Fatalf("no fresh subject: %v %s", b, lost)
		}
	}
	return c, refs
}

var writeFaults = []string{"commit_then_drop", "commit_then_fail", "unavailable", "rate_limited", "crash_midway"}

// workload runs `workers` concurrent clients for `perWorker` operations each over fresh subjects. With faults, one operation in six is preceded by a fault on the next apply of its subject.
func workload(t *testing.T, seed int64, workers, perWorker, subjects int, faults bool) *recorder {
	t.Helper()
	c, refs := freshSubjects(t, subjects)
	rec := &recorder{seen: map[string]int{}}
	var wg sync.WaitGroup
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rng := rand.New(rand.NewSource(seed*1000 + int64(w)))
			last := map[string]int64{}
			for range perWorker {
				ref := refs[rng.Intn(subjects)]
				in := lIn{subject: ref, kind: []string{"apply", "apply", "apply", "find", "find", "read", "touch"}[rng.Intn(7)], key: lKey(ref, []string{"main", "rival"}[rng.Intn(2)])}
				if in.kind == "apply" {
					in.expected, in.variant = max(last[ref], 1), rng.Intn(5)/4
					if rng.Intn(4) == 0 {
						in.expected = 1 + int64(rng.Intn(4))
					}
					if faults && rng.Intn(3) == 0 {
						if lost := c.fault(writeFaults[rng.Intn(len(writeFaults))], ref); lost != "" {
							t.Errorf("a fault was not armed: %s", lost)
						}
					}
				}
				call := rec.tick.Add(1)
				out, lost := c.perform(in)
				if lost == "" && out.version > 0 {
					last[ref] = out.version
				}
				rec.add(w, in, out, lost, call)
			}
		}()
	}
	wg.Wait()
	truthHoldsOneEffectAtMost(t, c, refs)
	return rec
}

// truthHoldsOneEffectAtMost reads the database's own story: whatever the clients saw, a subject never carries a second correction.
func truthHoldsOneEffectAtMost(t *testing.T, c *client, refs []string) {
	t.Helper()
	for _, ref := range refs {
		if out, lost := c.perform(lIn{subject: ref, kind: "read"}); lost != "" || out.holder == "more than one correction" {
			t.Fatalf("%s: %+v %s", ref, out, lost)
		}
	}
}

func judge(ops []lincheck.Operation) (string, lincheck.Result) {
	return lincheck.CheckPartitioned(ledgerModel, ops, func(o lincheck.Operation) string { return o.Input.(lIn).subject }, 0)
}

func checkHistory(t *testing.T, label string, rec *recorder) {
	t.Helper()
	failed, res := judge(rec.ops)
	if res.Inconclusive {
		t.Fatalf("%s: the checker ran out of budget on %s; an inconclusive history is a failure", label, failed)
	}
	if !res.Linearizable {
		t.Fatalf("%s: %s is NOT linearizable. Deepest prefix: %v", label, failed, res.Deepest)
	}
}

func TestLedgerHistoriesUnderFaultsAreLinearizable(t *testing.T) {
	total := map[string]int{}
	for seed := int64(1); seed <= 6; seed++ {
		rec := workload(t, seed, 8, 40, 8, true)
		checkHistory(t, fmt.Sprintf("seed %d", seed), rec)
		for k, n := range rec.seen {
			total[k] += n
		}
	}
	t.Logf("answers over all seeds: %v", total)
	for _, want := range []string{"", "APPLIED", "DUPLICATE", "VERSION_CONFLICT", "REFUSED IDEMPOTENCY_CONFLICT", "REFUSED REMEDY_SLOT_TAKEN", "FOUND", "ABSENT_AUTHORITATIVE"} {
		if total[want] == 0 {
			t.Errorf("the workload never met %q: it did not exercise faults and contention", want)
		}
	}
}

// With no fault loaded no answer is lost and none is unknown, and the order one client sees is the specification's exactly (REQ-TST-002).
func TestLedgerHistoriesWithoutFaultsAreLinearizable(t *testing.T) {
	rec := workload(t, 7, 8, 40, 6, false)
	checkHistory(t, "no faults", rec)
	if rec.seen[""] != 0 {
		t.Fatalf("%d operations lost their answer with no fault loaded: %v", rec.seen[""], rec.lost)
	}
	for seed := int64(100); seed < 106; seed++ {
		one := workload(t, seed, 1, 60, 4, seed%2 == 0)
		checkHistory(t, fmt.Sprintf("one client, seed %d", seed), one)
		if one.seen["NOT_YET_KNOWN"] != 0 {
			t.Fatalf("seed %d: one client with nothing in flight was told NOT_YET_KNOWN", seed)
		}
	}
}

// Each of many records meets, at one moment, two writes that expect its first version and an outside writer: a write that did not see the outside one must never be applied over it (INV-27).
func TestAWriteRacingAnOutsideWriterIsLinearizable(t *testing.T) {
	c, refs := freshSubjects(t, 150)
	rec := &recorder{seen: map[string]int{}}
	// The scheduler decides who wins a race, and a loaded runner can let the outside writer win every time (CI, 27 Dec 2026), so the order is also fixed for two thirds of the records: the writes first, then the outside writer, and the outside writer first, then the writes. The other third is the free race.
	for k, ref := range refs {
		writes := []lIn{{subject: ref, kind: "apply", key: lKey(ref, "main"), expected: 1}, {subject: ref, kind: "apply", key: lKey(ref, "rival"), expected: 1}}
		outside := []lIn{{subject: ref, kind: "touch"}, {subject: ref, kind: "touch"}}
		phases := [][]lIn{append(append([]lIn{}, writes...), outside...)}
		switch k % 3 {
		case 1:
			phases = [][]lIn{writes, outside}
		case 2:
			phases = [][]lIn{outside, writes}
		}
		for _, phase := range phases {
			start := make(chan struct{})
			var wg sync.WaitGroup
			for i, in := range phase {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					call := rec.tick.Add(1)
					out, lost := c.perform(in)
					rec.add(i, in, out, lost, call)
				}()
			}
			close(start)
			wg.Wait()
		}
		in := lIn{subject: ref, kind: "read"}
		call := rec.tick.Add(1)
		out, lost := c.perform(in)
		rec.add(0, in, out, lost, call)
	}
	checkHistory(t, "racing the outside writer", rec)
	if rec.seen["APPLIED"] == 0 || rec.seen["VERSION_CONFLICT"] == 0 {
		t.Fatalf("the race went one way only: %v", rec.seen)
	}
}

// The check can fail: one corrupted answer of a real history makes it non-linearizable.
func TestACorruptedLedgerHistoryIsRejected(t *testing.T) {
	rec := workload(t, 99, 6, 60, 6, false)
	checkHistory(t, "uncorrupted", rec)
	for name, c := range map[string]struct {
		of      string
		corrupt func(in lIn, out *lOut)
	}{
		"a version that skips ahead":              {"READ", func(_ lIn, o *lOut) { o.version += 500 }},
		"an effect found that was never made":     {"ABSENT_AUTHORITATIVE", func(_ lIn, o *lOut) { o.result, o.effect = "FOUND", "eff_ghost" }},
		"a duplicate reported as a second effect": {"DUPLICATE", func(_ lIn, o *lOut) { o.result, o.effect = "APPLIED", "eff_second" }},
		"a taken slot reported as applied":        {"REFUSED REMEDY_SLOT_TAKEN", func(_ lIn, o *lOut) { *o = lOut{result: "APPLIED", effect: "eff_second"} }},
		"a stale apply reported as applied":       {"VERSION_CONFLICT", func(_ lIn, o *lOut) { *o = lOut{result: "APPLIED", effect: "eff_stale"} }},
		"a lost effect reported as absent":        {"FOUND", func(_ lIn, o *lOut) { *o = lOut{result: "ABSENT_AUTHORITATIVE"} }},
	} {
		ops, done := append([]lincheck.Operation(nil), rec.ops...), false
		for i := len(ops) - 1; i >= 0 && !done; i-- { // the last one: a stale apply or an absence early on could be a true answer of another order
			out := ops[i].Output.(lOut)
			if done = strings.TrimSpace(out.result+" "+out.code) == c.of; done {
				c.corrupt(ops[i].Input.(lIn), &out)
				ops[i].Output = out
			}
		}
		if !done {
			t.Errorf("%s: the history had no %s to corrupt", name, c.of)
			continue
		}
		if _, res := judge(ops); res.Linearizable {
			t.Errorf("%s: the corruption was not detected", name)
		}
	}
}
