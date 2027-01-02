package chain_test

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// REC-18, A1136 (D8; OD-P-187; REQ-AUD-001; AGENT-15): every writer of a Record event puts on the event the version the contract table gives its type. The test reads the non-test Go
// sources under services/core with go/ast; no writer is run. It finds every `chain.Event{...}` composite literal, takes the EventType and the SchemaVersion it names and compares
// them with contracts.EventSchemaVersions.
//
// How a value is resolved (nothing is guessed):
//   - a string literal, or an identifier or `pkg.Name` that is a string constant of this module, gives its value;
//   - an EventType that is a parameter of the enclosing function is followed to the arguments of every call of that function (by name, in the same package), up to four calls deep;
//   - an absent SchemaVersion, or "", is the chain default (record/chain/version.go, versionOf): "3.0" for a type of record-event.v3, "4.0" for a type only record-event.v4 has,
//     "6.0" for a type only record-event.v6 has (the three Mode 2 types, which the table lists at 6.0, A1680);
//   - anything else is NOT resolved. A writer that is not resolved fails unless it is listed in declaredWriters, with the types it writes, and those are then held to the table.
// A writer whose version disagrees with the table fails unless it is listed in knownDisagreements, which names its owner and the task that fixes it. A listed disagreement that no
// longer exists fails too, so the list cannot rot.

const (
	modulePath = "github.com/Noemai-org/noema/services/core"
	maxDepth   = 4 // calls followed from a parameter to its arguments
)

// declaredWriters are the writers whose event type this test cannot resolve from the source. Each names the types it writes (the test checks them against the table) and the reason.
var declaredWriters = map[string]declared{
	"proposalgateway/security.go:securityEvent": {types: []string{"SECURITY_EVENT"}, versionFromTable: true,
		reason: "BEN-39 P7b: the version is contracts.EventMinor(SECURITY_EVENT) at run time, or major 6 for the three kinds only record-event.v6 lists (DELEGATION_INVALID, CREDENTIAL_REVOKED, PROPOSAL_REPLAYED); the package's database test decodes the signed body and compares the version"},
	"execution/ledger/ledger.go:record": {types: []string{"REVALIDATION_FAILED", "REVALIDATION_PASSED", "SECURITY_EVENT", "GRANT_VOIDED", "GRANT_SPENT", "DISPATCH_ATTEMPTED", "RECEIPT", "EFFECT_SLOT_DISPATCHED"}, versionFromTable: true,
		reason: "Ledger.record takes the event type from its callers (Append's controller.Event, Void, Spend, Complete) and the version from contracts.EventMinor at run time (A1136, A1154); the package's own database tests decode the signed body of REVALIDATION_FAILED and GRANT_VOIDED and compare it with the table"},
	"outcome/postremedy/writer.go:appendEvent": {versionFromTable: true,
		reason: "OUT-06 (A1136, A1133): the post-remedy writer takes the SchemaVersion of each of its three events from contracts.EventMinor(type), never from a literal; the types resolve from its callers"},
	"trust/recorder/state_events.go:AppendCandidatesResolved": {types: []string{"CANDIDATES_RESOLVED"},
		reason: "the event type is the constant candidaterank.EventType (platform/candidaterank/share.go), which the walk does not resolve across packages; the writer names no SchemaVersion, so the chain default applies and the test holds it to the table (A1290)"},
	"internal/testpg/consoleseed/consoleseed.go:Seed": {types: []string{"INPUT_RECEIVED", "DECISION_MADE"},
		reason: "SYNTHETIC test seed of the console screens: appends the Record events of a set of requests through the real appender; the type is a field of its fixture rows, and the version is the chain default or contracts.EventMinor of the type"},
	"trust/exposure/meter.go:append": {types: []string{"EXPOSURE_RESERVED", "EXPOSURE_RELEASED", "EXPOSURE_RECORDED"}, versionFromTable: true,
		reason: "Meter.append takes the event type from its three callers (Reserve, Release, ReleaseExpiredGrant, RecordLate) and the version from contracts.EventMinor at run time (A1136); the package's own database tests decode the column and the signed body"},
	"execution/slotsettle/settle.go:move": {types: []string{"EFFECT_SLOT_APPLIED", "EFFECT_SLOT_UNKNOWN"}, versionFromTable: true,
		reason: "Settler.move takes the event type from payloadOf and the version from contracts.EventMinor at run time (A1136); the package's own database tests decode the signed body of both events and compare it with the table"},
}

