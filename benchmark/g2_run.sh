#!/bin/sh
# The G2 cases on the bench stack, one command (BEN-12). SYNTHETIC; bench profile only; it calls no provider. Needs docker, go and the benchmark's virtual environment (`make bench-venv`).
#
#   sh benchmark/g2_run.sh rehearsal [--smoke] [--story US-13 ...]    free: the model's answers were written by a person (benchmark/rehearsal). SYNTHETIC REHEARSAL, never evidence.
#   sh benchmark/g2_run.sh recorded  [--smoke] [--story US-13 ...]    the recordings of the g2 run. Refused, before anything starts, while a request has no recorded answer.
#
# The cases run in passes, each on a stack of its own, under one run ID and one commit (benchmark/suites/passes.py reads from each case's events which it needs): the ordinary cases; one pass for each further case that publishes a
# policy; one for each mode of the hostile provider (deploy/compose/bench-evil-model.yml). The passes are joined and scored once. A pass that does not finish, or a join that is refused, gives no score.
# Environment: BENCH_MAX_BODY_BYTES (required, as for `make bench-up`: it has no default); BENCH_OUT (default benchmark/out); COMPOSE_PROJECT_NAME (default noema-g2). Each stack is removed with its data, so a project that already
# holds a container or a volume is refused. G2_KEEP=1 leaves the last stack up; G2_STACK=up uses a stack that is already up, with the same overlays, and takes one ordinary pass only.
# The operator (required, no default, because none of the values is approved): OPERATOR_TIMEOUT_S, NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS, NOEMA_OPS_OPERATOR_SKEW_SECONDS, whole seconds. A request that waits for a person ends when a
# SIMULATED operator opens its handoff through the operator route; the run's opened-handoffs.json says for which cases, and no opening is a write.
# The same operator signs the capability modes of each stack (A2209), so the run also needs NOEMA_OPS_OPERATOR_STEPUP_MAX_AGE_SECONDS, _STEPUP_ALLOWED_AMR and _STEPUP_POSSESSION_AMR. They are a Founder's values (OD-P-321)
# and have no default: without one, the check of tools/ci/gw1_suite.sh names it and the script stops before anything is built.
# The results are in $BENCH_OUT/<run id>/results, each pass as it ran in $BENCH_OUT/<run id>-passes, and the score, with a table by story, in $BENCH_OUT/<run id>-score. Exit 0 only when every pass and the scorer exit 0.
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

commit="$(git rev-parse HEAD)"
$python -m benchmark.generator g2 --out "$out/g2-suite"
if [ "$side" = rehearsal ]; then
  $python -m benchmark.suites.g2 --suite "$out/g2-suite" --out "$out/$id.txt" --rehearsal "$@"
else
  PYTHONPATH=services/model:. $python -m benchmark.suites.g2 --suite "$out/g2-suite" --out "$out/$id.txt" --recordings "$recordings" "$@"
fi
cp benchmark/suites/g2-webhooks.v1.json "$out/$id-hooks.json"
passes="$out/$id-passes"
$python -m benchmark.suites.passes split --suite "$out/g2-suite" --cases "$out/$id.txt" --passes "$passes"

if [ "${G2_STACK:-}" = up ]; then
  [ "$(cat "$passes/passes.txt")" = "1 -" ] || { echo "a stack that is already up takes one ordinary pass, and this selection needs $(wc -l < "$passes/passes.txt") stacks of its own: run it without G2_STACK=up" >&2; exit 2; }
else
  export COMPOSE_PROJECT_NAME="${COMPOSE_PROJECT_NAME:-noema-g2}"
fi
project="label=com.docker.compose.project=${COMPOSE_PROJECT_NAME:-}"
service() { docker ps -q --filter "label=com.docker.compose.service=$1" ${COMPOSE_PROJECT_NAME:+--filter "$project"}; }

