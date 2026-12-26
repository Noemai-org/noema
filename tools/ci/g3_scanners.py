"""G3 "Scanners clean" (SEC-07, SEC-03, PLT-05; REQ-SEC-003, REQ-SEC-007): run the repository's scanners together and record each step. A finding is FINDINGS; a scanner that cannot start, exits with any code but 0 or 1, or scans nothing is NOT_RUN. Neither is clean.
Exit 0 CLEAN, 1 FINDINGS, 3 NOT_RUN. No new scanner is added (AGENT-14): every step is a tool the repository already pins. Two scans the repository does not have are recorded as NOT_RUN on every run, so the verdict is never CLEAN while they are missing:
a dependency-vulnerability scan (REQ-SEC-007 asks for it nightly) and a static code-security scan. Which scanner to approve for them is the founders' decision (AGENT-14). Usage: python3 -I tools/ci/g3_scanners.py <gitleaks> <out.json>"""
import json
import subprocess
import sys
from pathlib import Path
from typing import Any

Step = tuple[str, list[str]]
PY = sys.executable


def default_steps(gitleaks: str) -> list[Step]:
    ci = "tools/ci"
    return [
        ("secret-scan-full-history", [PY, "-I", f"{ci}/g3_secret_guard.py", gitleaks]),
        ("planted-canaries", [PY, "-I", f"{ci}/run_canaries.py", gitleaks]),
        ("planted-leak-probe-selftest", [PY, "-I", f"{ci}/sec07_nightly.py", "--registry", f"{ci}/sec07/registry.synthetic.json", "--surfaces", f"{ci}/sec07/surfaces.selftest.json", "--workdir", "/tmp/g3-sec07", "--selftest"]),
        ("workflow-secret-refs", [PY, "-I", f"{ci}/check_secret_refs.py"]),
        ("workflow-env-refs", [PY, "-I", f"{ci}/check_env_refs.py"]),
        ("dependency-pins", [PY, "-I", f"{ci}/check_pins.py"]),
        ("workflow-permissions", [PY, "-I", f"{ci}/check_workflow_permissions.py"]),
        ("neutrality-guard", [PY, "-I", f"{ci}/neutrality_guard.py"]),
        ("no-rapid-files", [PY, "-I", f"{ci}/check_no_rapid_files.py"]),
    ]


# Scans the repository does not have. Each is a NOT_RUN row in every log, never an omitted row: "no dependency scan ran" must not read as "no vulnerable dependency".
ABSENT: list[tuple[str, str]] = [
    ("dependency-vulnerability-scan", "no scanner is approved for it (REQ-SEC-007 asks for a nightly one; only an SBOM exists); the founders choose one under AGENT-14"),
    ("static-code-security-scan", "no scanner is approved for it; the founders choose one under AGENT-14"),
]


def versions(gitleaks: str) -> dict[str, str]:
    def out(argv: list[str]) -> str:
        try:
            p = subprocess.run(argv, capture_output=True, text=True, timeout=60, check=False)
        except (OSError, subprocess.TimeoutExpired):
            return "unknown"
        return (p.stdout.strip().splitlines() or ["unknown"])[0][:80] if p.returncode == 0 else "unknown"
    return {"commit": out(["git", "rev-parse", "HEAD"]), "gitleaks": out([gitleaks, "version"]), "python": sys.version.split()[0]}


def result_of(code: int) -> str:
    """0 is clean, 1 is a finding, anything else (a usage error, a missing script, the scanner's own "not run" 3) is NOT_RUN."""
    return "CLEAN" if code == 0 else "FINDINGS" if code == 1 else "NOT_RUN"


def run(steps: list[Step], absent: list[tuple[str, str]] | None = None, run_info: dict[str, str] | None = None) -> dict[str, Any]:
    rows: list[dict[str, Any]] = []
    for name, reason in ([] if absent is None else absent):
        rows.append({"step": name, "result": "NOT_RUN", "tail": reason})
    for name, argv in steps:
        try:
            p = subprocess.run(argv, capture_output=True, text=True, timeout=1800, check=False)
        except (OSError, subprocess.TimeoutExpired) as exc:
            rows.append({"step": name, "result": "NOT_RUN", "tail": str(exc)[:300]})
            continue
        rows.append({"step": name, "result": result_of(p.returncode), "exit": p.returncode, "tail": (p.stdout + p.stderr)[-600:]})
    results = {r["result"] for r in rows}
    verdict = "NOT_RUN" if not rows or "NOT_RUN" in results else "FINDINGS" if "FINDINGS" in results else "CLEAN"
    return {"data_label": "SYNTHETIC", "run": run_info or {}, "steps": rows, "verdict": verdict}


def finish(rec: dict[str, Any], out: str) -> int:
    Path(out).write_text(json.dumps(rec, indent=1, sort_keys=True) + "\n", encoding="utf-8")
    for r in rec["steps"]:
        print(f"{r['result']:9} {r['step']}")
    print(f"scanners: {rec['verdict']}")
    return {"CLEAN": 0, "FINDINGS": 1}.get(rec["verdict"], 3)


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print("usage: g3_scanners.py <gitleaks> <out.json>", file=sys.stderr)
        return 2
    return finish(run(default_steps(argv[0]), ABSENT, versions(argv[0])), argv[1])


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
