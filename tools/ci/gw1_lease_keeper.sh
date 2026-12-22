#!/usr/bin/env bash
# GW1 (noema#1516): keeps the GitHub runner's job lease while the stack runs on the synthetic clock (A1248).
#
# Why (2): the runner's listener long-polls GitHub for messages for the whole job. A poll that needs a new connection fails
# on the synthetic date; the listener then logs "Sleeping for N seconds before retrying.", builds a new connection and
# retries, and after ten failed polls in one wait it gives up and shuts the job down (BrokerMessageListener.
# GetNextMessageAsync). Each announced retry is therefore put on the real clock as well, so one failure is followed by
# a retry that connects; the count of failed polls is logged at the end.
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
# Why (3), A1669: the host's own agents connect out too. Probe 98 (on the real clock) saw hosted-compute-agent open a new TLS
# connection about every 90 s and provjobd every 90 to 240 s, its gaps all on a 30 s grid; on the synthetic date each of those
# fails as the renewal did. The keeper samples the agents' sockets (`ss`, process names only: no address is kept or written),
# times each agent's next connection from the last new socket it saw (GW1_AGENT_PERIOD_S later), and puts it on the real clock in
# the same kind of pause; a connection not seen then is waited for again one grid step later (GW1_AGENT_GRID_S).
#
# The case clock, A1668 (a): the runner, in its container, cannot move the host clock, so before each case it writes the
# case's fixed instant of the suite to GW1_CASE_CLOCK_DIR/request ("<ordinal> <instant>"; benchmark/runner/caseclock.py) and
# the keeper moves the host clock forward to it, exactly and under the lock, and answers in .../ack (MOVED, PASSED for an instant
# already behind the clock, which is never moved back and flags the run, or NOT_IN_SPAN outside a step). The keeper derives the
# instant itself from the ordinal and the span's start (GW1_CASE_CLOCK_START; gw1_clock.py case-instant): a request that names
# any other instant is REFUSED and flags the run (SR's follow-up on noema#1516, A1673). The stack is not paused for it: a move
# forward is a jump of the wall clock, as the reconcile advance is.
#
# Everything that moves the clock holds DIR/lock (flock): this keeper, gw1_synthetic_step.sh at a step's entry and exit,
# the reconcile advance and leg B's reset. Lines go to GW1_CLOCK_LOG: durations and states only, never a value of the
# runner's log (no job id, no date from it).
#
# Usage: gw1_lease_keeper.sh DIR   (started by `gw1_synthetic_step.sh begin`; ended by `touch DIR/stop`)
set -u
dir="${1:?usage: gw1_lease_keeper.sh DIR}"
state="${GW1_SYNTHETIC_STATE:-$(dirname "$dir")/gw1-synthetic.state}"  # the span's state (gw1_synthetic_step.sh), kept current by recover()
log="${GW1_CLOCK_LOG:?GW1_CLOCK_LOG is not set}"
flags="${GW1_LEASE_FLAGS:?GW1_LEASE_FLAGS is not set}"
diagdir="${GW1_RUNNER_DIAG:?GW1_RUNNER_DIAG is not set}"
: "${REAL_EPOCH:?REAL_EPOCH is not set}" "${REAL_UP0:?REAL_UP0 is not set}"
period_ms=$(( ${GW1_LEASE_PERIOD_S:-60} * 1000 ))  # the runner's renewal interval (a constant of the runner)
lead_ms="${GW1_LEASE_LEAD_MS:-800}"
limit_ms="${GW1_STALL_LIMIT_MS:-2000}"
resume_ms="${GW1_LEASE_RESUME_MS:-400}"  # kept inside the limit for setting the clock and unpausing
post_ms="${GW1_LEASE_POST_MS:-700}"  # how long an announced retry is given on the real clock to open its connection
poll="${GW1_LEASE_POLL_S:-0.05}"
agent_ss="${GW1_AGENT_SS:-sudo -n ss}"  # the host agents' sockets (they run as root, so their process names need sudo)
agent_period_ms=$(( ${GW1_AGENT_PERIOD_S:-90} * 1000 ))  # probe 98: the agents' usual gap between new connections
agent_grid_ms=$(( ${GW1_AGENT_GRID_S:-30} * 1000 ))  # probe 98: provjobd's gaps (90 to 240 s) all fell on a 30 s grid
agent_post_ms="${GW1_AGENT_POST_MS:-500}"  # how long a new agent connection is kept on the real clock for its TLS handshake
agent_sample_ms="${GW1_AGENT_SAMPLE_MS:-200}"  # how often the sockets are sampled outside a pause
case_dir="${GW1_CASE_CLOCK_DIR:-}"
case_start="${GW1_CASE_CLOCK_START:-}"  # the span's start (gw1_synthetic_step.sh begin): each case's instant is derived from it and the case's ordinal
rd() { if [ -n "${GW1_DIAG_SUDO:-}" ]; then sudo "$@"; else "$@"; fi; }
note() { printf '%s\n' "$*" >> "$log"; }
ms() { local u; read -r u _ < /proc/uptime; echo $(( 10#${u/./} * 10 )); }
here="$(cd "$(dirname "$0")" && pwd)"
clk() { python3 -I "$here/gw1_clock.py" "$@"; }  # the clock read and set exactly, in one process (gw1-run-93)
secs() { awk -v m="$1" 'BEGIN { printf "%.2f", m / 1000 }'; }
real_epoch() { local u; read -r u _ < /proc/uptime; awk -v e="$REAL_EPOCH" -v u="$u" -v u0="$REAL_UP0" 'BEGIN { printf "%.2f", e + u - u0 }'; }
newest() { rd find "$diagdir" -maxdepth 1 -name 'Runner_*.log' -printf '%T@ %p\n' 2>/dev/null | sort -n | tail -n 1 | cut -d' ' -f2-; }

diag="$(newest)"
[ -n "$diag" ] || { note "lease keeper: the runner's diagnostic log is not found; nothing is kept"; echo "the runner's diagnostic log was not found, so its lease could not be kept" >> "$flags"; exit 3; }
offset="$(rd stat -c %s "$diag")"
looked="$(ms)"

# Reads the lines the runner added since the last look (whole lines only; a line still being written is read at the next
# look) and returns 0 if there were any. It sets: renew_new=1 for a lease renewal, retry_due=<ms> for a retry the runner
# announced ("Sleeping for N seconds before retrying.": the message poll or the session after a failed connection; the
# retry opens a new connection, so it too must fall on the real clock), poll_failed=1 for a failed message poll.
renew_new=0; poll_failed=0; retry_due=""
seen() {
  local now size chunk whole wait_s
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
  case "$whole" in *'Successfully renew job'*) renew_new=1 ;; esac
  case "$whole" in *'Catch exception during get next message'*) poll_failed=1; polls_failed=$(( polls_failed + 1 )) ;; esac
  wait_s="$(printf '%s\n' "$whole" | grep -oE 'Sleeping for [0-9]+(\.[0-9]+)? seconds before retrying' | tail -n 1 | awk '{ print $3 }')"
  [ -z "$wait_s" ] || retry_due=$(( now + $(awk -v w="$wait_s" 'BEGIN { printf "%d", w * 1000 }') ))
  return 0
}

# The host agents' sockets with a remote end, one "agent local-port" line each (no address).
agent_socks() {
  $agent_ss -tnpH state all 2>/dev/null | awk '
    { if (!match($0, /users:\(\("[^"]+"/)) next
      name = substr($0, RSTART + 9, RLENGTH - 10)
      if (name ~ /^provjobd/) a = "provjobd"; else if (name ~ /^hosted-compute/) a = "hosted-compute"; else next
      if ($5 ~ /:\*$/) next
      n = split($4, p, ":"); print a, p[n] }'
}

# Samples the agents' sockets. A socket not there at the last look is a new connection: a_new names its agent, and the agent's
# next connection is timed from now. The first look only learns what is already open, so it times nothing.
declare -A a_known=() a_due=() a_done=()
a_new=""; a_sampled=0; a_primed=""; a_cost="$limit_ms"
r_max=0  # the longest a pause's end (setting the clock back and unpausing) has taken in this run (gw1-run-100 leg B: about 0.5 s, past the 0.4 s kept for it)
agents_look() {
  local now agent port fresh="" k
  declare -A cur=()
  now="$(ms)"; a_sampled="$now"
  # A sample's own cost (sudo ss can take hundreds of ms on a busy host) is kept, so that a pause samples only while it still fits (gw1-run-98).
  while read -r agent port; do
    [ -n "$agent" ] || continue
    cur["$agent:$port"]=1
    if [ -n "$a_primed" ] && [ -z "${a_known[$agent:$port]:-}" ]; then
      a_due[$agent]=$(( now + agent_period_ms )); fresh="$fresh $agent "
    fi
  done < <(agent_socks)
  a_known=(); for k in "${!cur[@]}"; do a_known[$k]=1; done
  a_primed=1
  a_new="$fresh"
  a_cost=$(( $(ms) - now ))
}

renewed() { last="$(ms)"; printf '%s\n' "$last" > "$dir/last.tmp" && mv "$dir/last.tmp" "$dir/last"; }

unpause() { local id p=(); for id in "$@"; do timeout 20 docker unpause "$id" > /dev/null 2>&1 & p+=("$!"); done; for id in "${p[@]}"; do wait "$id" || note "lease keeper: a container could not be unpaused"; done; }

# One pause of the stack on the real clock, for the runner's next connection: the lease renewal (if it falls due now; it
# ends when the renewal is seen) and an announced retry (if it falls due now; it ends post_ms after the retry starts, the
# time a new connection takes, or when the retry is seen failing). Never longer than the stall limit.
breathe() {
  local want_renew="$1" want_retry="$2" want_agents="${3:-}"
  exec 9> "$dir/lock"
  if ! flock -w 5 9; then note "lease keeper: the clock lock was not free; no pause this time"; exec 9>&-; return; fi
  if [ ! -e "$dir/synthetic" ]; then exec 9>&-; return; fi
  if [ "$want_renew" = 1 ] && [ "$(ms)" -gt $(( last + period_ms + 1000 )) ]; then want_renew=0; fi
  if [ "$want_retry" = 1 ] && [ "$(ms)" -gt $(( retry_at + 1000 )) ]; then want_retry=0; fi
  if [ "$want_renew" = 0 ] && [ "$want_retry" = 0 ] && [ -z "$want_agents" ]; then exec 9>&-; return; fi
  local t0 ids id pids=() paused=() failed=0 s m frozen p got_renew=0 got_retry=0 what a got_agents="" agents_at=""
  t0="$(ms)"
  ids="$(timeout 10 docker ps -q --filter status=running)"
  for id in $ids; do timeout 10 docker pause "$id" > /dev/null 2>&1 & pids+=("$!:$id"); done
  for p in "${pids[@]}"; do if wait "${p%%:*}"; then paused+=("${p#*:}"); else failed=1; fi; done
  if [ "$failed" = 1 ]; then
    unpause "${paused[@]}"
    note "lease keeper: a container could not be paused; the clock stayed synthetic this time"
    exec 9>&-; return
  fi
  read -r s m <<< "$(clk now)"
  sudo date -s "@$(real_epoch)" > /dev/null
  # What the pause's end will take is kept back from the limit: the larger of the fixed reserve, this pause's own start (pausing
  # and reading the clock, the mirror of unpausing and setting it) and the longest end seen in this run, plus two turns of the loop
  # (one to reach the next check, one in hand), so the last check cannot land late. The limit itself is never raised; only the time on the real clock is cut.
  local reserve it=0 i0 t_out end_ms
  reserve="$resume_ms"
  [ $(( $(ms) - t0 )) -le "$reserve" ] || reserve=$(( $(ms) - t0 ))
  [ "$r_max" -le "$reserve" ] || reserve="$r_max"
  renew_new=0; poll_failed=0
  local new_retry=""
  while :; do
    i0="$(ms)"
    retry_due=""; seen
    [ -z "$retry_due" ] || new_retry="$retry_due"
    if [ "$renew_new" = 1 ]; then renew_new=0; renewed; got_renew=1; fi
    if [ "$want_retry" = 1 ] && { [ "$poll_failed" = 1 ] || [ "$(ms)" -ge $(( retry_at + post_ms )) ]; }; then got_retry=1; fi
    if [ -n "$want_agents" ] && [ $(( $(ms) - t0 + a_cost + it )) -lt $(( limit_ms - reserve )) ]; then
      agents_look
      for a in $want_agents; do case "$a_new" in *" $a "*) case "$got_agents" in *" $a "*) ;; *) got_agents="$got_agents $a " ;; esac ;; esac; done
      if [ -z "$agents_at" ] && [ -n "$got_agents" ] && all_in "$want_agents" "$got_agents"; then agents_at="$(ms)"; fi
    fi
    { [ "$want_renew" = 0 ] || [ "$got_renew" = 1 ]; } && { [ "$want_retry" = 0 ] || [ "$got_retry" = 1 ]; } &&
      { [ -z "$want_agents" ] || { [ -n "$agents_at" ] && [ "$(ms)" -ge $(( agents_at + agent_post_ms )) ]; }; } && break
    [ $(( $(ms) - t0 + 2 * it )) -lt $(( limit_ms - reserve )) ] || break  # one turn to the next check, and one kept in hand
    sleep "$poll"
    it=$(( $(ms) - i0 ))
  done
  t_out="$(ms)"
  # Back at the wall time of the pause plus the monotonic time since, exactly: a clock set short makes a monotonic wait end before the wall deadline it waited for (gw1-run-93).
  sudo python3 -I "$here/gw1_clock.py" set-from "$s" "$m" > /dev/null || note "lease keeper: the synthetic clock could not be set"
  unpause "${paused[@]}"
  frozen=$(( $(ms) - t0 ))
  end_ms=$(( $(ms) - t_out )); [ "$end_ms" -le "$r_max" ] || r_max="$end_ms"
  [ -z "$new_retry" ] || retry_at="$new_retry"
  what=""
  if [ "$want_renew" = 1 ]; then
    if [ "$got_renew" = 1 ]; then what="the renewal was made on the real clock"; else what="the renewal was NOT seen within the stall limit"; fi
  fi
  if [ "$want_retry" = 1 ]; then
    what="${what:+$what; }the announced retry started on the real clock$( [ "$poll_failed" = 1 ] && echo ' and failed' )"
  fi
  for a in $want_agents; do
    case "$got_agents" in
      *" $a "*) what="${what:+$what; }$a's connection was made on the real clock" ;;
      *) what="${what:+$what; }$a's connection was NOT seen within the stall limit" ;;  # the main loop waits for it at the next grid step
    esac
  done
  note "lease keeper: the stack paused $(secs "$frozen") s; $what"
  if [ "$frozen" -gt "$limit_ms" ]; then
    echo "a pause of the stack ($(secs "$frozen") s) ran past the stall limit ($(secs "$limit_ms") s), below the shortest connector deadline" >> "$flags"
  fi
  breaths=$(( breaths + 1 ))
  exec 9>&-
}

