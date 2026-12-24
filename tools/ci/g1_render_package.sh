#!/usr/bin/env bash
# A1254 C7: renders the G1 evidence package AFTER the stack run has ended. Row 5 asks that every check run at the dispatch SHA be completed and green, which a job of the run itself can never
# show (it is still running). Usage: tools/ci/g1_render_package.sh <stack run id> <dispatch sha> <fault plan id> [<out dir>]; it needs `gh` and `python3`, runs from the repository root,
# and reads only what the run uploaded (the artifacts of that run) and the check runs of the SHA. Exit 0 only when the package says "G1: MET".
set -euo pipefail
run="${1:?stack run id}"; sha="${2:?dispatch sha}"; plan="${3:?fault plan id}"; out="${4:-benchmark/out/package}"
repo="${GITHUB_REPOSITORY:-Noemai-org/noema}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
gh run download "$run" --repo "$repo" -n "bench-g1-stack-$run" -D "$work/main"
gh run download "$run" --repo "$repo" -n "bench-g1-stack-evidence-$run" -D "$work/ev"
gh api --paginate "repos/$repo/commits/$sha/check-runs" > "$work/check-runs.json"
python3 -I - "$sha" "$run" "$plan" "$work/inputs.json" <<'PY'
import json, sys
sha, run, plan, out = sys.argv[1:5]
static = json.load(open("benchmark/suites/g1_package_static.json", encoding="utf-8"))
static.pop("label", None)
json.dump({**static, "dispatch_sha": sha, "run_id": run, "fault_plan_id": plan}, open(out, "w", encoding="utf-8"), indent=2)
PY
mkdir -p "$out"
PYTHONPATH=. python3 -m benchmark.suites.g1_package \
  --inputs "$work/inputs.json" --a-score "$work/main/score/scorecard.json" --b-score "$work/main/score-b/scorecard.json" --replay "$work/main/replay/replay.json" \
  --check-runs "$work/check-runs.json" --leak-scan "$work/ev/leak-scan.txt" --probes "$work/main/evidence/negative-probes.json" --reconstructions "$work/main/run/reconstructions.json" \
  --mock-case-writes "$work/main/run/mock-case-writes.json" --correlations "$work/main/run/correlations.json" --run-stamp "$work/main/run/stamp.json" \
  --artifact-files "$work/ev/artifact-files.txt" --scan-inventory "$work/ev/scan-inventory.txt" --out "$out"