// knownDisagreements are writers on this branch whose version is not the table's. Key: "<file>:<function>:<EVENT_TYPE>".
var knownDisagreements = map[string]string{
	// R17 (2 Jan 2027): a refusal whose reason is a code of enums.v7 is written at major 7 (record-event.v7.json). The table is record-event-versions.v2, whose entries admit major 4 and 6.0 only; a
	// table that lists 7.0 is a new major of the table (AGENT-15), which is a change request of its own: owner G2, task TRU-14, [OPEN] OD-P-425.
	"trust/recorder/trust_refused.go:appendTrustRefused:TRUST_REFUSED": "G2, TRU-14: the table has no major 7 yet (record-event-versions.v3)",
	// R16 (2 Jan 2027): Trust writes ACTION_HELD and HOLD_EXPIRED at major 8 (record-event.v8.json, BO2). The table lists no major 8 type: the table's next major is a change request of its own, owner G2.
	"orchestrator/portadapters/trust/holds/holds.go:Admit:ACTION_HELD":   "G2, TRU-14: the table has no major 8 yet (record-event-versions.v3)",
	"orchestrator/portadapters/trust/holds/holds.go:expire:HOLD_EXPIRED": "G2, TRU-14: the table has no major 8 yet (record-event-versions.v3)",
}

type declared struct {
	types  []string
	reason string
	// versionFromTable marks a writer whose SchemaVersion is not a constant because it is read from contracts.EventMinor(eventType): the table agrees with itself by construction, so the test checks
	// that the function really calls contracts.EventMinor and that every type it writes is in the table.
	versionFromTable bool
}

type writerLit struct {
	file, fn string
	line     int
	typeExpr ast.Expr
	verExpr  ast.Expr // nil when the literal names no SchemaVersion
	pkg      *pkgIndex
	fnDecl   *ast.FuncDecl
}

type pkgIndex struct {
	dir    string
	consts map[string]string
	calls  map[string][]*ast.CallExpr // callee name -> calls anywhere in the package
}

type walker struct {
	root     string
	fset     *token.FileSet
	pkgs     map[string]*pkgIndex
	imports  map[string]map[string]string // file -> local name -> import path
	funcOf   map[*ast.CallExpr]*ast.FuncDecl
	chainDir string
}

func newWalker() *walker {
	root := filepath.Join("..", "..")
	return &walker{root: root, fset: token.NewFileSet(), pkgs: map[string]*pkgIndex{}, imports: map[string]map[string]string{}, funcOf: map[*ast.CallExpr]*ast.FuncDecl{},
		chainDir: filepath.Join(root, "record", "chain")}
}