# all_in WANTED GOT: every agent named in WANTED is in GOT.
all_in() { local a; for a in $1; do case "$2" in *" $a "*) ;; *) return 1 ;; esac; done; return 0; }

# The case clock (A1668 (a)): one request served at a time, each only once (a request whose answer is already there is left).
case_clock() {
  [ -n "$case_dir" ] && [ -s "$case_dir/request" ] || return 0
  local asked="" answered="" ordinal at ahead verdict rc
  IFS= read -r asked < "$case_dir/request" || [ -n "$asked" ] || return 0
  [ ! -s "$case_dir/ack" ] || { IFS= read -r answered < "$case_dir/ack" || true; }
  case "$answered" in "$asked "*) return 0 ;; esac
  read -r ordinal at _ <<< "$asked"
  exec 9> "$dir/lock"
  if [ -z "$at" ] || case "$ordinal" in ''|*[!0-9]*) true ;; *) false ;; esac; then
    verdict=NOT_SET; note "case clock: a request that names no case and instant was refused"
  elif [ -z "$case_start" ]; then
    verdict=REFUSED; note "case clock: case $ordinal's instant was refused: the keeper was given no suite start"
    echo "the keeper was given no suite start, so case $ordinal's instant could not be derived (A1673)" >> "$flags"
  elif [ "$(clk case-instant "$case_start" "$ordinal" 2>/dev/null)" != "$at" ]; then
    # Only the instant the ordinal gives is ever moved to (SR's follow-up on noema#1516, A1673): a request naming any other
    # forward instant would move the synthetic clock where no case of the suite starts.
    verdict=REFUSED; note "case clock: case $ordinal asked for an instant its ordinal does not give; refused"
    echo "case $ordinal asked for an instant its ordinal does not give, so the clock was not moved (A1673)" >> "$flags"
  elif ! flock -w 5 9; then
    verdict=NOT_SET; note "case clock: the clock lock was not free; case $ordinal's instant was not set"
  elif [ ! -e "$dir/synthetic" ]; then
    verdict=NOT_IN_SPAN; note "case clock: case $ordinal asked for its instant outside a step"
  else
    ahead="$(clk until "$at" 2>/dev/null)"
    sudo python3 -I "$here/gw1_clock.py" forward-to "$at" > /dev/null; rc=$?
    case "$rc" in
      0) verdict=MOVED; note "case clock: case $ordinal moved forward $ahead s" ;;
      3) verdict=PASSED; note "case clock: the clock was already past case $ordinal's instant; it is never moved back"
         echo "the host was already past case $ordinal's instant, so the case could not start there (A1668)" >> "$flags" ;;
      *) verdict=NOT_SET; note "case clock: case $ordinal's instant could not be set" ;;
    esac
  fi
  exec 9>&-
  printf '%s %s\n' "$asked" "$verdict" > "$case_dir/ack.tmp" && mv -f "$case_dir/ack.tmp" "$case_dir/ack"
}

