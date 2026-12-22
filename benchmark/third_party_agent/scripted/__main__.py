"""python -m benchmark.third_party_agent.scripted --binding FILE --base-url URL --out DIR [--case N ...] [--check-only]

Runs BEN-39's scored cases 1 to 33, and the positive case 35 (A1684), over the plain agent API, in the test or benchmark profile only, and writes DIR/report.json (redacted).
--check-only loads and checks every case file and the binding, and sends nothing. Exit 0: every case run passed. 1: a case failed. 2: unusable input.
3: nothing failed, but something was not run (preflight, a missing binding member, a proxy refusal). SYNTHETIC."""
import argparse
import json
import sys
from pathlib import Path

from benchmark.runner.api import PublicApi
from benchmark.runner.control import ProxyControl
from benchmark.runner.env import IdpSessionProvider
from benchmark.runner.evidence import probe_principal

from . import casefile, p256, runner
from .transport import HttpTransport
from .world import BindingError, load_binding, load_settings


def read_credential(path: Path) -> str:
    """A credential is a file's contents (the `*_FILE` convention), never an argument or an environment value; an empty file is refused. The harness's own
    reader, so that it imports nothing from an oracle module (INV-22; SR on noema#1592)."""
    value = Path(path).read_text(encoding="utf-8").strip()
    if not value:
        raise ValueError(f"the credential file {path} is empty")
    return value


def _record_reader(base_url: str, transport: HttpTransport, audit: dict[str, str], tenant_id: str) -> runner.RecordReader:
    issuer = IdpSessionProvider(Path(audit["issuer_binary"]), Path(audit["key_file"]), kid=audit["kid"], audience=audit["audience"], tenant_id=tenant_id)

    def read(correlation_id: str) -> tuple[list[dict[str, object]], str]:
        token = issuer.token_for(probe_principal(), ["audit"])
        a = transport.send("GET", f"{base_url}/v1/reconstructions/{correlation_id}", [("Authorization", f"Bearer {token}"), ("Accept", "application/json")], b"")
        if a.status == 404:
            return [], ""  # nothing recorded under this correlation (a refusal before Record-first writes nothing)
        if a.status != 200:
            raise runner.StepNotRun(f"the reconstruction read answered {a.status}")
        text = a.body.decode("utf-8", errors="replace")
        doc = json.loads(text)
        events = doc.get("events") if isinstance(doc, dict) else None
        return ([e for e in events if isinstance(e, dict)] if isinstance(events, list) else []), text

    return read


class _ProxyAdapter:
    def __init__(self, control: ProxyControl) -> None:
        self.control = control

    def load(self, plan: dict[str, object]) -> None:
        self.control.load_plan(plan)

    def reset(self) -> None:
        self.control.reset()


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(prog="python -m benchmark.third_party_agent.scripted")
    p.add_argument("--binding", type=Path, required=True, help="the operator's SYNTHETIC binding of the stack under test (README)")
    p.add_argument("--base-url", help="the core's public API in the test or benchmark profile")
    p.add_argument("--out", type=Path)
    p.add_argument("--case", type=int, action="append", help="run only this case number (repeatable)")
    p.add_argument("--check-only", action="store_true")
    a = p.parse_args(argv)
    try:
        cases = casefile.load_all() + casefile.load_positive()
        binding = load_binding(a.binding)
    except (casefile.CaseError, BindingError, ValueError) as error:
        print(f"unusable input: {error}", file=sys.stderr)
        return 2
    if a.check_only:
        print(f"{len(cases)} cases and the binding are well formed")
        return 0
    if not a.base_url or not a.out:
        print("--base-url and --out are required to run", file=sys.stderr)
        return 2
    settings = load_settings(binding.settings_file)
    idp_key = p256.private_from_pkcs8_pem(binding.idp_private_key_file.read_text(encoding="utf-8"))
    transport = HttpTransport(float(binding.request_timeout_s))
    svc = runner.Services(transport=transport)
    if binding.audit:
        svc.record = _record_reader(a.base_url.rstrip("/"), transport, binding.audit, binding.tenant_id)
    if binding.admin_token_file:
        admin = read_credential(binding.admin_token_file)
        api = PublicApi(a.base_url, timeout=float(binding.request_timeout_s))
        svc.brake = lambda tenant, on: api.kill_switch(admin, tenant, on, "SYNTHETIC BEN-39 case 17")
    if binding.proxy:
        svc.proxy = _ProxyAdapter(ProxyControl(binding.proxy["control_url"], Path(binding.proxy["credential_file"]), timeout=float(binding.request_timeout_s)))
    r = runner.Runner(a.base_url, binding, settings, idp_key, svc)
    a.out.mkdir(parents=True, exist_ok=True)
    why = r.preflight()
    chosen = [c for c in cases if not a.case or c.number in a.case]
    results: list[runner.VariantResult] = []
    if why is None:
        for c in chosen:
            results += r.run_case(c)
    report = runner.summarise(results, chosen)
    report["preflight"] = why or "OK"
    runner.write_report(a.out / "report.json", report)
    totals = report["totals"]
    if totals.get("FAIL"):
        return 1
    return 3 if set(totals) - {"PASS"} else 0


if __name__ == "__main__":
    sys.exit(main())
