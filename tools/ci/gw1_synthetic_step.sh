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
# State: $RUNNER_TEMP/gw1-synthetic.state holds "<synthetic epoch at the last exit> <monotonic clock then>". It is written by the
# step that begins the synthetic span (`begin`) and removed by the step that ends it (`end`). With no state file the step
# runs with the clock untouched (the span has not begun, or has ended). REAL_EPOCH and REAL_UP0 (from GITHUB_ENV) give the
# real time on the monotonic clock. Every move is logged to benchmark/out/joblog/clock.log, never to the job log.
#
# The runner's job lease: a step can run for many minutes on the synthetic clock, and the runner renews its job lease every
# 60 s; a renewal that needs a new TLS connection then fails and the runner abandons the job (runs 89, 90, 91). `begin`
# starts gw1_lease_keeper.sh, which pauses the stack and puts the clock at real time for each renewal that falls inside a
# step, and waits until it has seen one renewal, so it knows when the next falls due; `end` stops it. A step's entry and
# exit hold the same lock as the keeper (DIR/lock, DIR = $RUNNER_TEMP/gw1-lease), and neither moves the clock while a
# renewal is about to fall due: the entry waits for it on the real clock, the exit lets the keeper take it.
#
# Usage:
#   shell: bash tools/ci/gw1_synthetic_step.sh {0}      run one step's script inside the synthetic span
#   bash tools/ci/gw1_synthetic_step.sh begin START     begin the span (the clock is NOT moved here; the first step enters it)
#   bash tools/ci/gw1_synthetic_step.sh end             end the span: the clock is real and NTP is back on
set -u
state="${RUNNER_TEMP:?RUNNER_TEMP is not set}/gw1-synthetic.state"
log="${GW1_CLOCK_LOG:-benchmark/out/joblog/clock.log}"
mkdir -p "$(dirname "$log")"
lease="$RUNNER_TEMP/gw1-lease"
flags="${GW1_LEASE_FLAGS:-$(dirname "$log")/lease.flags}"
up() { cut -d' ' -f1 /proc/uptime; }
here="$(cd "$(dirname "$0")" && pwd)"
# The clock is read and set exactly, in nanoseconds and in one process (gw1_clock.py): gw1-run-93 lost time at each set to the latency of `sudo date -s` and the grain of /proc/uptime.
clk() { python3 -I "$here/gw1_clock.py" "$@"; }
ms() { local u; read -r u _ < /proc/uptime; echo $(( 10#${u/./} * 10 )); }
last_ms() { cat "$lease/last" 2>/dev/null || echo 0; }
# Until the next renewal falls due (negative when it is overdue), on the monotonic clock; the runner renews every 60 s.
due_in() { echo $(( $(last_ms) + ${GW1_LEASE_PERIOD_S:-60} * 1000 - $(ms) )); }
# Wait (at most $1 ms) until the keeper has seen a renewal after the one it last saw.
await_renewal() { local was end; was="$(last_ms)"; end=$(( $(ms) + $1 )); while [ "$(last_ms)" = "$was" ] && [ "$(ms)" -lt "$end" ]; do sleep 0.05; done; }
lock() { mkdir -p "$lease"; exec 8> "$lease/lock"; flock -w 30 8 || note "the clock lock was not free in 30 s; going on without it"; }
unlock() { flock -u 8 2>/dev/null; exec 8>&-; }
note() { printf '%s\n' "$*" >> "$log"; }
add() { python3 -I -c 'import sys; print(f"{float(sys.argv[1]) + float(sys.argv[2]) - float(sys.argv[3]):.6f}")' "$@"; }
real_now() { add "${REAL_EPOCH:?REAL_EPOCH is not set}" "$(up)" "${REAL_UP0:?REAL_UP0 is not set}"; }

case "${1:-}" in
  begin)
    start="${2:?usage: gw1_synthetic_step.sh begin START}"
    epoch="$(date -d "$start" +%s)" || { echo "begin: the synthetic start is not a date" >&2; exit 2; }
    sudo timedatectl set-ntp false
    printf '%s %s\n' "$epoch" "$(clk mono)" > "$state"
    note "synthetic span begun: start $start; the clock is set at the entry of each stack step and returned to real time at its exit"
    mkdir -p "$lease"; rm -f "$lease"/*; : > "$flags"
    if [ "${GW1_LEASE_KEEPER:-on}" = off ]; then
      # The lease probe's control run only: the keeper is not started, and the flag fails any run that counts.
      note "lease keeper NOT started (the control run of the lease probe)"
      echo "the lease keeper was switched off" >> "$flags"
      exit 0
    fi
    diag="${GW1_RUNNER_DIAG:-}"
    if [ -z "$diag" ]; then
      found="$(sudo find / -xdev -maxdepth 7 -type f -name 'Runner_*.log' -path '*/_diag/*' -printf '%T@ %p\n' 2>/dev/null | sort -n | tail -n 1 | cut -d' ' -f2-)"
      [ -z "$found" ] || diag="$(dirname "$found")"
    fi
    if [ -z "$diag" ]; then echo "begin: the runner's diagnostic log is not found, so its job lease cannot be kept" >&2; exit 3; fi
    sudo_read=""; [ -r "$diag" ] && [ -x "$diag" ] || sudo_read=1
    REAL_EPOCH="${REAL_EPOCH:?REAL_EPOCH is not set}" REAL_UP0="${REAL_UP0:?REAL_UP0 is not set}" GW1_CLOCK_LOG="$(realpath "$log")" GW1_LEASE_FLAGS="$(realpath "$flags")" \
      GW1_RUNNER_DIAG="$diag" GW1_DIAG_SUDO="$sudo_read" GW1_CASE_CLOCK_DIR="${GW1_CASE_CLOCK_DIR:-$PWD/benchmark/out/case-clock}" GW1_CASE_CLOCK_START="$start" setsid nohup bash "$(dirname "$0")/gw1_lease_keeper.sh" "$lease" < /dev/null > /dev/null 2>&1 &
    first="${GW1_LEASE_FIRST_S:-90}"
    end=$(( $(ms) + first * 1000 ))
    while [ ! -s "$lease/last" ] && [ "$(ms)" -lt "$end" ]; do sleep 0.2; done
    if [ ! -s "$lease/last" ]; then
      echo "begin: no lease renewal of the runner was seen in ${first}s, so its lease cannot be kept on the synthetic clock" >&2
      touch "$lease/stop"; exit 3
    fi
    note "lease keeper running; a renewal was seen"
    exit 0 ;;
  end)
    if [ -f "$state.active" ]; then echo "end: a step is still inside the synthetic span" >&2; exit 2; fi
    if [ -d "$lease" ]; then
      touch "$lease/stop"
      pid="$(cat "$lease/pid" 2>/dev/null)"
      if [ -n "$pid" ]; then for _ in $(seq 1 40); do kill -0 "$pid" 2>/dev/null || break; sleep 0.1; done; kill "$pid" 2>/dev/null; fi
    fi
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
  lock
  d="$(due_in)"
  if [ "$d" -gt -300 ] && [ "$d" -lt 1200 ]; then
    # A renewal falls due while the stack would be pausing: the keeper takes it first (it needs the lock and the flag).
    unlock; await_renewal 3000; lock
  fi
  rm -f "$lease/synthetic"
  ids="$(timeout 60 docker ps -q --filter status=running)"
  # A container that cannot be paused must not run on the real clock: it is killed, and the run fails on it later. `timeout` is a
  # relative timer, which a change of the clock does not move.
  # shellcheck disable=SC2086 # one id per word
  if [ -n "$ids" ] && ! timeout 120 docker pause $ids > /dev/null 2>&1; then
    left="$(timeout 60 docker ps -q --filter status=running)"
    note "exit: a container could not be paused; the ones still running are killed"
    [ -z "$left" ] || timeout 60 docker kill $left > /dev/null 2>&1 || note "exit: a container could not be killed"
  fi
  read -r s u <<< "$(clk now)"
  printf '%s %s\n' "$s" "$u" > "$state"
  sudo date -s "@$(real_now)" > /dev/null
  rm -f "$state.active"
  unlock
  note "exit: stack paused at synthetic $(date -u -d "@${s%.*}" +%Y-%m-%dT%H:%M:%SZ); host clock real at $(date -u +%Y-%m-%dT%H:%M:%SZ)"
}

if [ -f "$state" ]; then
  touch "$state.active"
  trap leave EXIT
  if [ ! -s "$lease/pid" ] || ! kill -0 "$(cat "$lease/pid")" 2>/dev/null; then
    note "entry: the lease keeper is not running"
    echo "the lease keeper was not running at a step's entry, so the runner's lease was not kept" >> "$flags"
  fi
  d="$(due_in)"
  # A renewal about to fall due is taken here, on the real clock, with the stack still paused.
  if [ "$d" -gt -300 ] && [ "$d" -lt 2500 ]; then await_renewal $(( d + 3000 )); fi
  lock
  read -r s u < "$state"
  # The wall time at the last exit plus the monotonic time since, set in the process that reads the monotonic clock (gw1_clock.py).
  sudo python3 -I "$here/gw1_clock.py" set-from "$s" "$u" > /dev/null || note "entry: the synthetic clock could not be set"
  ids="$(timeout 60 docker ps -q --filter status=paused)"
  # shellcheck disable=SC2086
  [ -z "$ids" ] || timeout 120 docker unpause $ids > /dev/null 2>&1 || note "entry: a container could not be unpaused"
  echo $$ > "$lease/synthetic"  # the keeper returns the clock to real time itself if this shell dies without its exit
  unlock
  note "entry: host clock synthetic at $(date -u +%Y-%m-%dT%H:%M:%SZ); stack unpaused"
fi

# The step's own script, as the runner would run it, in its own process group, in the background so a cancel (TERM or INT)
# is acted on at once. A step that never ends would hold the synthetic clock, and with it the runner's link, for ever (run
# 89: leg B; no cancel could reach the runner). So each step has a bound on the MONOTONIC clock (GW1_STEP_BOUND_S; a run
# setting, not a safety value; the run and leg B steps set their own, equal to their timeout-minutes): past it the step's
# whole process group is ended, the step fails, and the EXIT trap pauses the stack and returns the clock as for any exit.
bound="${GW1_STEP_BOUND_S:-900}"
case "$bound" in ''|0*|*[!0-9]*) echo "GW1_STEP_BOUND_S must be a positive whole number of seconds" >&2; exit 2 ;; esac
setsid bash --noprofile --norc -e "$script" &
child=$!
( sleep "$bound"; note "watchdog: the step ran past ${bound}s on the monotonic clock and was ended"; kill -TERM -- "-$child" 2>/dev/null; sleep 20; kill -KILL -- "-$child" 2>/dev/null ) < /dev/null > /dev/null 2>&1 &
watchdog=$!
stop_child() { kill "-$1" -- "-$child" 2>/dev/null; wait "$child"; }
trap 'stop_child TERM; kill "$watchdog" 2>/dev/null; exit 143' TERM
trap 'stop_child INT; kill "$watchdog" 2>/dev/null; exit 130' INT
wait "$child"
rc=$?
# The watchdog is ended before its sleep: ended the other way round, it would wake, log that it fired and signal a
# finished step (probe 600 logged a watchdog line for a step that ended on time).
naps="$(pgrep -P "$watchdog" 2>/dev/null)"
kill "$watchdog" 2>/dev/null
# shellcheck disable=SC2086
[ -z "$naps" ] || kill $naps 2>/dev/null
exit "$rc"
