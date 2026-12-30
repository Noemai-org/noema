"""SYNTHETIC test values of the ops operator settings (REC-07; AGENT-16, OD-P-321, A2186). They are the netcheck's own, chosen so that Compose can resolve the corrections overlay offline; none is an
approved value, and no deployment reads them. They sit in a test file because no other file gives an operator a value (tools/ci/test_gw1_suite.py). corrections.TEST_ENV adds them to its own."""
OPERATOR = {"NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS": "71", "NOEMA_OPS_OPERATOR_SKEW_SECONDS": "7", "NOEMA_OPS_OPERATOR_STEPUP_MAX_AGE_SECONDS": "72",
            "NOEMA_OPS_OPERATOR_STEPUP_ALLOWED_AMR": "x-factor", "NOEMA_OPS_OPERATOR_STEPUP_POSSESSION_AMR": "x-factor"}