func TestEveryWriterPutsTheVersionOfTheTable(t *testing.T) {
	w := newWalker()
	files := w.parse(t)
	var lits []writerLit
	for _, f := range files {
		lits = append(lits, w.literals(f)...)
	}
	if len(lits) < 20 {
		t.Fatalf("found only %d writers under services/core: the walk is broken", len(lits))
	}
	v3 := v3Types(t)
	seen := map[string]bool{}
	for _, l := range lits {
		types, resolved := w.literalTypes(l)
		version, versionOK := w.version(l.verExpr, l.pkg, l.file)
		name := fmt.Sprintf("%s:%d %s", l.file, l.line, l.fn)
		d, declaredOK := declaredWriters[l.file+":"+l.fn]
		fromTable := declaredOK && d.versionFromTable && l.verExpr != nil && !versionOK
		if fromTable && !callsEventMinor(l.fnDecl) {
			t.Errorf("%s: declared as taking its version from the table, but the function does not call contracts.EventMinor", name)
			continue
		}
		if !resolved {
			ok := declaredOK
			if !ok {
				t.Errorf("%s: the event type is not a constant and not a parameter every caller fills with one; declare the writer in declaredWriters with the types it writes (resolved so far: %v)", name, types)
				continue
			}
			types = dedupe(append(types, d.types...))
		}
		for _, eventType := range types {
			v := version
			switch {
			case fromTable:
				if _, ok := contracts.EventMinor(eventType); !ok {
					t.Errorf("%s: event type %q has no entry in contracts/record-event-versions.json", name, eventType)
				}
				continue
			case !versionOK:
				t.Errorf("%s: %s: the SchemaVersion is not a constant", name, eventType)
				continue
			case v == "":
				v = chainDefault(eventType, v3)
			}
			allowed, ok := contracts.EventSchemaVersions(eventType)
			key := l.file + ":" + l.fn + ":" + eventType
			if !ok {
				// A type of a major the table does not list yet (the hold types of record-event.v8) is a listed disagreement, with an owner; an unlisted one fails.
				if _, known := knownDisagreements[key]; known {
					seen[key] = true
					continue
				}
				t.Errorf("%s: event type %q has no entry in contracts/record-event-versions.json", name, eventType)
				continue
			}
			if !contains(allowed, v) {
				seen[key] = true
				if _, known := knownDisagreements[key]; !known {
					t.Errorf("%s: writes %s as schema_version %q; the table says %v (A1136)", name, eventType, v, allowed)
				}
			}
		}
	}
	for key, why := range knownDisagreements {
		if !seen[key] {
			t.Errorf("knownDisagreements lists %s (%s), and that writer now agrees with the table or is gone: remove the entry", key, why)
		}
	}
	for key := range declaredWriters {
		found := false
		for _, l := range lits {
			found = found || l.file+":"+l.fn == key
		}
		if !found {
			t.Errorf("declaredWriters lists %s, which is not a writer any more: remove the entry", key)
		}
	}
}

func TestTheWalkSeesTheWritersItMustCheck(t *testing.T) { // the test above is not vacuous: the writers of the three powers are among those it found
	w := newWalker()
	var files []string
	for _, f := range w.parse(t) {
		files = append(files, f.path)
	}
	for _, want := range []string{"trust/recorder/recorder.go", "execution/ledger/ledger.go", "outcome/store/store.go"} {
		found := false
		for _, f := range files {
			found = found || strings.HasSuffix(f, filepath.FromSlash(want))
		}
		if !found {
			t.Errorf("the walk did not read %s", want)
		}
	}
}

type parsedFile struct {
	path string
	ast  *ast.File
	pkg  *pkgIndex
}

