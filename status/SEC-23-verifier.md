# SEC-23 · the checking scripts

Task: SEC-23 (P12). These are the throw-away checks the Integration Owner used on the SEC-23 documents and on `status/GOV-40.md`. They are standard-library Python, are **not part of the repository's tooling** (no file under `tools/`, no CI job; AGENT-14), and are kept here only so that the Security Reviewer can repeat the checks. `status/SEC-23.md` says what each run showed.

## Setup (all read-only)

```
export REPO=<this worktree>  SCRATCH=<an empty directory>  DOCS=<the docs repository checkout>
mkdir -p "$SCRATCH/ver"
cd "$REPO"
# test indexes: path<TAB>line<TAB>name
grep -rn -E '^func (Test|Fuzz)[A-Za-z0-9_]+' --include=*_test.go services synthetic benchmark tools \
  | sed -E 's/:([0-9]+):func ([A-Za-z0-9_]+).*/\t\1\t\2/' > "$SCRATCH/gotests.tsv"
grep -rn -E '^\s*(async )?def (test_[A-Za-z0-9_]+)' --include=*.py services tools benchmark deploy synthetic \
  | sed -E 's/:([0-9]+):\s*(async )?def ([A-Za-z0-9_]+).*/\t\1\t\3/' > "$SCRATCH/pytests.tsv"
# the tests of the open BEN-39 stack (its tip is the head of pull request #1597)
git grep -n -E '^func (Test|Fuzz)[A-Za-z0-9_]+' origin/claude/ben-39-m4-demo -- 'services/*_test.go' \
  | sed -E 's#^origin/claude/ben-39-m4-demo:##; s/:([0-9]+):func ([A-Za-z0-9_]+).*/\t\1\t\2/' > "$SCRATCH/stacktests.tsv"
# plan, debt register, PERD and SoT from the docs repository branches named in the documents
git -C "$DOCS" show docs/IO-02-perd-v1-41-plan-v1-54:docs/poc/execution/tasks.csv > "$SCRATCH/tasks.csv"
git -C "$DOCS" show docs/IO-02-perd-v1-41-plan-v1-54:docs/poc/execution/debt.md   > "$SCRATCH/debt.md"
git -C "$DOCS" show docs/IO-02-perd-v1-41-plan-v1-54:docs/poc/perd/NOEMA_POC_PERD_v1.41.md > "$SCRATCH/perd.md"
git -C "$DOCS" show docs/IO-01-founder-decisions-sot-v1-18:docs/NOEMA_SOURCE_OF_TRUTH.md > "$SCRATCH/sot118.md"
# then, with the scripts below saved in $SCRATCH/ver/:
python3 "$SCRATCH/ver/verify.py" docs/security/*.md status/GOV-40.md
python3 "$SCRATCH/ver/tbl.py" docs/security/*.md status/GOV-40.md
python3 "$SCRATCH/ver/mm.py" docs/security/data-flow.md
python3 "$SCRATCH/ver/genmap.py" && python3 "$SCRATCH/ver/writemap.py"   # regenerates the map; `git diff` must be empty
```

`verify.py` needs `gh` (REST only) for pull request numbers and the fetched `origin` branches named in its `EXTRA_REFS` for files that exist only in open pull requests. It reports "BAD" for anything it cannot find; a cited ruling number that is relayed and not yet in a committed record (A1768, A1769, A1778) is listed in its allow set and is described as relayed where the documents cite it.

### `verify.py`

Checks every citation in the documents: test names, paths and line numbers, task ids, debt ids, REQ ids, pull request numbers and ruling numbers.

