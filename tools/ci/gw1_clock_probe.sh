#!/usr/bin/env bash
# GW1 (noema#1516): does the runner keep its link to GitHub while the host clock is at the synthetic start (A1248)?
#
# Runs 85, 86 and 87 stopped reporting to GitHub after the host clock was set to the synthetic start: no step
# after that point was ever reported, the job limit never fired, and the job log was never stored. This probe sets the
# same synthetic clock for a short, bounded spell inside ONE step, makes the runner send output during that spell, puts
# the clock back on the monotonic clock, and then reports, from the runner's own diagnostic log, which of its calls
# failed during the spell and why. It changes nothing the stack sees: the stack is not up yet, and the clock is
# back at real time before the step ends.
#
# Usage: gw1_clock_probe.sh SYNTHETIC_START SPELL_SECONDS OUT_DIR
# Exit: 0 the link held; 1 the runner's link failed during the spell (the run must not go on: it would hang); 2 bad use.
set -u
start="${1:-}"; spell="${2:-}"; out="${3:-}"
[ -n "$start" ] && [ -n "$out" ] || { echo "usage: gw1_clock_probe.sh SYNTHETIC_START SPELL_SECONDS OUT_DIR" >&2; exit 2; }
case "$spell" in ''|0*|*[!0-9]*) echo "SPELL_SECONDS must be a positive whole number" >&2; exit 2 ;; esac
[ "$spell" -le 120 ] || { echo "SPELL_SECONDS must be at most 120" >&2; exit 2; }
mkdir -p "$out"
log="$out/clock-probe.log"
: > "$log"

# The runner's own diagnostic logs (the Worker runs the job, the Listener holds the job's lease).
diag_files() { sudo find / -xdev -path '*/_diag/*' \( -name 'Worker_*.log' -o -name 'Runner_*.log' \) -type f 2>/dev/null; }
# Only the shape of a failure is kept: no query string (a storage URL may carry a signature), no header, no token.
failures() {  # reads stdin
  sudo grep -h -E 'Exception|SSL|certificate|NotYetValid|RemoteCertificate' 2>/dev/null \
    | sed -E 's/\?[^ "]*//g; s/(Bearer|Basic|token|sig|signature)[=: ][^ "]*/\1 [removed]/Ig' | cut -c1-300
}

hosts() {
  diag_files | xargs -r sudo grep -h -o -E 'https://[A-Za-z0-9.-]+' 2>/dev/null | sed 's#https://##' | sort -u
}
echo "runner hosts seen in the diagnostic logs:" >> "$log"
hosts >> "$log"

echo "certificate validity of each host (read at real time):" >> "$log"
for h in $(hosts); do
  dates="$(echo | timeout 15 openssl s_client -connect "$h:443" -servername "$h" 2>/dev/null | openssl x509 -noout -startdate -enddate 2>/dev/null | tr '\n' ' ')"
  echo "  $h ${dates:-no certificate read}" >> "$log"
done

# Every line already in the diagnostic logs is before the spell; only lines added during it are read afterwards.
declare -A before
for f in $(diag_files); do before["$f"]="$(sudo wc -l < "$f")"; done

real_epoch="$(date +%s)"; up0="$(cut -d' ' -f1 /proc/uptime)"
echo "SYNTHETIC: host clock set to $start for ${spell}s (real wall time at the set: $(date -u +%Y-%m-%dT%H:%M:%SZ))" >> "$log"
sudo timedatectl set-ntp false
sudo date -s "$start" > /dev/null
# The runner sends output while the clock is synthetic, as it does during the suite.
i=0
while [ "$i" -lt "$spell" ]; do echo "clock probe: synthetic second $i"; sleep 5; i=$((i + 5)); done
direct=""
for h in $(hosts); do
  r="$(timeout 15 curl -sS -o /dev/null -w '%{http_code}' "https://$h/" 2>&1 | sed -E 's/\?[^ "]*//g' | cut -c1-200)"
  direct="$direct  $h: $r"$'\n'
done
up1="$(cut -d' ' -f1 /proc/uptime)"
target="$(python3 -c "import sys; print(int(float(sys.argv[1]) + float(sys.argv[3]) - float(sys.argv[2])))" "$real_epoch" "$up0" "$up1")"
sudo date -s "@$target" > /dev/null
sudo timedatectl set-ntp true || true
echo "host clock returned to real time at $(date -u +%Y-%m-%dT%H:%M:%SZ)" >> "$log"
echo "a direct call to each host while the clock was synthetic:" >> "$log"
printf '%s' "$direct" >> "$log"

found=0
echo "the runner's failed calls during the spell:" >> "$log"
for f in $(diag_files); do
  n="${before[$f]:-0}"
  lines="$(sudo tail -n "+$((n + 1))" "$f" | failures)"
  if [ -n "$lines" ]; then found=1; echo "  in $(basename "$f"):" >> "$log"; echo "$lines" | head -n 40 | sed 's/^/    /' >> "$log"; fi
done
if printf '%s' "$direct" | grep -q -i -E 'certificate|SSL|not yet valid'; then found=1; fi
[ "$found" -eq 0 ] && echo "  none" >> "$log"
cat "$log"
exit "$found"