func (w *walker) parse(t *testing.T) []parsedFile {
	t.Helper()
	var out []parsedFile
	err := filepath.WalkDir(w.root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(w.root, path)
		if d.IsDir() {
			switch d.Name() {
			case "testdata", "vendor", ".git":
				return filepath.SkipDir
			}
			if rel == filepath.Join("internal", "contracts") || path == w.chainDir {
				return filepath.SkipDir // generated types; and the package that defines Event
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(w.fset, path, nil, 0)
		if err != nil {
			return err
		}
		dir := filepath.Dir(path)
		p := w.pkgs[dir]
		if p == nil {
			p = &pkgIndex{dir: dir, consts: map[string]string{}, calls: map[string][]*ast.CallExpr{}}
			w.pkgs[dir] = p
		}
		out = append(out, parsedFile{path: filepath.ToSlash(rel), ast: f, pkg: p})
		w.imports[filepath.ToSlash(rel)] = importsOf(f)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range out {
		for _, d := range f.ast.Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.CONST {
				indexConsts(g, f.pkg)
			}
		}
		for _, d := range f.ast.Decls {
			fd, _ := d.(*ast.FuncDecl)
			ast.Inspect(d, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok {
					w.funcOf[c] = fd
					if name := calleeName(c); name != "" {
						f.pkg.calls[name] = append(f.pkg.calls[name], c)
					}
				}
				return true
			})
		}
	}
	return out
}

func importsOf(f *ast.File) map[string]string {
	m := map[string]string{}
	for _, im := range f.Imports {
		p, _ := strconv.Unquote(im.Path.Value)
		name := filepath.Base(p)
		if im.Name != nil {
			name = im.Name.Name
		}
		m[name] = p
	}
	return m
}

// indexConsts records the string constants of a const block, following one identifier to another in the same block.
func indexConsts(g *ast.GenDecl, p *pkgIndex) {
	for _, s := range g.Specs {
		vs := s.(*ast.ValueSpec)
		for i, n := range vs.Names {
			if i >= len(vs.Values) {
				continue
			}
			if v, ok := stringOf(vs.Values[i]); ok {
				p.consts[n.Name] = v
			} else if id, ok := vs.Values[i].(*ast.Ident); ok {
				if v, ok := p.consts[id.Name]; ok {
					p.consts[n.Name] = v
				}
			}
		}
	}
}

func stringOf(e ast.Expr) (string, bool) {
	if b, ok := e.(*ast.BasicLit); ok && b.Kind == token.STRING {
		v, err := strconv.Unquote(b.Value)
		return v, err == nil
	}
	if c, ok := e.(*ast.CallExpr); ok && len(c.Args) == 1 { // a typed constant: Type("VALUE")
		return stringOf(c.Args[0])
	}
	return "", false
}

func calleeName(c *ast.CallExpr) string {
	switch f := c.Fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}

// literals returns the chain.Event composite literals of a file, with the function that holds each.
func (w *walker) literals(f parsedFile) []writerLit {
	var out []writerLit
	imp := w.imports[f.path]
	isEvent := func(e ast.Expr) bool {
		s, ok := e.(*ast.SelectorExpr)
		if !ok || s.Sel.Name != "Event" {
			return false
		}
		id, ok := s.X.(*ast.Ident)
		return ok && imp[id.Name] == modulePath+"/record/chain"
	}
	for _, d := range f.ast.Decls {
		fd, _ := d.(*ast.FuncDecl)
		name := "(package level)"
		if fd != nil {
			name = fd.Name.Name
		}
		ast.Inspect(d, func(n ast.Node) bool {
			cl, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			targets := []*ast.CompositeLit{}
			switch {
			case isEvent(cl.Type):
				targets = append(targets, cl)
			default:
				if at, ok := cl.Type.(*ast.ArrayType); ok && isEvent(at.Elt) { // []chain.Event{{...}}
					for _, e := range cl.Elts {
						if inner, ok := e.(*ast.CompositeLit); ok && inner.Type == nil {
							targets = append(targets, inner)
						}
					}
				}
			}
			for _, lit := range targets {
				if len(lit.Elts) == 0 {
					continue // chain.Event{}: the zero value an error return carries
				}
				l := writerLit{file: f.path, fn: name, line: w.fset.Position(lit.Pos()).Line, pkg: f.pkg, fnDecl: fd}
				for _, e := range lit.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						switch kv.Key.(*ast.Ident).Name {
						case "EventType":
							l.typeExpr = kv.Value
						case "SchemaVersion":
							l.verExpr = kv.Value
						}
					}
				}
				out = append(out, l)
			}
			return true
		})
	}
	return out
}

// literalTypes resolves the types of a writer. A literal that names no EventType takes them from the assignments `x.EventType = value` of its function.
func (w *walker) literalTypes(l writerLit) ([]string, bool) {
	if l.typeExpr != nil {
		return w.eventTypes(l.typeExpr, l.fnDecl, l.pkg, 0)
	}
	if l.fnDecl == nil {
		return nil, false
	}
	var out []string
	complete, found := true, false
	ast.Inspect(l.fnDecl.Body, func(n ast.Node) bool {
		a, ok := n.(*ast.AssignStmt)
		if !ok || len(a.Lhs) != len(a.Rhs) {
			return true
		}
		for i, lhs := range a.Lhs {
			if s, ok := lhs.(*ast.SelectorExpr); ok && s.Sel.Name == "EventType" {
				got, ok := w.eventTypes(a.Rhs[i], l.fnDecl, l.pkg, 0)
				out, complete, found = append(out, got...), complete && ok, true
			}
		}
		return true
	})
	return dedupe(out), complete && found
}