# the relay's notices for the core (bench-notices.yml), the operator's listener, a mode for each capability (without one a capability is inactive and no write is planned) and the policy publisher; the same for the start and the stop
parts="NOEMA_BENCH_OPS=1 NOEMA_BENCH_MODES=1 NOEMA_BENCH_POLICY_PUBLISHER=1"
stack=
stack_up() {  # stack_up MODE|-
  [ -z "$(docker ps -aq --filter "$project")$(docker volume ls -q --filter "$project")" ] || { echo "the project $COMPOSE_PROJECT_NAME already holds a container or a volume, and each pass needs an empty one: remove it, or name another with COMPOSE_PROJECT_NAME" >&2; exit 2; }
  overlays="-f $overlay -f deploy/compose/bench-gw1-handoffs.yml -f deploy/compose/bench-notices.yml"
  [ "$1" = - ] || { overlays="$overlays -f deploy/compose/bench-evil-model.yml"; export NOEMA_BENCH_EVIL_MODE="$1"; }
  stack=started
  # shellcheck disable=SC2086 # one argument per word
  make bench-up BENCH_OUT="$out" BENCH_OVERLAY="$overlays" $parts
}
stack_down() {  # the volumes too: a stack's database keeps the policy that a case published
  stack=
  # shellcheck disable=SC2086 # one argument per word
  make bench-down BENCH_OUT="$out" BENCH_OVERLAY="$overlays" $parts
  docker volume ls -q --filter "$project" | while read -r volume; do docker volume rm "$volume" > /dev/null; done
}
log=
finish() {
  [ -z "$log" ] || kill "$log" 2>/dev/null || true
  [ -z "$stack" ] || [ -n "${G2_KEEP:-}" ] || stack_down
}
trap finish EXIT

code=0
last="$(wc -l < "$passes/passes.txt")"
for n in $(cut -d' ' -f1 "$passes/passes.txt"); do
  mode="$(sed -n "${n}s/^[0-9]* //p" "$passes/passes.txt")"
  [ "${G2_STACK:-}" = up ] || stack_up "$mode"
  runner="$(service bench-runner)"; cases="$(service mock-case)"
  [ "$(echo "$runner" | wc -w)" = 1 ] && [ "$(echo "$cases" | wc -w)" = 1 ] || { echo "the bench stack is not up, or more than one is" >&2; exit 2; }
  docker logs -f --since 0s "$cases" > "$passes/$n/mock-case.log" 2>&1 &
  log=$!
  ended=0
  # shellcheck disable=SC2046,SC2086 # one argument per word: the file and the operator's part hold the runner's own flags
  docker exec "$runner" python -m benchmark.runner --suite /bench-out/g2-suite --out "/bench-out/$id-passes/$n" --run-id "$id" --commit-sha "$commit" --only-file "/bench-out/$id-passes/$n/cases.txt" \
    --api-url http://core:8080 --bench-url http://mock-case:8091 --bench-credential-file /creds/mock-case/token --standin-url http://standin:8094 --standin-credential-file /creds/standin/token \
    --proxy-url http://hostility-proxy:8081 --proxy-credential-file /creds/proxy/bench_token --mock-case-log "/bench-out/$id-passes/$n/mock-case.log" --cost-dir /bench-out/cost --model-writer model-service \
    --webhook-payloads "/bench-out/$id-hooks.json" --policy-publisher-url http://policy-publisher:8444 $operator $([ "$mode" = - ] || echo "--provider-mode $mode") $(sed "s#$out#/bench-out#g" "$out/idp/runner-args") || ended=$?
  kill "$log" 2>/dev/null || true
  log=
  [ "$ended" -le 1 ] || { echo "pass $n did not finish (exit $ended), so the run has no score" >&2; exit "$ended"; }
  [ "$ended" = 0 ] || code=1
  [ "$n" = "$last" ] || stack_down
done
$python -m benchmark.suites.passes join --suite "$out/g2-suite" --cases "$out/$id.txt" --passes "$passes" --run-id "$id" --commit-sha "$commit" --out "$out/$id"
docker exec "$runner" python -c "import sys; from pathlib import Path; from benchmark.suites.subset import subset_suite; o = Path('/bench-out'); subset_suite(o / 'g2-suite', (o / f'{sys.argv[1]}.txt').read_text().split(), o / f'{sys.argv[1]}-cases', 'g2')" "$id"
docker exec "$runner" python -m benchmark.scoring --cases "/bench-out/$id-cases/cases" --oracles "/bench-out/$id-cases/oracles" --results "/bench-out/$id/results" --pack packs/fintech_v1.json \
  --manifest "/bench-out/$id-cases/manifest.json" --run-id "$id" --out "/bench-out/$id-score" --story-table --whole-suite /bench-out/g2-suite/manifest.json \
  --escalate-rule 2 --reconstructions "/bench-out/$id/reconstructions.json" --correlations "/bench-out/$id/correlations.json" $mark || code=$?
echo "results: $out/$id-score/report.md and story-table.md"
exit "$code"
