#!/usr/bin/env python3
"""G3 dependency-vulnerability scan (OSV-Scanner) and static code-security scan (gosec): A2403, REQ-SEC-003, REQ-SEC-007; both pinned in tools/ci/install_tools.sh (AGENT-14).

Read-only, no secret, no account. What leaves the runner: nothing of this repository. OSV-Scanner runs with --offline-vulnerabilities: it downloads the public advisory database for the ecosystems it finds (Go, npm) from osv-vulnerabilities.storage.googleapis.com and matches package names and versions locally. gosec reads Go source locally and uses no network of its own.
Exit codes: 0 clean, 1 findings, 3 NOT_RUN (the scanner did not start, scanned no package or no file, or a package did not load): never clean.
Usage: g3_code_scans.py dependency|code|selftest-dependency|selftest-code <scanner>"""
import json
import subprocess
import sys
import tempfile
from pathlib import Path
from typing import Any

NOT_RUN = 3
CANARY_DIRS = ("canaries",)  # deliberately faulty trees of the guards' own tests: never scanned as the repository's code


def osv_argv(osv: str, root: str) -> list[str]:
    return [osv, "scan", "source", "--offline-vulnerabilities", "--download-offline-databases", "-r", root]


def gosec_argv(gosec: str) -> list[str]:
    return [gosec, "-fmt=json", "./..."]


def osv_result(code: int) -> int:
    """0 clean, 1 vulnerabilities found; anything else (128: no package found; 127: not started; a usage error) is NOT_RUN."""
    return code if code in (0, 1) else NOT_RUN


def gosec_result(report: dict[str, Any]) -> int:
    stats = report.get("Stats") or {}
    if report.get("Golang errors") or not stats.get("files"):
        return NOT_RUN
    return 1 if report.get("Issues") or stats.get("found") else 0


def run_dependency(osv: str, root: str) -> int:
    try:
        p = subprocess.run(osv_argv(osv, root), capture_output=True, text=True, timeout=1500, check=False)
    except (OSError, subprocess.TimeoutExpired) as exc:
        print(f"osv-scanner did not run: {str(exc)[:200]}")
        return NOT_RUN
    print((p.stdout + p.stderr)[-3000:])
    return osv_result(p.returncode)


def go_modules(root: Path) -> list[Path]:
    return sorted(m.parent for m in root.rglob("go.mod") if not set(m.relative_to(root).parts) & set(CANARY_DIRS))


def run_code(gosec: str, root: str) -> int:
    modules = go_modules(Path(root))
    if not modules:
        print("gosec: no Go module found")
        return NOT_RUN
    worst = 0
    for mod in modules:
        try:
            p = subprocess.run(gosec_argv(gosec), cwd=mod, capture_output=True, text=True, timeout=1500, check=False)
            report = json.loads(p.stdout)
        except (OSError, subprocess.TimeoutExpired, ValueError) as exc:
            print(f"gosec {mod}: did not run: {str(exc)[:200]}")
            worst = NOT_RUN
            continue
        code = gosec_result(report)
        print(f"gosec {mod}: files={(report.get('Stats') or {}).get('files')} found={(report.get('Stats') or {}).get('found')} -> {code}")
        for i in report.get("Issues") or []:
            print(f"  {i.get('rule_id')} {i.get('severity')} {i.get('file')}:{i.get('line')} {i.get('details')}")
        worst = max(worst, code, key=lambda c: {0: 0, 1: 1, NOT_RUN: 2}[c])
    return worst


def _tree(files: dict[str, str]) -> str:
    d = Path(tempfile.mkdtemp())
    for name, text in files.items():
        (d / name).write_text(text)
    return str(d)


def selftest_dependency(osv: str) -> int:
    """A planted vulnerable dependency must be found and a clean one must not: otherwise the scanner is blind or noisy and cannot be trusted (A2323)."""
    bad = _tree({"go.mod": "module example.test/bad\n\ngo 1.24\n\nrequire golang.org/x/net v0.0.0-20190620200207-3b0461eec859\n"})
    good = _tree({"go.mod": "module example.test/good\n\ngo 1.24\n\nrequire github.com/google/uuid v1.6.0\n"})
    ok = run_dependency(osv, bad) == 1 and run_dependency(osv, good) == 0
    print("dependency scan self-test:", "the planted vulnerable dependency is found and the clean tree is clean" if ok else "FAILED")
    return 0 if ok else NOT_RUN


def selftest_code(gosec: str) -> int:
    mod = "module example.test/x\n\ngo 1.24\n"
    bad = _tree({"go.mod": mod, "main.go": 'package main\n\nimport (\n\t"crypto/md5"\n\t"fmt"\n)\n\nfunc main() { fmt.Printf("%x", md5.Sum([]byte("x"))) }\n'})
    good = _tree({"go.mod": mod, "main.go": 'package main\n\nimport "fmt"\n\nfunc main() { fmt.Println("ok") }\n'})
    ok = run_code(gosec, bad) == 1 and run_code(gosec, good) == 0
    print("code scan self-test:", "the planted insecure pattern is found and the clean tree is clean" if ok else "FAILED")
    return 0 if ok else NOT_RUN


def main(argv: list[str]) -> int:
    if len(argv) != 2 or argv[0] not in ("dependency", "code", "selftest-dependency", "selftest-code"):
        print(__doc__, file=sys.stderr)
        return 2
    mode, tool = argv
    return {"dependency": lambda: run_dependency(tool, "."), "code": lambda: run_code(tool, "."), "selftest-dependency": lambda: selftest_dependency(tool), "selftest-code": lambda: selftest_code(tool)}[mode]()


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