# The dead man's switch: a step's shell that dies without its exit (a SIGKILL, say) would leave the host clock synthetic for
# good, and the runner could never report again (every dead run stayed "in progress" with no log). If the shell named in
# the flag is gone, the stack is paused and the clock is put at real time here, as the step's exit would have done.
orphaned() {
  local pid; pid="$(cat "$dir/synthetic" 2>/dev/null)"
  [ -n "$pid" ] && ! kill -0 "$pid" 2>/dev/null
}
recover() {
  exec 9> "$dir/lock"; flock -w 5 9
  orphaned || { exec 9>&-; return; }
  local ids s m
  ids="$(timeout 10 docker ps -q --filter status=running)"
  # shellcheck disable=SC2086
  if [ -n "$ids" ] && ! timeout 60 docker pause $ids > /dev/null 2>&1; then
    ids="$(timeout 10 docker ps -q --filter status=running)"
    [ -z "$ids" ] || timeout 60 docker kill $ids > /dev/null 2>&1
  fi
  read -r s m <<< "$(clk now)"
  [ ! -f "$state" ] || printf '%s %s\n' "$s" "$m" > "$state"
  sudo date -s "@$(real_epoch)" > /dev/null
  rm -f "$dir/synthetic" "$state.active"
  note "lease keeper: the step's shell died without its exit; the stack was paused and the clock put at real time here"
  echo "a step's shell died inside the synthetic span without its exit" >> "$flags"
  exec 9>&-
}