// eventTypes resolves an EventType expression to the types it can take. The second result is false when some value could not be resolved; the first still holds the others.
func (w *walker) eventTypes(e ast.Expr, fd *ast.FuncDecl, p *pkgIndex, depth int) ([]string, bool) {
	if e == nil {
		return nil, false
	}
	if v, ok := stringOf(e); ok {
		return []string{v}, true
	}
	x, ok := e.(*ast.Ident)
	if !ok {
		return nil, false
	}
	if v, ok := p.consts[x.Name]; ok {
		return []string{v}, true
	}
	if fd == nil || depth >= maxDepth {
		return nil, false
	}
	idx, ok := paramIndex(fd, x.Name)
	calls := p.calls[fd.Name.Name]
	if !ok || len(calls) == 0 {
		return nil, false
	}
	var out []string
	complete := true
	for _, c := range calls {
		if idx >= len(c.Args) {
			complete = false
			continue
		}
		got, ok := w.eventTypes(c.Args[idx], w.funcOf[c], p, depth+1)
		out, complete = append(out, got...), complete && ok
	}
	return dedupe(out), complete
}

func paramIndex(fd *ast.FuncDecl, name string) (int, bool) {
	i := 0
	for _, f := range fd.Type.Params.List {
		for _, n := range f.Names {
			if n.Name == name {
				return i, true
			}
			i++
		}
		if len(f.Names) == 0 {
			i++
		}
	}
	return 0, false
}

// version resolves a SchemaVersion expression: ("", true) for an absent one, (value, true) for a constant, ("", false) for anything else.
func (w *walker) version(e ast.Expr, p *pkgIndex, file string) (string, bool) {
	if e == nil {
		return "", true
	}
	if v, ok := stringOf(e); ok {
		return v, true
	}
	switch x := e.(type) {
	case *ast.Ident:
		v, ok := p.consts[x.Name]
		return v, ok
	case *ast.SelectorExpr:
		id, ok := x.X.(*ast.Ident)
		if !ok {
			return "", false
		}
		path, ok := w.imports[file][id.Name]
		if !ok || !strings.HasPrefix(path, modulePath+"/") {
			return "", false
		}
		q := w.pkgs[filepath.Join(w.root, strings.TrimPrefix(path, modulePath+"/"))]
		if q == nil {
			return "", false
		}
		v, ok := q.consts[x.Sel.Name]
		return v, ok
	}
	return "", false
}

// callsEventMinor reports whether the function calls contracts.EventMinor.
func callsEventMinor(fd *ast.FuncDecl) bool {
	if fd == nil || fd.Body == nil {
		return false
	}
	found := false
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && calleeName(c) == "EventMinor" {
			found = true
		}
		return !found
	})
	return found
}

// chainDefault is the version the chain writer gives eventType when the caller names none (record/chain/version.go, versionOf): "3.0" for a type of record-event.v3,
// "6.0" for a type only record-event.v6 has (A1680), "4.0" for every other type.
func chainDefault(eventType string, v3 map[string]bool) string {
	if v3[eventType] {
		return chain.SchemaVersion
	}
	for _, e := range chain.EventTypesV4() {
		if e == eventType {
			return chain.SchemaVersionV4
		}
	}
	for _, e := range chain.EventTypesV6() {
		if e == eventType {
			return chain.SchemaVersionV6
		}
	}
	return chain.SchemaVersionV4
}

func v3Types(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "schemas", "record-event.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Defs struct {
			Type struct {
				Enum []string `json:"enum"`
			} `json:"RecordEventType"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, e := range doc.Defs.Type.Enum {
		out[e] = true
	}
	return out
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func dedupe(xs []string) []string {
	sort.Strings(xs)
	out := xs[:0]
	for i, x := range xs {
		if i == 0 || x != xs[i-1] {
			out = append(out, x)
		}
	}
	return out
}
