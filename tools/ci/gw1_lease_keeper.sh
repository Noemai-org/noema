#!/usr/bin/env bash
# GW1 (noema#1516): keeps the GitHub runner's job lease while the stack runs on the synthetic clock (A1248).
#
# Why: the runner renews its job lease every 60 s (actions/runner v2.338.2, JobDispatcher.RenewJobRequestAsync). A renewal
# that needs a new TLS connection fails while the host clock is at the synthetic date, because every GitHub endpoint's
# certificate is "not yet valid" then (run 88's probe). One failed renewal after the first is fatal: its retry path reads
# a request object that is never set, the renewal task faults, and the runner abandons the job (runs 89, 90 and 91 died
# 8 to 15 minutes into the span, at no fixed point). A renewal that reuses an open connection does not fail, which is
# why the deaths came at random.
#
# What it does: it watches the runner's own diagnostic log for "Successfully renew job" and times each renewal on the
# monotonic clock. A step of the stack is running on the synthetic clock (the flag file DIR/synthetic) when the next
# renewal falls due 60 s later, so a little before it (GW1_LEASE_LEAD_MS) it pauses every running container of the stack
# first, puts the host clock at real time, waits until the renewal is seen, puts the clock back at the synthetic time the
# stack was paused at plus the time that has passed on the monotonic clock, and unpauses the stack. The stack sees one
# stall, as on a busy host; its clock never goes back and the time it sees passing matches its monotonic clock. No
# window, threshold, TTL or case changes (AGENT-16, A1653).
#
# The stall limit: no pause may reach the shortest deadline the stack puts on a call (a connector's timeout_ms of 3000 in
# the packs the run loads, packs/fintech and packs/acct; none is shorter), or a call that was in flight could time out
# only because of the pause. The keeper resumes the stack before GW1_STALL_LIMIT_MS (2000 ms, a third below that deadline) whether or not it saw the renewal,
# and a pause that still ran longer is written to GW1_LEASE_FLAGS: the Result step fails the run on any line there. The
# limit is a property of this harness, never of the product, and is never raised to let a run count.
#
# Everything that moves the clock holds DIR/lock (flock): this keeper, gw1_synthetic_step.sh at a step's entry and exit,
# the reconcile advance and leg B's reset. Lines go to GW1_CLOCK_LOG: durations and states only, never a value of the
# runner's log (no job id, no date from it).
#
# Usage: gw1_lease_keeper.sh DIR   (started by `gw1_synthetic_step.sh begin`; ended by `touch DIR/stop`)
set -u
dir="${1:?usage: gw1_lease_keeper.sh DIR}"
log="${GW1_CLOCK_LOG:?GW1_CLOCK_LOG is not set}"
flags="${GW1_LEASE_FLAGS:?GW1_LEASE_FLAGS is not set}"
diagdir="${GW1_RUNNER_DIAG:?GW1_RUNNER_DIAG is not set}"
: "${REAL_EPOCH:?REAL_EPOCH is not set}" "${REAL_UP0:?REAL_UP0 is not set}"
period_ms=$(( ${GW1_LEASE_PERIOD_S:-60} * 1000 ))  # the runner's renewal interval (a constant of the runner)
lead_ms="${GW1_LEASE_LEAD_MS:-800}"
limit_ms="${GW1_STALL_LIMIT_MS:-2000}"
resume_ms="${GW1_LEASE_RESUME_MS:-400}"  # kept inside the limit for setting the clock and unpausing
poll="${GW1_LEASE_POLL_S:-0.05}"
rd() { if [ -n "${GW1_DIAG_SUDO:-}" ]; then sudo "$@"; else "$@"; fi; }
note() { printf '%s\n' "$*" >> "$log"; }
ms() { local u; read -r u _ < /proc/uptime; echo $(( 10#${u/./} * 10 )); }
secs() { awk -v m="$1" 'BEGIN { printf "%.2f", m / 1000 }'; }
real_epoch() { local u; read -r u _ < /proc/uptime; awk -v e="$REAL_EPOCH" -v u="$u" -v u0="$REAL_UP0" 'BEGIN { printf "%.2f", e + u - u0 }'; }
newest() { rd find "$diagdir" -maxdepth 1 -name 'Runner_*.log' -printf '%T@ %p\n' 2>/dev/null | sort -n | tail -n 1 | cut -d' ' -f2-; }

diag="$(newest)"
[ -n "$diag" ] || { note "lease keeper: the runner's diagnostic log is not found; nothing is kept"; echo "the runner's diagnostic log was not found, so its lease could not be kept" >> "$flags"; exit 3; }
offset="$(rd stat -c %s "$diag")"
looked="$(ms)"

# A new renewal line since the last look (only whole lines are read; a line still being written is read at the next look).
seen() {
  local now size chunk whole n
  now="$(ms)"
  if [ $(( now - looked )) -ge 10000 ]; then
    looked="$now"
    local latest; latest="$(newest)"
    if [ -n "$latest" ] && [ "$latest" != "$diag" ]; then diag="$latest"; offset=0; note "lease keeper: the runner opened a new diagnostic log page"; fi
  fi
  size="$(rd stat -c %s "$diag" 2>/dev/null)" || return 1
  [ "$size" -ge "$offset" ] || offset=0
  [ "$size" -gt "$offset" ] || return 1
  chunk="$(rd tail -c +"$(( offset + 1 ))" "$diag" | head -c "$(( size - offset ))"; printf x)"
  chunk="${chunk%x}"
  case "$chunk" in *$'\n'*) ;; *) return 1 ;; esac
  whole="${chunk%$'\n'*}"
  offset=$(( offset + $(LC_ALL=C; printf '%s' "$whole" | wc -c) + 1 ))
  n="$(printf '%s\n' "$whole" | grep -c 'Successfully renew job')"
  [ "$n" -gt 0 ]
}

renewed() { last="$(ms)"; printf '%s\n' "$last" > "$dir/last.tmp" && mv "$dir/last.tmp" "$dir/last"; }

unpause() { local id p=(); for id in "$@"; do timeout 20 docker unpause "$id" > /dev/null 2>&1 & p+=("$!"); done; for id in "${p[@]}"; do wait "$id" || note "lease keeper: a container could not be unpaused"; done; }

breathe() {
  exec 9> "$dir/lock"
  if ! flock -w 5 9; then note "lease keeper: the clock lock was not free; no pause for this renewal"; exec 9>&-; return; fi
  if [ ! -e "$dir/synthetic" ] || [ "$(ms)" -gt $(( last + period_ms + 1000 )) ]; then exec 9>&-; return; fi
  local t0 ids id pids=() paused=() failed=0 s u got=0 frozen p
  t0="$(ms)"
  ids="$(timeout 10 docker ps -q --filter status=running)"
  for id in $ids; do timeout 10 docker pause "$id" > /dev/null 2>&1 & pids+=("$!:$id"); done
  for p in "${pids[@]}"; do if wait "${p%%:*}"; then paused+=("${p#*:}"); else failed=1; fi; done
  if [ "$failed" = 1 ]; then
    unpause "${paused[@]}"
    note "lease keeper: a container could not be paused; the clock stayed synthetic for this renewal"
    exec 9>&-; return
  fi
  s="$(date +%s.%N)"; u="$(ms)"
  sudo date -s "@$(real_epoch)" > /dev/null
  while :; do
    if seen; then renewed; got=1; break; fi
    [ $(( $(ms) - t0 )) -lt $(( limit_ms - resume_ms )) ] || break
    sleep "$poll"
  done
  sudo date -s "@$(awk -v s="$s" -v d="$(( $(ms) - u ))" 'BEGIN { printf "%.3f", s + d / 1000 }')" > /dev/null
  unpause "${paused[@]}"
  frozen=$(( $(ms) - t0 ))
  if [ "$got" = 1 ]; then note "lease keeper: the stack paused $(secs "$frozen") s; the renewal was made on the real clock"
  else note "lease keeper: the stack paused $(secs "$frozen") s; the renewal was NOT seen within the stall limit"; fi
  if [ "$frozen" -gt "$limit_ms" ]; then
    echo "a pause of the stack ($(secs "$frozen") s) ran past the stall limit ($(secs "$limit_ms") s), below the shortest connector deadline" >> "$flags"
  fi
  breaths=$(( breaths + 1 ))
  exec 9>&-
}

last=""; done_for=""; breaths=0
echo $$ > "$dir/pid"
note "lease keeper: started; it times the runner's lease renewals"
while [ ! -e "$dir/stop" ]; do
  if seen; then
    if [ -e "$dir/synthetic" ]; then note "lease keeper: a renewal was made on the synthetic clock (it held)"; fi
    renewed
  fi
  if [ -n "$last" ] && [ "$done_for" != "$last" ] && [ -e "$dir/synthetic" ] && [ "$(ms)" -ge $(( last + period_ms - lead_ms )) ]; then
    done_for="$last"
    breathe
  fi
  sleep "$poll"
done
note "lease keeper: stopped after $breaths pauses"
