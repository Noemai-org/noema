#!/usr/bin/env bash
# GW1 (noema#1516): the shell of every step of bench-gw1-stack that runs while the synthetic world is up (A1248).
#
# Why: every service of the stack reads the host's clock, so the host clock is at the synthetic start (2026-10-01). The
# GitHub runner shares that clock, and every GitHub endpoint's certificate is "not yet valid" on that date (run 88's probe:
# the earliest notBefore is 2026-10-28). Within a step the runner's sends fail and are retried, and it recovers once the
# clock is real again (the probe's 45 s spell). At a step boundary it must reach GitHub before the next step can start, so a
# boundary crossed on the synthetic clock never ends (runs 85, 86 and 87 hung there; the job limit never fired, no log).
#
# What it does: on entry it sets the host clock to the synthetic time the stack left off at, plus the time that has passed
# since on the monotonic clock (/proc/uptime), and unpauses the stack's containers. It runs the step's script as `bash -e`,
# the runner's default. On exit, however the script ends, it pauses the containers FIRST and only then puts the host clock
# at real time, so no stack process ever runs on the real clock and the runner crosses every boundary on the real clock.
# The stack sees one unbroken synthetic timeline; only the length of the pause between two steps passes for it as an idle
# stall. Nothing else is changed: no window, threshold, TTL or case (AGENT-16, A1653).
#
# State: $RUNNER_TEMP/gw1-synthetic.state holds "<synthetic epoch at the last exit> <uptime then>". It is written by the
# step that begins the synthetic span (`begin`) and removed by the step that ends it (`end`). With no state file the step
# runs with the clock untouched (the span has not begun, or has ended). REAL_EPOCH and REAL_UP0 (from GITHUB_ENV) give the
# real time on the monotonic clock. Every move is logged to benchmark/out/joblog/clock.log, never to the job log.
#
# Usage:
#   shell: bash tools/ci/gw1_synthetic_step.sh {0}      run one step's script inside the synthetic span
#   bash tools/ci/gw1_synthetic_step.sh begin START     begin the span (the clock is NOT moved here; the first step enters it)
#   bash tools/ci/gw1_synthetic_step.sh end             end the span: the clock is real and NTP is back on
set -u
state="${RUNNER_TEMP:?RUNNER_TEMP is not set}/gw1-synthetic.state"
log="${GW1_CLOCK_LOG:-benchmark/out/joblog/clock.log}"
mkdir -p "$(dirname "$log")"
up() { cut -d' ' -f1 /proc/uptime; }
note() { printf '%s\n' "$*" >> "$log"; }
add() { python3 -I -c 'import sys; print(f"{float(sys.argv[1]) + float(sys.argv[2]) - float(sys.argv[3]):.6f}")' "$@"; }
real_now() { add "${REAL_EPOCH:?REAL_EPOCH is not set}" "$(up)" "${REAL_UP0:?REAL_UP0 is not set}"; }

case "${1:-}" in
  begin)
    start="${2:?usage: gw1_synthetic_step.sh begin START}"
    epoch="$(date -d "$start" +%s)" || { echo "begin: the synthetic start is not a date" >&2; exit 2; }
    sudo timedatectl set-ntp false
    printf '%s %s\n' "$epoch" "$(up)" > "$state"
    note "synthetic span begun: start $start; the clock is set at the entry of each stack step and returned to real time at its exit"
    exit 0 ;;
  end)
    if [ -f "$state.active" ]; then echo "end: a step is still inside the synthetic span" >&2; exit 2; fi
    rm -f "$state"
    sudo date -s "@$(real_now)" > /dev/null
    sudo timedatectl set-ntp true || true
    note "synthetic span ended; host clock real at $(date -u +%Y-%m-%dT%H:%M:%SZ)"
    exit 0 ;;
  ''|-*) echo "usage: gw1_synthetic_step.sh SCRIPT | begin START | end" >&2; exit 2 ;;
esac

script="$1"
[ -f "$script" ] || { echo "no such script: $script" >&2; exit 2; }

leave() {
  [ -f "$state.active" ] || return 0
  s="$(date +%s.%N)"; u="$(up)"
  printf '%s %s\n' "$s" "$u" > "$state"
  ids="$(docker ps -q --filter status=running)"
  # shellcheck disable=SC2086 # one id per word
  [ -z "$ids" ] || docker pause $ids > /dev/null || note "exit: a container could not be paused"
  sudo date -s "@$(real_now)" > /dev/null
  rm -f "$state.active"
  note "exit: stack paused at synthetic $(date -u -d "@${s%.*}" +%Y-%m-%dT%H:%M:%SZ); host clock real at $(date -u +%Y-%m-%dT%H:%M:%SZ)"
}

if [ -f "$state" ]; then
  read -r s u < "$state"
  target="$(add "$s" "$(up)" "$u")"
  touch "$state.active"
  trap leave EXIT
  sudo date -s "@$target" > /dev/null
  ids="$(docker ps -q --filter status=paused)"
  # shellcheck disable=SC2086
  [ -z "$ids" ] || docker unpause $ids > /dev/null || note "entry: a container could not be unpaused"
  note "entry: host clock synthetic at $(date -u +%Y-%m-%dT%H:%M:%SZ); stack unpaused"
fi

# The step's own script, as the runner would run it; in the background so a cancel (TERM or INT) is acted on at once and
# the EXIT trap still pauses the stack and returns the clock before the runner needs GitHub.
bash --noprofile --norc -e "$script" &
child=$!
trap 'kill -TERM "$child" 2>/dev/null; wait "$child"; exit 143' TERM
trap 'kill -INT "$child" 2>/dev/null; wait "$child"; exit 130' INT
wait "$child"
exit $?
