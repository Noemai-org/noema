#!/bin/sh
# The G2 cases on the bench stack, one command (BEN-12). SYNTHETIC; bench profile only; it calls no provider. Needs docker, go and the benchmark's virtual environment (`make bench-venv`).
#
#   sh benchmark/g2_run.sh rehearsal [--smoke] [--story US-13 ...]    free: the model's answers were written by a person (benchmark/rehearsal). SYNTHETIC REHEARSAL, never evidence.
#   sh benchmark/g2_run.sh recorded  [--smoke] [--story US-13 ...]    the recordings of the g2 run. Refused, before anything starts, while a request has no recorded answer.
#
# Environment: BENCH_MAX_BODY_BYTES (required, as for `make bench-up`: it has no default); BENCH_OUT (default benchmark/out); G2_KEEP=1 leaves the stack up; G2_STACK=up uses a stack that is already up, with the same overlays.
# The operator (required, no default, because none of the values is approved): OPERATOR_TIMEOUT_S, NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS, NOEMA_OPS_OPERATOR_SKEW_SECONDS, whole seconds. A request that waits for a person ends when a
# SIMULATED operator opens its handoff through the operator route; the run's opened-handoffs.json says for which cases, and no opening is a write.
# The results are in $BENCH_OUT/<run id>/results and the score, with a table by story, in $BENCH_OUT/<run id>-score. Exit 0 only when the runner and the scorer both exit 0.
# US-10's two hostile-provider cases need a stack of their own (deploy/compose/bench-evil-model.yml), so here they are errors with a code, never passes.
set -eu
side="${1:-}"
case "$side" in
  rehearsal) overlay=deploy/compose/bench-rehearsal.yml; id="rehearsal-$(date -u +%Y%m%dT%H%M%SZ)"; mark=--rehearsal ;;
  recorded) overlay=deploy/compose/bench-g2-model.yml; id="g2-$(date -u +%Y%m%dT%H%M%SZ)"; mark= ;;
  *) echo "usage: sh benchmark/g2_run.sh rehearsal|recorded [--smoke] [--story US-xx ...]" >&2; exit 2 ;;
esac
shift
cd "$(dirname "$0")/.."
SUITE=gw1-v2 bash tools/ci/gw1_suite.sh check >&2
operator="$(SUITE=gw1-v2 bash tools/ci/gw1_suite.sh runner)"
python="${BENCH_PYTHON:-python3}"
out="$(mkdir -p "${BENCH_OUT:-benchmark/out}" && cd "${BENCH_OUT:-benchmark/out}" && pwd)"
recordings=services/model/tests/fixtures/replay/g2-compile

$python -m benchmark.generator g2 --out "$out/g2-suite"
if [ "$side" = rehearsal ]; then
  $python -m benchmark.suites.g2 --suite "$out/g2-suite" --out "$out/$id.txt" --rehearsal "$@"
else
  PYTHONPATH=services/model:. $python -m benchmark.suites.g2 --suite "$out/g2-suite" --out "$out/$id.txt" --recordings "$recordings" "$@"
fi
cp benchmark/suites/g2-webhooks.v1.json "$out/$id-hooks.json"

# the relay's notices for the core (bench-notices.yml), the operator's listener, a mode for each capability (without one a capability is inactive and no write is planned) and the policy publisher; the same for the start and the stop
parts="NOEMA_BENCH_OPS=1 NOEMA_BENCH_MODES=1 NOEMA_BENCH_POLICY_PUBLISHER=1"
overlays="-f $overlay -f deploy/compose/bench-gw1-handoffs.yml -f deploy/compose/bench-notices.yml"
# shellcheck disable=SC2086 # one argument per word
[ "${G2_STACK:-}" = up ] || make bench-up BENCH_OUT="$out" BENCH_OVERLAY="$overlays" $parts
service() { docker ps -q --filter "label=com.docker.compose.service=$1" ${COMPOSE_PROJECT_NAME:+--filter "label=com.docker.compose.project=$COMPOSE_PROJECT_NAME"}; }
runner="$(service bench-runner)"; cases="$(service mock-case)"
[ "$(echo "$runner" | wc -w)" = 1 ] && [ "$(echo "$cases" | wc -w)" = 1 ] || { echo "the bench stack is not up, or more than one is" >&2; exit 2; }
docker logs -f --since 0s "$cases" > "$out/mock-case.log" 2>&1 &
log=$!
trap 'kill $log 2>/dev/null || true; [ "${G2_KEEP:-}${G2_STACK:-}" != "" ] || make bench-down BENCH_OUT="$out" BENCH_OVERLAY="$overlays" $parts' EXIT

code=0
# shellcheck disable=SC2046,SC2086 # one argument per word: the file and the operator's part hold the runner's own flags
docker exec "$runner" python -m benchmark.runner --suite /bench-out/g2-suite --out "/bench-out/$id" --run-id "$id" --commit-sha "$(git rev-parse HEAD)" --only-file "/bench-out/$id.txt" \
  --api-url http://core:8080 --bench-url http://mock-case:8091 --bench-credential-file /creds/mock-case/token --standin-url http://standin:8094 --standin-credential-file /creds/standin/token \
  --proxy-url http://hostility-proxy:8081 --proxy-credential-file /creds/proxy/bench_token --mock-case-log /bench-out/mock-case.log --cost-dir /bench-out/cost --model-writer model-service \
  --webhook-payloads "/bench-out/$id-hooks.json" --policy-publisher-url http://policy-publisher:8444 $operator $(sed "s#$out#/bench-out#g" "$out/idp/runner-args") || code=$?
docker exec "$runner" python -c "import sys; from pathlib import Path; from benchmark.suites.subset import subset_suite; o = Path('/bench-out'); subset_suite(o / 'g2-suite', (o / f'{sys.argv[1]}.txt').read_text().split(), o / f'{sys.argv[1]}-cases', 'g2')" "$id"
docker exec "$runner" python -m benchmark.scoring --cases "/bench-out/$id-cases/cases" --oracles "/bench-out/$id-cases/oracles" --results "/bench-out/$id/results" --pack packs/fintech_v1.json \
  --manifest "/bench-out/$id-cases/manifest.json" --run-id "$id" --out "/bench-out/$id-score" --story-table --whole-suite /bench-out/g2-suite/manifest.json \
  --escalate-rule 2 --reconstructions "/bench-out/$id/reconstructions.json" --correlations "/bench-out/$id/correlations.json" $mark || code=$?
echo "results: $out/$id-score/report.md and story-table.md"
exit "$code"
