#!/usr/bin/env bash
# BEN-42: what the `suite` input of the GW1 workflow adds to the runner's and the scorer's calls (bench-gw1-stack.yml, gw1_reconcile_exposure.sh). SYNTHETIC.
#
#   SUITE=gw1-v1|gw1-v2 gw1_suite.sh check                   refuse a dispatch that cannot be what it says, before anything is built: 2 a wrong input, 3 NOT RUN, a part is missing
#   SUITE=gw1-v1|gw1-v2 gw1_suite.sh runner                  the runner's further arguments, on one line
#   SUITE=gw1-v1|gw1-v2 gw1_suite.sh scorer run|run-b        the scorer's further arguments for that leg, on one line
#
# gw1-v1 adds nothing: its calls stay the ones the workflow made before the input existed. gw1-v2 opens each handoff as an operator, through the ops route (never the database), with the certificate the
# qualification post presents (A1346), and scores a governed ESCALATE by rule 2. Both suites set
# their modes with a verified operator's token (A2209), so both need its five settings. The operator's values are the workflow's own (SYNTHETIC; A2186, OD-P-321); this script gives none and refuses a wrong one.
set -u
case "${SUITE:-}" in gw1-v1|gw1-v2) ;; *) echo "suite must be gw1-v1 or gw1-v2" >&2; exit 2 ;; esac

whole() {  # whole INPUT VALUE [zero]: a whole number of seconds with no leading zero
  case "$2" in ''|*[!0-9]*|0?*|?????*) echo "$1 must be a whole number of seconds of at most four digits"; exit 2 ;; esac
  [ "$2" != 0 ] || [ "${3:-}" = zero ] || { echo "$1 must be above 0"; exit 2; }
}

factors() {  # factors INPUT VALUE: names of login factors, with commas between them; modeinit reads the list itself
  case "$2" in ''|*[!A-Za-z0-9_.,-]*) echo "$1 must name the factors of a login"; exit 2 ;; esac
}

check() {
  [ -f deploy/compose/bench-modes.yml ] || { echo "::error::NOT RUN: this commit has no deploy/compose/bench-modes.yml, the set-up that gives a tenant its capability modes and keeps its handoffs in the operator console: nothing would be written or handed off"; exit 3; }
  whole operator_token_max_lifetime_seconds "${NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS:-}"
  whole operator_token_skew_seconds "${NOEMA_OPS_OPERATOR_SKEW_SECONDS:-}" zero
  whole operator_stepup_max_age_seconds "${NOEMA_OPS_OPERATOR_STEPUP_MAX_AGE_SECONDS:-}"
  factors operator_stepup_allowed_amr "${NOEMA_OPS_OPERATOR_STEPUP_ALLOWED_AMR:-}"
  factors operator_stepup_possession_amr "${NOEMA_OPS_OPERATOR_STEPUP_POSSESSION_AMR:-}"
  if [ "$SUITE" = gw1-v1 ]; then
    [ -z "${OPERATOR_TIMEOUT_S:-}" ] || { echo "the operator's timeout is read only with the suite gw1-v2"; exit 2; }
    return
  fi
  whole operator_timeout_seconds "${OPERATOR_TIMEOUT_S:-}"
}

case "${1:-}" in
  check) check ;;
  runner)
    [ "$SUITE" = gw1-v1 ] || echo "--open-handoffs --ops-url https://ops:8443 --ops-ca /tls/operator-ca.crt --operator-cert /tls/operator-client.crt --operator-key /tls/operator-client.key" \
      "--operator-token-program /bench-out/idp/operator-token --operator-timeout-s ${OPERATOR_TIMEOUT_S:?}"
    ;;
  scorer)
    case "${2:-}" in run|run-b) ;; *) echo "scorer needs the leg's run directory" >&2; exit 2 ;; esac
    [ "$SUITE" = gw1-v1 ] || echo "--escalate-rule 2 --reconstructions /bench-out/$2/reconstructions.json --correlations /bench-out/$2/correlations.json"
    ;;
  *) echo "usage: gw1_suite.sh check|runner|scorer" >&2; exit 2 ;;
esac
