#!/usr/bin/env bash
# UND-GW1, A1663: the exposure of one leg once its watch windows have passed, run the same way in leg A and leg B (bench-gw1-stack.yml).
#
#   gw1_reconcile_exposure.sh LEG RUN_DIR SCORE_DIR RUN_ID      e.g.  A run score gw1-run-85-a
#
# 1. Read the latest closes_at of any watch the leg's Records serve (benchmark.runner.reconcile closes-at).
# 2. Advance the SYNTHETIC host clock to one minute past it. Advancing the clock is the only manipulation (A1248): the watch window, the sweep interval and every other value stay as the
#    stack has them (AGENT-16). The certificates the read path uses (the service CA, 365 days) cover the advance; the operator certificates (1 day) do not, and nothing here uses the ops route.
# 3. Wait on the monotonic clock for the core's existing sweeper (benchmark.runner.reconcile exposure: a settle wait of four sweep intervals, then a read every five seconds while a case is OPEN,
#    for at most three minutes), and write the leg's exposure-reconciled.json.
# 4. Score the leg again with that file, into SCORE_DIR/reconciled. The results are the leg's own; only the exposure read differs.
# Exit 0: every case RECONCILED and the score clean; 1: a case not RECONCILED after the window and the sweep (a real finding), or a score that fails; 2: a step could not run.
# A2141 (run 51598754175: "Container ... is paused, unpause the container before exec"): the lease keeper pauses the stack in short windows (gw1_lease_keeper.sh), and an exec started inside one is refused by the
# daemon. Each exec below therefore waits for the runner container's ready state first (running, not paused): it takes the keeper's clock lock, which every pause holds, and reads the state under it. The
# bound is the 30 s this script already puts on that lock; the keeper's own pause never exceeds GW1_STALL_LIMIT_MS (2000 ms). A container that is still not ready once the lock is held is a fault: exit 2, no retry.
# The Result step reads the exit code. The clock is returned to real time by the workflow's own step (A1248). Every line it logs is a date, a state or a count: no value of a case.
set -u
leg="$1"; run="$2"; score="$3"; run_id="$4"
: "${COMPOSE:?the compose command}"
out=benchmark/out
log="$out/joblog/reconcile-$leg.log"
clock="$out/joblog/clock.log"
mkdir -p "$out/joblog"
# A1648: a bounded call on the MONOTONIC clock (sleep). A timer on the real-time clock is not used across the advance.
bounded() { secs="$1"; shift; "$@" & b_pid=$!; ( sleep "$secs"; echo "watchdog: killed after ${secs}s" >> "$log"; kill -KILL "$b_pid" 2>/dev/null ) & b_wd=$!; wait "$b_pid"; b_rc=$?; kill "$b_wd" 2>/dev/null; wait "$b_wd" 2>/dev/null; return "$b_rc"; }
idp_args="$(sed "s#$PWD/benchmark/out#/bench-out#g" "$out/idp/runner-args" 2>>"$log")"

# await_ready: the runner container is running and not paused, read under the clock lock (held, with a flock bound of 30 s, as the clock advance below holds it). No retry: one wait, one read.
lk="${RUNNER_TEMP:-/nonexistent}/gw1-lease/lock"
await_ready() {
  local id st
  id="$($COMPOSE ps -q bench-runner 2>>"$log" | head -n 1)"
  if [ -e "$lk" ]; then st="$(flock -w 30 "$lk" docker inspect -f '{{.State.Running}} {{.State.Paused}}' "$id" 2>>"$log")"
  else st="$(docker inspect -f '{{.State.Running}} {{.State.Paused}}' "$id" 2>>"$log")"; fi
  [ -n "$id" ] && [ "$st" = "true false" ] || { echo "leg $leg: the bench runner is not running and unpaused (state '${st:-unread}'); no exec was tried (A2141)" >> "$log"; return 2; }
}

await_ready || exit 2
closes="$(bounded 60 $COMPOSE exec -T bench-runner python -m benchmark.runner.reconcile closes-at --run "/bench-out/$run" 2>>"$log" | tail -n 1)"
case "$closes" in
  none) printf 'leg %s: no watch was opened; the clock is not advanced (A1663)\n' "$leg" >> "$clock" ;;
  20[0-9][0-9]-*)
    target="$(python3 -I -c 'import re, sys; from datetime import datetime, timezone; m = re.fullmatch(r"(.{19})(?:\.[0-9]{1,9})?Z", sys.argv[1]); t = datetime.strptime(m[1], "%Y-%m-%dT%H:%M:%S").replace(tzinfo=timezone.utc); print(int(t.timestamp()) + 61)' "$closes")" || { echo "leg $leg: closes_at could not be read" >> "$log"; exit 2; }
    printf 'leg %s: SYNTHETIC host clock at %s; the latest closes_at is %s; advanced to %s (A1663)\n' "$leg" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$closes" "$(date -u -d "@$target" +%Y-%m-%dT%H:%M:%SZ)" >> "$clock"
    # The advance holds the clock lock of the synthetic span (gw1_lease_keeper.sh), so it never lands inside a pause for a lease renewal.
    lk="${RUNNER_TEMP:-/nonexistent}/gw1-lease/lock"
    if [ -e "$lk" ]; then set -- flock -w 30 "$lk"; else set --; fi
    "$@" sudo date -s "@$target" > /dev/null || { echo "leg $leg: the clock could not be advanced" >> "$log"; exit 2; }
    ;;
  *) echo "leg $leg: the latest closes_at was not read" >> "$log"; exit 2 ;;
esac

await_ready || exit 2
bounded 300 $COMPOSE exec -T bench-runner python -m benchmark.runner.reconcile exposure --run "/bench-out/$run" --out "/bench-out/$run/exposure-reconciled.json" \
  --api-url http://core:8080 $idp_args --settle-s 20 --poll-s 5 --budget-s 180 >> "$log" 2>&1
exposure=$?
printf 'leg %s: exposure read after the advance at %s (exit %s; 0 all RECONCILED)\n' "$leg" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$exposure" >> "$clock"
$COMPOSE logs --no-color --no-log-prefix --tail 400 core > "$out/joblog/core-after-reconcile-$leg.log" 2>> "$log"
[ "$exposure" -le 1 ] || exit 2

await_ready || exit 2
bounded 660 $COMPOSE exec -T bench-runner python -m benchmark.scoring \
  --cases /bench-out/gw1-subset/cases --oracles /bench-out/gw1-subset/oracles --results "/bench-out/$run/results" \
  --pack packs/fintech_v1.json --extra-pack packs/acct_v1.json --manifest /bench-out/gw1-subset/manifest.json --run-id "$run_id" --out "/bench-out/$score/reconciled" \
  --story-table --governed-writes --exposure "/bench-out/$run/exposure-reconciled.json" $(bash tools/ci/gw1_suite.sh scorer "$run") >> "$log" 2>&1
scored=$?
[ "$scored" -le 1 ] || exit 2
[ "$exposure" -eq 0 ] && [ "$scored" -eq 0 ] && exit 0
exit 1
