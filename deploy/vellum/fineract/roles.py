"""The adapter's two least-privilege Fineract roles and users (ENV-22; A874 as corrected by A878; INV-38). The write role holds exactly four permissions: undo, hold, deposit, client update. Releasing a
hold is prohibited and is in no role. Passwords are made here, written to files only, never printed. SYNTHETIC. Usage: python3 -I roles.py --base URL --secrets-dir DIR [--insecure-local-tls] (admin password
from FINERACT_SEED_PASSWORD)."""
import argparse
import os
import secrets
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from fineract_client import FineractClient  # noqa: E402

WRITE_PERMISSIONS = ["UNDOTRANSACTION_SAVINGSACCOUNT", "HOLDAMOUNT_SAVINGSACCOUNT", "DEPOSIT_SAVINGSACCOUNT", "UPDATE_CLIENT"]
READ_PERMISSIONS = ["READ_SAVINGSACCOUNT", "READ_CLIENT"]
ROLES = (("vellum-adapter-write", "adapter-write", WRITE_PERMISSIONS), ("vellum-adapter-read", "adapter-read", READ_PERMISSIONS))


def new_password() -> str:
    """12 to 50 characters, upper, lower, digit and symbol, no space and no character twice in a row (the policy of the pinned source). No character is used twice at all."""
    rng = secrets.SystemRandom()
    classes = ("abcdefghijkmnpqrstuvwxyz", "ABCDEFGHJKLMNPQRSTUVWXYZ", "23456789", "-+=.:@%")
    chosen = [rng.choice(c) for c in classes]
    pool = [ch for c in classes for ch in c if ch not in chosen]
    chosen += rng.sample(pool, 20)
    rng.shuffle(chosen)
    return "".join(chosen)


def create(admin: FineractClient, out: Path) -> list[str]:
    """Makes both roles and users; returns what failed, by step and HTTP status (never a body, which can echo a request)."""
    out.mkdir(parents=True, exist_ok=True)
    failures: list[str] = []
    for role, user, permissions in ROLES:
        status, made = admin.call("POST", "/v1/roles", {"name": role, "description": "SYNTHETIC " + role})
        if status != 200:
            failures.append(f"{role}: role answered {status}")
            continue
        role_id = made.get("resourceId")
        status, _ = admin.call("PUT", f"/v1/roles/{role_id}/permissions", {"permissions": {p: True for p in permissions}})
        if status != 200:
            failures.append(f"{role}: permissions answered {status}")
            continue
        status, got = admin.call("GET", f"/v1/roles/{role_id}/permissions")
        held = sorted(u["code"] for u in got.get("permissionUsageData") or [] if u.get("selected")) if status == 200 else []
        if held != sorted(permissions):
            failures.append(f"{role}: holds {held}, not {sorted(permissions)} (read answered {status})")
            continue
        print(f"{role} holds exactly: {', '.join(held)}")
        password = new_password()
        status, _ = admin.call("POST", "/v1/users", {"username": user, "firstname": "SYNTHETIC", "lastname": "Adapter", "officeId": 1, "roles": [role_id], "sendPasswordToEmail": False,
                                                     "password": password, "repeatPassword": password})
        if status != 200:
            failures.append(f"{role}: user answered {status}")
            continue
        fd = os.open(out / f"{user}.password", os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            fh.write(password)
    return failures


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--base", required=True)
    ap.add_argument("--tenant", default="vellum_bank")
    ap.add_argument("--user", default="mifos")
    ap.add_argument("--secrets-dir", required=True)
    ap.add_argument("--insecure-local-tls", action="store_true")
    a = ap.parse_args()
    admin = FineractClient(a.base, a.tenant, a.user, os.environ["FINERACT_SEED_PASSWORD"], verify_tls=not a.insecure_local_tls)
    failures = create(admin, Path(a.secrets_dir))
    for f in failures:
        print(f, file=sys.stderr)
    return 1 if failures else 0


if __name__ == "__main__":
    raise SystemExit(main())