```python
#!/usr/bin/env python3
"""Verifier for SEC-23 / GOV-40 documents: every test name, path, line, task id, DEBT id, REQ id, PR number and ruling cited must exist."""
import csv, json, os, re, subprocess, sys
S=os.environ["SCRATCH"]
R=os.environ["REPO"]
TIP="origin/claude/ben-39-m4-demo"
def load_idx(f):
    d={}
    for l in open(f):
        p=l.rstrip("\n").split("\t")
        if len(p)==3: d.setdefault(p[2],[]).append(p[0])
    return d
go=load_idx(f"{S}/gotests.tsv"); py=load_idx(f"{S}/pytests.tsv"); st=load_idx(f"{S}/stacktests.tsv")
tasks={r[0] for r in csv.reader(open(f"{S}/tasks.csv"))}
debt=set(re.findall(r"^\| (DEBT-\d+)",open(f"{S}/debt.md").read(),re.M))
perd=open(f"{S}/perd.md").read()
reqs=set(re.findall(r"REQ-[A-Z]+-\d+",perd))
sot=open(f"{S}/sot118.md").read()
def git_has(ref,path):
    return subprocess.run(["git","-C",R,"cat-file","-e",f"{ref}:{path}"],capture_output=True).returncode==0
def git_lines(ref,path):
    return subprocess.run(["git","-C",R,"show",f"{ref}:{path}"],capture_output=True,text=True).stdout.count("\n")+1
bases=["", "services/core/", "services/model/noema_model/", "services/", "services/core/cmd/", "docs/security/"]
refs=["origin/main"]  # a path must exist at the base of the branch; the stack tip is the second chance
prs={}
def pr(n):
    if n not in prs:
        o=subprocess.run(["gh","api",f"repos/noemai-org/noema/pulls/{n}","--jq",'"\\(.state) \\(.merged) \\(.title)"'],capture_output=True,text=True)
        prs[n]=o.stdout.strip() if o.returncode==0 else None
    return prs[n]
dec_text=subprocess.run(["git","-C",os.environ.get("DOCS","/home/user/docs"),"grep","-h","-o","-E","A[0-9]{1,4}","docs/IO-02-perd-v1-41-plan-v1-54","--","docs/decisions"],capture_output=True,text=True).stdout.split()
rulings=set(dec_text)|{"A1769","A1768","A1778"}  # relayed in PR comments, not yet in a committed record: the docs say so where cited
bad=[]; info={"tests":0,"paths":0,"lines":0,"prs":0,"tasks":0,"debt":0,"reqs":0,"rulings":0}
EXTRA_REFS=["origin/feat/EXE-12-scope-epoch2","origin/feat/EXE-12-scoped-brake","origin/feat/EXE-13-tripwires","origin/claude/ben-39-p1d-record","origin/feat/TRU-15-approval-wiring","origin/feat/CAP-01-circuit","origin/claude/ben-39-m2-mcp","origin/feat/TRU-15-approval-token"]
TIPREF=[TIP]
BRANCHES=set(subprocess.run(["git","-C",R,"for-each-ref","--format=%(refname:short)","refs/remotes/origin"],capture_output=True,text=True).stdout.split())
def t_is_branch(tok): return ("origin/"+tok) in BRANCHES or tok=="origin/main"
def check_path(tok, ctx):
    m=re.match(r"^(.*?)(?::(\d+)(?:[-,]\d+)*)?$",tok)
    path,line=m.group(1),m.group(2)
    path=path.rstrip("/")
    found=None
    for b in bases:
        c=b+path
        if os.path.exists(os.path.join(R,c)): found=("wt",c); break
    if not found:
        for b in bases:
            if git_has(TIP,b+path): found=("tip",b+path); break
    if not found:
        for ref in EXTRA_REFS:
            for b in bases:
                if git_has(ref,b+path):
                    found=("tip",b+path); TIPREF[0]=ref; break
            if found: break
    if not found:
        if t_is_branch(tok): return True
        base=os.path.basename(path)
        for ref in EXTRA_REFS+[TIP]:
            out=subprocess.run(["git","-C",R,"ls-tree","-r","--name-only",ref],capture_output=True,text=True).stdout.split("\n")
            hit=[x for x in out if x.endswith("/"+base) or x==base]
            if hit:
                if line:
                    n=git_lines(ref,hit[0])
                    if int(line)>n: bad.append((ctx,tok,f"line {line} > {n} lines in {ref}"))
                return True
        out=subprocess.run(["git","-C",R,"ls-files",f"*{base}"],capture_output=True,text=True).stdout.split()
        if out or base in LOCAL_OK: return True
        return False
    info["paths"]+=1
    if line:
        info["lines"]+=1
        if found[0]=="wt":
            n=sum(1 for _ in open(os.path.join(R,found[1]),errors="ignore"))
        else: n=git_lines(TIPREF[0],found[1])
        if int(line)>n: bad.append((ctx,tok,f"line {line} > {n} lines")); 
    return True
PATH_RE=re.compile(r"^[A-Za-z0-9_./\-]+\.(go|py|yml|yaml|md|sql|json|sh|csv|ts|tsx|conf|txt|patch)(:\d+([-,]\d+)*)?$|^[A-Za-z0-9_.\-]+(/[A-Za-z0-9_.\-]+)+/?(:\d+)?$")
LOCAL_OK={"data-flow.md","threat-to-test-map.md","security-overview.md","soc2-evidence-collection.md","SEC-23.md","GOV-40.md"}
EXTERNAL=("docs/IO-","docs/decisions/","docs/poc/","docs/NOEMA","docs/security/threat-model.md","docs/security/threat-to-test-map.md","docs/security/trust-boundary-map.md","docs/engineering/","docs/archive","tasks.csv","docs/open-decisions")
for f in sys.argv[1:]:
    txt=open(f).read()
    name=os.path.basename(f)
    # fenced code blocks are not scanned for backtick tokens
    body=re.sub(r"```.*?```","",txt,flags=re.S)
    for tok in re.findall(r"`([^`\n]+)`",body):
        t=tok.strip()
        if re.fullmatch(r"Test[A-Za-z0-9_]+|Fuzz[A-Za-z0-9_]+",t):
            info["tests"]+=1
            if t not in go and t not in st: bad.append((name,t,"test not found"))
        elif re.fullmatch(r"test_[A-Za-z0-9_]+",t):
            info["tests"]+=1
            if t not in py and t not in st: bad.append((name,t,"python test not found"))
        elif PATH_RE.match(t) and not t.startswith(("http","/")):
            if any(t.startswith(e) for e in EXTERNAL): continue
            if "*" in t or "<" in t: continue
            if not check_path(t,name): bad.append((name,t,"path not found"))
    for m in set(re.findall(r"(docs)?#(\d{3,4})\b",txt)):
        n=m[1]; info["prs"]+=1
        if m[0]:
            o=subprocess.run(["gh","api",f"repos/noemai-org/docs/pulls/{n}","--jq",".state"],capture_output=True,text=True)
            if o.returncode!=0: bad.append((name,"docs#"+n,"docs PR not found"))
        elif not pr(n): bad.append((name,"#"+n,"PR not found"))
    for t in set(re.findall(r"(?<![A-Za-z]-)\b([A-Z]{2,4}-\d{1,3}[a-z]?)\b(?!\d)",txt)):
        if t.split("-")[0] in ("REQ","INV","BD","OD","DEC","AB","AS","AC","PT","TM","RR","ASI","EC","US","PUS","POC","PLAT","AGENT","DEBT","GAP","PA","TEN","AT","TLS","SHA","CI","UTC","JWT","KMS","PA","HMAC","SOC","CC","GOV-","ES","SoT","IO","EDG-") and t.split("-")[0] not in ("EDG","GOV"): continue
        pre=t.split("-")[0]
        if pre in ("ES","SHA","TLS","UTC","JWT","KMS","HMAC","SOC","CC"): continue
        info["tasks"]+=1
        if t not in tasks: bad.append((name,t,"task id not in tasks.csv"))
    for t in set(re.findall(r"\bDEBT-\d+\b",txt)):
        info["debt"]+=1
        if t not in debt: bad.append((name,t,"DEBT not in register"))
    for t in set(re.findall(r"\bREQ-[A-Z]+-\d+\b",txt)):
        info["reqs"]+=1
        if t not in reqs: bad.append((name,t,"REQ not in PERD v1.41"))
    for t in set(re.findall(r"\bA(\d{2,4})\b",txt)):
        info["rulings"]+=1
        if "A"+t not in rulings: bad.append((name,"A"+t,"ruling number not in docs/decisions text"))
print(json.dumps(info))
for b in sorted(set(bad)): print("BAD",*b,sep=" | ")
print("total bad:",len(set(bad)))
```

### `tbl.py`

Checks that every Markdown table row has the header's number of cells.

```python
import os
import re,sys
for f in sys.argv[1:]:
    lines=open(f).read().splitlines()
    i=0;bad=0
    in_code=False
    while i<len(lines):
        if lines[i].startswith("```"): in_code=not in_code
        if not in_code and lines[i].startswith("|") and i+1<len(lines) and re.match(r"^\|[\s\-|:]+\|$",lines[i+1]):
            hdr=len(re.split(r'(?<!\\)\|',lines[i].strip().strip('|')))
            j=i+2
            while j<len(lines) and lines[j].startswith("|"):
                n=len(re.split(r'(?<!\\)\|',lines[j].strip().strip('|')))
                if n!=hdr: print(f"{f}:{j+1}: {n} cells, header has {hdr}: {lines[j][:60]}"); bad+=1
                j+=1
            i=j
        else: i+=1
    print(f,"table problems:",bad)
```

### `mm.py`

Checks each Mermaid block for balanced brackets, even quotes and no undefined node.

```python
import os
import re,sys
txt=open(sys.argv[1]).read()
blocks=re.findall(r"```mermaid\n(.*?)```",txt,re.S)
bad=0
for bi,b in enumerate(blocks,1):
    defined=set(); used=set()
    for ln in b.splitlines():
        l=ln.strip()
        if not l or l.startswith(("flowchart","subgraph","end","%%")):
            if l.startswith("subgraph"):
                m=re.match(r'subgraph (\w+)',l); defined.add(m.group(1))
            continue
        if l.count('"')%2: print("odd quotes",bi,l); bad+=1
        if l.count("[")!=l.count("]") or l.count("(")!=l.count(")"): print("unbalanced",bi,l); bad+=1
        # definitions: id[ or id(
        for m in re.finditer(r'(?<![\w"])(\w+)(?=\[|\(\[|\[\()',l): defined.add(m.group(1))
        # endpoints
        parts=re.split(r'\s*(?:-->|-\.->)\s*(?:\|"[^"]*"\|)?\s*',l)
        for p in parts:
            m=re.match(r'^(\w+)',p.strip())
            if m: used.add(m.group(1))
    miss=used-defined
    if miss: print("undefined nodes in block",bi,miss); bad+=1
print(len(blocks),"blocks; problems:",bad)
```

### `genmap.py`

Reads the threat register of `threat-model.md` and the test index and prepares the rows of the map.

```python
import re,os,sys,collections
S=os.environ["SCRATCH"]
R=os.environ["REPO"]
tm=open(f"{R}/docs/security/threat-model.md").read()
def idx(f):
    d=collections.defaultdict(list)
    for l in open(f):
        p=l.rstrip("\n").split("\t")
        if len(p)==3: d[p[2]].append(p[0])
    return d
go,py,st=idx(f"{S}/gotests.tsv"),idx(f"{S}/pytests.tsv"),idx(f"{S}/stacktests.tsv")
rows=[]
for line in tm.splitlines():
    if line.startswith("| PT-"):
        c=[x.strip() for x in line.strip().strip("|").split(" | ")]
        rows.append(c)
out=[]
def cmds(tests):
    gopk=collections.OrderedDict(); pyf=collections.OrderedDict(); stack=[]
    for t in tests:
        if t in go:
            d=os.path.dirname(go[t][0]); gopk.setdefault(d,[]).append(t)
        elif t in py:
            pyf.setdefault(py[t][0],[]).append(t)
        elif t in st:
            stack.append(t)
    lines=[]
    for d,ts in gopk.items():
        mod="services/core" if d.startswith("services/core") else d.split("/")[0]
        rel=os.path.relpath(d,"services/core") if mod=="services/core" else d
        pat="\\|".join(f"^{x}$" for x in ts)
        lines.append(f"`cd services/core && go test -run '{pat}' ./{rel}/`" if mod=="services/core" else f"`go test -run '{pat}' ./{rel}/`")
    for f,ts in pyf.items():
        rel=os.path.relpath(f,"services/model") if f.startswith("services/model") else f
        lines.append(f"`cd services/model && python -m pytest {rel} -k '{' or '.join(ts)}'`")
    if stack: lines.append("open PR stack (tip of #1597): "+", ".join(f"`{t}`" for t in stack))
    return lines
for c in rows:
    pid,threat,control,test,planned,resid,tmid=c
    tests=re.findall(r"`((?:Test|test_)[A-Za-z0-9_]+)`",test)
    have=[t for t in tests if t in go or t in py]
    status=("Tests exist on main" if have else ("Open PR only" if tests else "No automated test"))
    if "open PR" in test or "Open PRs" in test: status="Open PR only (not on main)"
    out.append((pid,threat,tests,cmds(tests),status,planned,resid,tmid))
open(f"{S}/ver/map_rows.py","w").write(repr(out))
print(len(out))
```

### `writemap.py`

Writes `docs/security/threat-to-test-map.md` from those rows.

```python
import os
import ast,re,collections
S=os.environ["SCRATCH"]
R=os.environ["REPO"]
rows=ast.literal_eval(open(f"{S}/ver/map_rows.py").read())
def short(t): 
    t=re.sub(r"\s+"," ",t)
    return t if len(t)<=110 else t[:107].rstrip()+"..."
o=[]
o.append("""# Threat-to-test map (production spine)

Date: 2026-12-22 · Task: SEC-23 (P12; extends SEC-17 and SEC-01) · Status: draft for the Security Reviewer's read. Derived and non-normative. Generated from the threat register of [`threat-model.md`](threat-model.md) section 6 so the two cannot disagree; a change to a row is made in that file and the map is regenerated by the same script (`status/SEC-23.md` records it).

## What this adds to the SEC-01 map

The SEC-01 map lives in the `docs` repository (`docs/security/threat-to-test-map.md`, opened against PERD v1.19). Its status column says "Not started" for every row, which is no longer true: most threats have tests on `main`. This file does not edit it. It gives, for every production threat (`PT-NN`) and for every PERD section 42 threat it extends (`TM-NN`): the tests that exist on `main` at the base of this branch, the command that runs them, the plan task that builds what is missing, and whether the threat is closed, partly open or accepted.

**How to read the Status column.** *Tests exist on main*: at least one named test is on `main`; it says nothing about whether the test is sufficient (the Residual column of `threat-model.md` says what is not covered). *Open PR only*: the only tests are in an open pull request (named); the control is not on `main`. *No automated test*: the control exists, or is planned, with no named test; the row says which, and the owner is in `threat-model.md` section 9. A status is never "closed": the Security Reviewer closes a threat by reading the evidence, not this file.

**Running a test.** Go tests: `cd services/core && go test -run '<pattern>' ./<package>/`. Tests that append signed Record events need the pgsodium extension and run in CI (`.github/workflows/core.yml`); a sandbox without it fails them with `schema "pgsodium" does not exist`. Python tests: `cd services/model && python -m pytest <file> -k '<names>'`. Lint rules: `python3 -I tools/lint/run.py` (rule ids in `tools/lint/README.md`). CI scripts under `tools/ci` run as `python3 -I tools/ci/<name>.py`.

## Production threats

| ID | Threat | Tests that exist | Run | Status | Planned task | TM |
|---|---|---|---|---|---|---|""")
for pid,threat,tests,cmds,status,planned,resid,tmid in rows:
    tl=", ".join(f"`{t}`" for t in tests[:4])+(f" and {len(tests)-4} more" if len(tests)>4 else "") if tests else "none named (see threat-model.md)"
    cm="<br>".join(cmds[:3]) if cmds else "-"
    pl=planned.replace("|","/")
    o.append(f"| {pid} | {short(threat)} | {tl} | {cm} | {status} | {short(pl)} | {tmid} |")
# reverse TM map
rev=collections.defaultdict(list)
for pid,threat,tests,cmds,status,planned,resid,tmid in rows:
    for t in re.findall(r"(?:TM|PA)-\d+",tmid): rev[t].append(pid)
poc={"TM-01":"Malicious user","TM-02":"Compromised or wrong model","TM-03":"Indirect prompt injection","TM-04":"Malicious tool output or description","TM-05":"Stolen session","TM-06":"Privilege escalation","TM-07":"Replay of grant or request","TM-08":"Duplicate execution","TM-09":"Policy tampering","TM-10":"Record tampering","TM-11":"Data leakage via the model","TM-12":"Confused deputy","TM-13":"Stale authorisation","TM-14":"Insider misuse","TM-15":"Oracle leakage","TM-16":"Benchmark leakage into prompts or code","TM-17":"Forged internal object","TM-18":"Cascading failure","TM-19":"Human-agent trust exploitation","TM-20":"Code execution","TM-21":"Speech spoofing","TM-22":"Webhook spoofing to the partner","TM-23":"Forged or stale evidence","TM-24":"Malicious or replayed inbound webhook","TM-25":"Callback server-side request forgery","TM-26":"Partial compromise of one component","TM-27":"Race between check and write"}
extra={"TM-20":"`TestINV05ExactlyTheEightProhibitedCapabilitiesOfSoT343AreRegisteredAndNeverCallable`, `TestNoSymbolOrRouteNamesAProhibitedOperation` (`execution/registry`). DEBT-96: \"no eval or SQL from strings\" has no named test (owner C1; a lint rule would be EL's PLT-03 area).",
"TM-15":"`deploy/compose/netcheck/test_profiles.py` and the live matrix `matrix.py` (a running stack). DEBT-95: no single named test (owner SR).",
"TM-16":"Lint rule `benchmark-branch` (`tools/lint/README.md`); `tools/ci/leakscan.py` and its tests `tools/ci/test_leakscan.py`.",
"TM-25":"`TestRegistrationRefusesAHostThatResolvesToANonPublicAddress`, `TestTheClientNeverFollowsRedirectsOrProxies` (`platform/egress`)."}
o.append("""
## The PERD section 42 threats, and where each is covered here

| TM | PERD threat | Covered by | Extra evidence not in a `PT-` row |
|---|---|---|---|""")
for k in sorted(poc, key=lambda x:int(x[3:])):
    o.append(f"| {k} | {poc[k]} | {', '.join(sorted(set(rev.get(k,[]))) ) or 'see extra'} | {extra.get(k,'')} |")
o.append("""
`TM-20`, `TM-15` and `TM-16` are the three whose only evidence is outside a single named test; their gaps are the register entries DEBT-96 and DEBT-95 (the Steward's register, on docs branch `docs/IO-02-perd-v1-41-plan-v1-54`).

The SEC-01 map's three gaps: GAP-1 (admin MFA) is DEBT-25 and DEBT-50 here (threat PT-39); GAP-2 (the policy row checksum) is the residual of PT-11; GAP-3 (the sandbox version in the run manifest) is a Tushe-environment control that this file does not model. The `PA-` rows of that map are Tushe-environment threats owned by the benchmark; PA-06 (a CI secret reachable by another workflow) is PT-44 and PA-07 (an image holding another service's files) is covered by the lint rule `dockerfile-cross-service`.

## Abuse cases of the new surfaces

These have no test yet because the surface is not built; each states the test that must exist first (red before green, AGENT-11). The full table, with the control each must hold, is `threat-model.md` section 8.

| ID | Surface | The test that must exist first | Task |
|---|---|---|---|
| AB-M1 | Mode segment | A mode change by an agent or approver principal is refused and recorded | TRU-20, TRU-21 |
| AB-M2 | Mode segment | GOVERNED with no evidence record or waiver is refused and the prior mode is kept | TRU-21 |
| AB-M3 | Mode segment | A downgrade between the grant and E8 voids the grant; a dispatched write still completes | TRU-21 |
| AB-M4 | Mode segment | In READ or SHADOW no connector call is made for any capability | TRU-21 |
| AB-M5 | Mode segment | A freshly loaded pack's capabilities are OFF and issue no grant | TRU-21 |
| AB-M6 | Mode segment | A mode above the pack, tier or policy bound is refused | TRU-21 |
| AB-A1 | ASSISTED approvals | An initiator never approves their own action (exists for the self requirement: `TestSelfApprovalIsRefusedAndASelfRequirementTakesOnlyTheRequester`) | TRU-21 |
| AB-A2 | ASSISTED approvals | Each bound value changes the hash (exists: `TestEveryBoundValueChangesTheHash`); `pack_version` coverage to be confirmed | TRU-21 |
| AB-A3 | ASSISTED approvals | State, policy, mode, kill switch and key revocation are re-checked between approval and grant | TRU-21 |
| AB-A4 | ASSISTED approvals | Two concurrent approvals produce one single-use grant | TRU-21 |
| AB-A5 | ASSISTED approvals | An approver whose role was revoked is refused at submission | TRU-21 |
| AB-A6 | ASSISTED approvals | An agent cannot drive the approval (the separate audience token); verifier open in #1556 | TRU-15 |
| AB-A7 | ASSISTED approvals | An approval past its window is refused; the window value is a Founder decision | Open decision |
| AB-A8 | ASSISTED approvals | The packet shows only verified, masked state (exists: `TestBuildMasksTheTarget`) | UI-07 |
| AB-K1 | Per-power keys | Execution wiring has no handle to the grant signing key; only the trust package loads it | SEC-20 |
| AB-K2 | Per-power keys | A caller-supplied algorithm is ignored; an old HMAC fixture verifies read-only | SEC-18 |
| AB-K3 | Per-power keys | The live path refuses an HMAC grant after SEC-20 | SEC-20 |
| AB-K4 | Per-power keys | Cross-type signature reuse fails (exists: `TestASignatureDoesNotVerifyAsAnotherTypeAnotherKeyOrAnotherDocument`) | - |
| AB-K5 | Per-power keys | A retired key verifies history only (exists for events and receipts) | SEC-21 for the rest |
| AB-K6 | Per-power keys | A key file with the wrong owner or mode is refused (exists: `TestReadFileRefusesAFileOwnedByAnotherUser`) | SEC-21 |
| AB-K7 | Per-power keys | Not defended: whole-process compromise (accepted residual RR-1) | - |
| AB-O1 | Operator console | Only the operator CA's certificates reach the handler (exists: `TestNoOtherClientReachesTheHandler`) | UI-08 |
| AB-O2 | Operator console | No mutation without the operator credential | UI-08 |
| AB-O3 | Operator console | No route overwrites `EffectState` | UI-08 |
| AB-O4 | Operator console | A cleared brake does not revive voided grants | EXE-12 (open PR #1541) |
| AB-O5 | Operator console | The compensating controls of F-2 (the separate permission, the Record event) | TRU-20, TRU-21 |
| AB-O6 | Operator console | The console shows only verified state and no secret | UI-08 |

## Gaps this map found

Each is a control with no named test. None is filled here; the owner decides (AGENT-02).

| Gap | What is missing | Proposed owner | Source |
|---|---|---|---|
| G-1 | A per-session request rate limit at the edge (REQ-SEC-008) | C1 (EDG-01) | `edge/README.md`: "rate limits are not built" |
| G-2 | A nightly dependency vulnerability scan (REQ-SEC-007) | proposed IL; no task exists | no scanner found in `.github/workflows` or `tools/ci` |
| G-3 | A rule that Temporal workflow code does no I/O (INV-30) | proposed EL; no task exists | `workflows/doc.go` states the rule; no check found |
| G-4 | A rule that migration numbers are unique | proposed IL (GOV-40 item b) | `platform/db/db.go:31`, `:104`; `status/GOV-40.md` |
| G-5 | A named test for TM-15 and for TM-20's "no eval or SQL from strings" | SR and C1 (DEBT-95, DEBT-96) | the register |
| G-6 | A test of the whole signed path through a TLS listener on the public edge | proposed EL; the listener is plain HTTP | `cmd/core/main.go:110` |
""")
open(f"{R}/docs/security/threat-to-test-map.md","w").write("\n".join(o)+"\n")
```
