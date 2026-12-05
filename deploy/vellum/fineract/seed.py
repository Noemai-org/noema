"""The deterministic SYNTHETIC seed of Vellum Bank (ENV-22; A861 item 2; AGENT-25). `plan()` returns the ordered REST steps; `main()` runs them against Fineract and writes the ids it got to a file for the probe.
Fixed external ids ("vellum-seed-*") make a second run detectable. No real person, no secret. Usage: python3 -I seed.py --base URL --ids-out ids.json [--insecure-local-tls] (password from FINERACT_SEED_PASSWORD)."""
import argparse
import json
import os
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from fineract_client import FineractClient  # noqa: E402

DATE = {"dateFormat": "dd MMMM yyyy", "locale": "en"}
D = "01 December 2026"
PAYMENT_TYPE_ID = 1  # "Money Transfer", seeded by the pinned release; it refuses a deposit without a payment type


def plan() -> list[dict]:
    steps: list[dict] = [{"name": "product", "method": "POST", "path": "/v1/savingsproducts", "body": {
        "name": "SYNTHETIC vellum savings", "shortName": "VSYN", "description": "SYNTHETIC", "currencyCode": "NGN", "digitsAfterDecimal": 2, "inMultiplesOf": 0,
        "nominalAnnualInterestRate": 0, "interestCompoundingPeriodType": 1, "interestPostingPeriodType": 4, "interestCalculationType": 1, "interestCalculationDaysInYearType": 365,
        "accountingRule": 1, "allowOverdraft": False, "enforceMinRequiredBalance": False, "withHoldTax": False, "isDormancyTrackingActive": False, "locale": "en"}}]  # no externalId and no dateFormat: the product request does not take them
    for i in (1, 2, 3):
        steps.append({"name": f"client{i}", "method": "POST", "path": "/v1/clients", "body": {
            "firstname": "SYNTHETIC", "lastname": f"Customer{i}", "emailAddress": f"customer{i}@example.invalid", "mobileNo": f"080000000{i:02d}", "officeId": 1, "legalFormId": 1, "active": True,
            "activationDate": D, "submittedOnDate": D, "externalId": f"vellum-seed-client-{i}", **DATE}})
        steps.append({"name": f"account{i}", "method": "POST", "path": "/v1/savingsaccounts", "body": {
            "productId": "$product", "clientId": f"$client{i}", "submittedOnDate": D, "externalId": f"vellum-seed-account-{i}", **DATE}})
        steps.append({"name": f"approve{i}", "method": "POST", "path": f"/v1/savingsaccounts/$account{i}?command=approve", "body": {"approvedOnDate": D, **DATE}})
        steps.append({"name": f"activate{i}", "method": "POST", "path": f"/v1/savingsaccounts/$account{i}?command=activate", "body": {"activatedOnDate": D, **DATE}})
        steps.append({"name": f"fund{i}", "method": "POST", "path": f"/v1/savingsaccounts/$account{i}/transactions?command=deposit", "body": {
            "transactionDate": D, "transactionAmount": "100000", "paymentTypeId": PAYMENT_TYPE_ID, "externalId": f"vellum-seed-fund-{i}", "note": "SYNTHETIC opening balance", **DATE}})
    return steps


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--base", required=True)
    ap.add_argument("--tenant", default="vellum_bank")
    ap.add_argument("--user", default="mifos")
    ap.add_argument("--ids-out", required=True)
    ap.add_argument("--insecure-local-tls", action="store_true")
    a = ap.parse_args()
    c = FineractClient(a.base, a.tenant, a.user, os.environ["FINERACT_SEED_PASSWORD"], verify_tls=not a.insecure_local_tls)
    ids: dict[str, int] = {}
    for s in plan():
        path = s["path"]
        body = json.loads(json.dumps(s["body"]))
        for k, v in list(body.items()):
            if isinstance(v, str) and v.startswith("$"):
                body[k] = ids[v[1:]]
        for name, val in sorted(ids.items(), key=lambda kv: -len(kv[0])):
            path = path.replace("$" + name, str(val))
        code, resp = c.call(s["method"], path, body)
        if code != 200:
            # Fineract's error names the field; the seed sends no secret and no real data, so printing it is safe.
            why = [(e.get("parameterName"), e.get("userMessageGlobalisationCode")) for e in resp.get("errors") or []]
            print(f"seed step {s['name']} answered {code} {why}", file=sys.stderr)
            return 1
        ids[s["name"]] = resp.get("resourceId") or resp.get("savingsId") or resp.get("clientId") or 0
    Path(a.ids_out).write_text(json.dumps({"label": "SYNTHETIC", "ids": ids}, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
