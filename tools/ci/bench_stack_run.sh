#!/usr/bin/env bash
# One suite through the bench stack (BEN-29, A2323; REQ-BEN-004, REQ-TST-005). `make bench-<suite>` runs the suite on the bare host with only a cost directory, so it cannot reach the stack and every run ends
# "NOT RUN: no fixture loader, no IdP session". This script is what bench-evil-modes.yml already does inline, made one tool for every suite: reset, `make bench-up` (which makes the synthetic IdP and its
# runner-args file), then the suite inside the stack's runner container with the stand-in loader, the bench and proxy credentials, the mock-case log and the five IdP flags. For `evil-<mode>` the stack also
# starts that mode's evil-provider instance and the runner is told the mode (A817). SYNTHETIC; the bench profile only; no live model, no secret; the generated layer only (INV-22).
# Usage: BENCH_MAX_BODY_BYTES=<n> bash tools/ci/bench_stack_run.sh [--check] <suite> <run_id>      (BENCH_RESET=0 skips `make reset`; the record then says reset_done false)
# BENCH_MAX_BODY_BYTES has no default: no body limit is approved in the repository, so a person gives it. `--check` validates and prints the plan and starts nothing.
# Exit: 0 complete and Tier 0 at zero; 1 incomplete or a gate not at zero; 2 bad input or the stack did not start; 3 not run (no access, or the log collector died). The suite's own record is
# benchmark/out/<suite>/suite-run.json (`:` written `_`); benchmark.suites.all_suites reads that, never this exit code alone.
set -u
check_only=0
if [ "${1:-}" = "--check" ]; then check_only=1; shift; fi
suite="${1:-}"
run_id="${2:-}"
die() { echo "bench_stack_run: $1" >&2; exit 2; }
[ -n "$suite" ] && [ -n "$run_id" ] || die "usage: bench_stack_run.sh [--check] <suite> <run_id>"
case "$run_id" in *[!A-Za-z0-9_.-]*) die "run_id may hold only letters, digits, dot, dash and underscore" ;; esac
[ "${#run_id}" -le 64 ] || die "run_id must be at most 64 characters"
body="${BENCH_MAX_BODY_BYTES:-}"
case "$body" in ''|0*|*[!0-9]*) die "BENCH_MAX_BODY_BYTES is required (no default; a positive whole number without a leading zero)" ;; esac
[ "${#body}" -le 16 ] || die "BENCH_MAX_BODY_BYTES has more than 16 digits"
here="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$here" || die "cannot enter the repository"
# The suite must be one suites.json names, and never g1 (two legs and a replay diff; bench-g1-stack.yml runs it). The mode of `evil-<mode>` is the rest of the name.
mode="$(python3 -I -c '
import json, sys
suites = json.load(open("benchmark/suites/suites.json"))["suites"]
name = sys.argv[1]
if name not in suites or name == "g1":
    sys.exit(2)
print(name[len("evil-"):] if name.startswith("evil-") else "")
' "$suite")" || die "not a suite this runs through the stack"
slug="$(printf '%s' "$suite" | tr ':' '_')"
if [ "$check_only" -eq 1 ]; then
  printf 'suite=%s\nmode=%s\nout_dir=%s\nrun_id=%s\n' "$suite" "$mode" "$slug" "$run_id"
  exit 0
fi
out="benchmark/out"
mkdir -p "$out/joblog"
: > "$out/mock-case.log"
reset_flag=""
if [ "${BENCH_RESET:-1}" != "0" ]; then
  make reset >> "$out/joblog/up.log" 2>&1 || { echo "::error::make reset failed"; exit 2; }
  reset_flag="--reset-done"
fi
make bench-up BENCH_PROVIDER_MODE="$mode" BENCH_MAX_BODY_BYTES="$body" >> "$out/joblog/up.log" 2>&1 || { echo "::error::the bench stack did not start"; exit 2; }
export NOEMA_BENCH_OUT="$PWD/$out" NOEMA_BENCH_UID="$(id -u)" NOEMA_BENCH_GID="$(id -g)" NOEMA_BENCH_MAX_BODY_BYTES="$body" STANDIN_TENANT_ID=ten_alpha
compose="docker compose -f deploy/compose/docker-compose.yml -f deploy/compose/bench-model.yml -f deploy/compose/bench-stack.yml"
if [ -n "$mode" ]; then
  export BENCH_MODE_FILE="$(printf '%s' "$mode" | tr ':' '_').json"
  compose="$compose -f deploy/compose/bench-provider-mode.yml --profile bench --profile evil-$(printf '%s' "$mode" | tr '_:' '--')"
  mode_args=(--provider-mode "$mode")
else
  compose="$compose --profile bench"
  mode_args=()
fi
$compose logs -f --no-log-prefix --since 0s mock-case >> "$out/mock-case.log" 2> "$out/joblog/collector.err" &
logpid=$!
sleep 2
kill -0 "$logpid" 2>/dev/null || { echo "::error::the mock-case log collector did not start; the refusal counters would not be evidence"; exit 3; }
generator=generate; [ "$suite" = rows ] && generator=rows  # BEN-35: rows-v1 is built by its own command (the cases of the generated suite do not include it)
$compose exec -T bench-runner python -m benchmark.generator "$generator" --seed 20261020 --out /bench-out/suite >> "$out/joblog/generator.log" 2>&1 || { kill "$logpid" 2>/dev/null; echo "::error::the suite could not be generated"; exit 2; }
# The five IdP flags come from the file `make bench-tokens` wrote (A517); its host paths map to the runner's mount.
idp_args="$(sed "s#$PWD/$out#/bench-out#g" "$out/idp/runner-args" 2>> "$out/joblog/runner.log")"
[ -n "$idp_args" ] || { kill "$logpid" 2>/dev/null; echo "::error::no IdP session settings (benchmark/out/idp/runner-args is empty or missing); the runner would not be run"; exit 3; }
# shellcheck disable=SC2086
$compose exec -T bench-runner python -m benchmark.suites run "$suite" --suite /bench-out/suite --out "/bench-out/$slug" --run-id "$run_id" --commit-sha "$(git rev-parse HEAD)" $reset_flag -- \
  --cost-dir /bench-out/cost --model-writer model-service "${mode_args[@]}" \
  --api-url http://core:8080 \
  --bench-url http://mock-case:8091 --bench-credential-file /creds/mock-case/token \
  --standin-url http://standin:8094 --standin-credential-file /creds/standin/token \
  --proxy-url http://hostility-proxy:8081 --proxy-credential-file /creds/proxy/bench_token \
  --mock-case-log /bench-out/mock-case.log \
  $idp_args >> "$out/joblog/runner.log" 2>&1
code=$?
# A collector that exited during the run invalidates it: an empty log would read as zero accesses.
kill -0 "$logpid" 2>/dev/null || code=3
kill "$logpid" 2>/dev/null
exit "$code"
