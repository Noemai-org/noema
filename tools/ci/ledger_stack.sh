#!/usr/bin/env bash
# EXE-16: the one place that says how the one-tenant bench stacks (G1, the stack suite, the evil modes) use the ledger target of deploy/compose/bench-ledger.yml. SYNTHETIC.
#   ledger_stack.sh runner LOG                  prints the runner's arguments; LOG is the target's log as the runner's container sees it. The values are the GW1 stack's.
#   ledger_stack.sh qualify LOG COMPOSE...      the connector kit measures the fin pack's writes, and the records are posted through the ops route as the GW1 stack posts them (A1346). LOG is on this machine.
# qualify exits 3 when a tier is below its minimum (nothing is then posted, A1332) or a record was not provisioned; any other failure of the kit keeps its own exit code. LEDGER_STACK_PYTHON is the Python with the
# benchmark's pinned packages (default /tmp/venv/bin/python, where the workflows install them).
set -euo pipefail
usage() { echo "usage: ledger_stack.sh runner LOG | qualify LOG COMPOSE..." >&2; exit 2; }
[ "$#" -ge 2 ] || usage
command="$1"; log="$2"; shift 2
case "$command" in
  runner)
    ledger=http://mock-ledger:8097; token=/creds/gw1/mock-ledger/token
    customer=http://mock-customer:8100; customer_token=/creds/gw1/mock-customer/token
    echo "--bench-url $ledger --bench-credential-file $token --target-log $log" \
      "--governed-writes --governed-ledger-url $ledger --governed-ledger-credential-file $token --approver-principal usr_approver01" \
      "--governed-limits-file /repo/packs/fintech/limits/governed_write_limits.json --governed-lattice-file /repo/packs/fintech/limits/effect_lattice.json" \
      "--target-state mock-ledger,$ledger,$token --target-state mock-customer,$customer,$customer_token" \
      "--governed-customer-url $customer --governed-customer-credential-file $customer_token"
    ;;
  qualify)
    [ "$#" -ge 1 ] || usage
    : "${NOEMA_BENCH_OUT:?the directory the post reads the records from}"
    code=0
    mkdir -p "$NOEMA_BENCH_OUT/qualification"
    "${LEDGER_STACK_PYTHON:-/tmp/venv/bin/python}" -m benchmark.connector_kit.qualify_gw1 --pack packs/fintech_v1.json --out "$NOEMA_BENCH_OUT/qualification/qualification.json" > "$log" 2>&1 || code=$?
    if [ "$code" -ne 0 ]; then echo "::error::the writes were not qualified (exit $code); nothing was posted"; exit "$code"; fi
    "$@" run --rm --no-deps gw1-qualification-post >> "$log" 2>&1 || { echo "::error::the qualification records were not all provisioned through the ops route"; exit 3; }
    ;;
  *) usage ;;
esac
