#!/bin/sh
# SEC-24 (A2146, A2132): run the real-provider test and drill against a NON-PRODUCTION AWS KMS test account the Founder provides.
#
# It refuses to run, and says NOT RUN, unless every input below is set. It never skips and never reports a pass it did not observe. Nothing here is a secret: the credentials are mounted FILES that the
# platform's workload identity or a short-lived session writes and refreshes (A2132); this script and the settings name their paths only.
#
#   NOEMA_KMS_SETTINGS              path of the settings document (awskms.LoadSettings), labelled NONPRODUCTION-TEST, whose identities map to mounted credential files
#   NOEMA_KMS_ROTATION_POLICY       path of the rotation policy document (awskms.LoadRotationPolicy)
#   NOEMA_KMS_DRILL_IDENTITY        the power the drill's keys belong to, one of the settings' identities
#   NOEMA_KMS_FIRST_VERSION         the first key version of the run; use a new one each run (an alias outlives a key scheduled for deletion)
#   NOEMA_KMS_SAMPLES               how many signing calls to time
#   NOEMA_KMS_LARGE_OBJECT_BYTES    the size of the large synthetic object signed in the digest form
#   NOEMA_KMS_EVIDENCE              path the evidence record is written to (counts, noema key IDs and times only)
#
# Run from the repository root: services/core/platform/signer/awskms/run_realprovider.sh
set -u
missing=""
for v in NOEMA_KMS_SETTINGS NOEMA_KMS_ROTATION_POLICY NOEMA_KMS_DRILL_IDENTITY NOEMA_KMS_FIRST_VERSION NOEMA_KMS_SAMPLES NOEMA_KMS_LARGE_OBJECT_BYTES NOEMA_KMS_EVIDENCE; do
	eval "val=\${$v:-}"
	[ -n "$val" ] || missing="$missing $v"
done
if [ -n "$missing" ]; then
	echo "NOT RUN: the account settings are not provided (missing:$missing). The real-provider test and drill were not run." >&2
	exit 2
fi
cd "$(dirname "$0")/../../.." || exit 2
exec go test -tags realprovider -count=1 -timeout 30m -run '^TestRealProviderDrill$' -v ./platform/signer/awskms
