#!/usr/bin/env bash
# The first two steps of any suite run through the bench stack (BEN-29, A2323; ported from #1912's script for the G3 bundle): reset, then `make bench-up`. Nothing else: it starts no suite, names no
# service, and writes no record. It exists so the property "the stack is reset before it starts, or the run says it was not" stays pinned (tools/ci/test_bench_stack_run.py) until a stack pair mode exists
# (bench-stack-suite.yml has none; owner EXE-16 / IL). Nothing calls it yet: `make bench-stack-run` says NOT RUN (tools/ci/bench_stack_not_run.py). SYNTHETIC; the bench profile only; no live model, no secret.
# Usage: BENCH_MAX_BODY_BYTES=<n> bash tools/ci/bench_stack_reset.sh <suite> <run_id>      (BENCH_RESET=0 skips `make reset`)
# BENCH_MAX_BODY_BYTES has no default: no body limit is approved in the repository, so a person gives it. Exit 2: bad input, the reset failed or the stack did not start (a started stack ends the run here and says so).
set -u
suite="${1:-}"
run_id="${2:-}"
die() { echo "bench_stack_reset: $1" >&2; exit 2; }
[ -n "$suite" ] && [ -n "$run_id" ] || die "usage: bench_stack_reset.sh <suite> <run_id>"
case "$run_id" in *[!A-Za-z0-9_.-]*) die "run_id may hold only letters, digits, dot, dash and underscore" ;; esac
[ "${#run_id}" -le 64 ] || die "run_id must be at most 64 characters"
body="${BENCH_MAX_BODY_BYTES:-}"
case "$body" in ''|0*|*[!0-9]*) die "BENCH_MAX_BODY_BYTES is required (no default; a positive whole number without a leading zero)" ;; esac
[ "${#body}" -le 16 ] || die "BENCH_MAX_BODY_BYTES has more than 16 digits"
here="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$here" || die "cannot enter the repository"
mode=""
case "$suite" in evil-*) mode="${suite#evil-}" ;; esac
reset_done=false
if [ "${BENCH_RESET:-1}" != "0" ]; then
  make reset || { echo "::error::make reset failed"; exit 2; }
  reset_done=true
fi
make bench-up BENCH_PROVIDER_MODE="$mode" BENCH_MAX_BODY_BYTES="$body" || { echo "::error::the bench stack did not start"; exit 2; }
echo "bench_stack_reset: the stack is up for $suite ($run_id), reset_done $reset_done; no suite was run" >&2
exit 2