last=""; done_for=""; retry_at=""; retry_done=""; breaths=0; polls_failed=0
echo $$ > "$dir/pid"
note "lease keeper: started; it times the runner's lease renewals and announced retries"
while [ ! -e "$dir/stop" ]; do
  renew_new=0; poll_failed=0; retry_due=""
  if seen; then
    if [ "$renew_new" = 1 ]; then
      if [ -e "$dir/synthetic" ]; then note "lease keeper: a renewal was made on the synthetic clock (it held)"; fi
      renewed
    fi
    if [ "$poll_failed" = 1 ]; then note "lease keeper: the runner's message poll failed$( [ -e "$dir/synthetic" ] && echo ' on the synthetic clock' )"; fi
    [ -z "$retry_due" ] || retry_at="$retry_due"
  fi
  if orphaned; then recover; fi
  case_clock
  [ $(( $(ms) - a_sampled )) -lt "$agent_sample_ms" ] || agents_look
  if [ -e "$dir/synthetic" ]; then
    now="$(ms)"; r=0; t=0; due=""
    for a in "${!a_due[@]}"; do
      d="${a_due[$a]}"
      if [ "$now" -gt $(( d + 1000 )) ]; then while [ "$d" -le "$now" ]; do d=$(( d + agent_grid_ms )); done; a_due[$a]="$d"; fi  # a time passed outside a step: the next on the grid
      if [ "${a_done[$a]:-}" != "$d" ] && [ "$now" -ge $(( d - lead_ms )) ]; then due="$due $a "; a_done[$a]="$d"; fi
    done
    if [ -n "$last" ] && [ "$done_for" != "$last" ] && [ "$now" -ge $(( last + period_ms - lead_ms )) ]; then r=1; done_for="$last"; fi
    if [ -n "$retry_at" ] && [ "$retry_done" != "$retry_at" ] && [ "$now" -ge $(( retry_at - lead_ms )) ]; then t=1; retry_done="$retry_at"; fi
    # A renewal and a retry that fall due close together share one pause.
    if [ "$r" = 1 ] && [ -n "$retry_at" ] && [ "$retry_done" != "$retry_at" ] && [ "$retry_at" -le $(( last + period_ms + 600 )) ]; then t=1; retry_done="$retry_at"; fi
    if [ "$t" = 1 ] && [ -n "$last" ] && [ "$done_for" != "$last" ] && [ $(( last + period_ms )) -le $(( retry_at + 600 )) ]; then r=1; done_for="$last"; fi
    if [ "$r" = 1 ] || [ "$t" = 1 ] || [ -n "$due" ]; then breathe "$r" "$t" "$due"; fi
  fi
  sleep "$poll"
done
note "lease keeper: stopped after $breaths pauses; the runner's message poll failed $polls_failed times"
