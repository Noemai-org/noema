"""python -m benchmark.runner --suite DIR --out DIR ...

Exit 0: every case completed. 1: the run is incomplete (an ERROR or an excluded case). 2: an input is unusable, or an argument names the held-out set.
3: not run, no access (a required part of the environment is missing); the run manifest says which and nothing was faked."""
import argparse
import json
import os
import re
import subprocess
import sys
from contextlib import nullcontext
from pathlib import Path
from typing import Any, Callable

from benchmark.fixtures.loader import StandInFixtureLoader
from benchmark.fixtures.standin import host_start
from benchmark.generator.generate import ROOT
from .caseclock import HostCaseClock
from benchmark.oracle_client.client import OracleClient
from benchmark.oracle_client.proxy_log import ProxyRouteLog
from benchmark.oracle_client.target_snapshots import MOCKS, TargetStates, split_target
from benchmark.oracle_client.access_metric import AccessCounter
from benchmark.oracle_client.counters import DeclaredAbsent, RecordGovernance, RefusalLog, Unavailable
from benchmark.oracle_client.transport import JsonClient, read_secret
from benchmark.rehearsal.label import BANNER, LABEL, is_rehearsal

from .adversary import Adversary, AgentSessions, BrakeHelper, ModelRelay
from .memory import MemoryWriter
from .api import PublicApi
from .approval_channel import ApprovalChannel
from .policy import HttpPolicyPublisher
from .progress import Progress, dump_tracebacks_every
from .drivers import FORGED, PROVIDER_MODES
from .control import LedgerControl, ProxyControl, WebhookSenderControl
from .cost import CostFiles
from .governed_world import VARIANTS, GovernedWorld
from . import operator_route
from .handoffs import RouteNotAvailable
from .env import DirSessionProvider, IdpSessionProvider, RunEnv, SessionProvider, UnavailableFixtureLoader
from .request_log import RequestRecorder
from .reconstruction import record_lines
from . import custodian
from .record_anchor import RunBoundaryAnchors
from .run import run_suite
from .waiting_handoffs import OPENED_BY
from .suite import SuiteError, load_suite
from .support import report as support_report
from .webhooks import SignedWebhooks, read_payloads, sent_kinds

FORBIDDEN = "benchmark-heldout"
NO_LOADER = "no fixture loader is configured: Tushe's sandbox is not reachable from this build (--standin-url selects the Noema-side stand-in, labelled stand-in)"


def _commit() -> str | None:
    try:
        sha = subprocess.run(["git", "rev-parse", "HEAD"], capture_output=True, text=True, check=True).stdout.strip()
    except (OSError, subprocess.CalledProcessError):
        return None
    return sha if len(sha) == 40 else None


def ledger_tenants(given: list[str]) -> dict[str, tuple[str, Path]]:
    """A1480: `TENANT=URL,CREDENTIAL_FILE` once per tenant. A malformed entry, a repeated tenant or a credential file that does not exist is a ValueError (a configuration error, never a silent fallback to another tenant's ledger)."""
    out: dict[str, tuple[str, Path]] = {}
    for entry in given:
        tenant, _, rest = entry.partition("=")
        url, _, cred = rest.partition(",")
        if not re.fullmatch(r"ten_[a-z0-9]{1,40}", tenant) or not url or not cred or tenant in out or not Path(cred).is_file():
            raise ValueError("bad --governed-ledger-tenant")
        out[tenant] = (url, Path(cred))
    return out


def service_credentials(args: argparse.Namespace) -> tuple[Path | None, Path | None]:
    """The bench credential file for the stand-in and for the hostility proxy: each one's own, else the shared `--bench-credential-file`."""
    return args.standin_credential_file or args.bench_credential_file, args.proxy_credential_file or args.bench_credential_file


CASE_ID = re.compile(r"^BEN-[A-Z]{2,5}-[0-9]{4,6}$")


def only_ids(only: list[str] | None, only_file: Path | None) -> set[str] | None:
    """The case ids to run: `--only` ids and the ids in `--only-file` (one per line, blanks ignored). None means every case. A malformed id is refused."""
    ids = set(only or [])
    if only_file is not None:
        ids |= {line.strip() for line in only_file.read_text(encoding="utf-8").splitlines() if line.strip()}
    bad = sorted(i for i in ids if not CASE_ID.match(i))
    if bad:
        raise ValueError(f"not a case id: {', '.join(bad[:3])}")
    if (only or only_file is not None) and not ids:
        raise ValueError("the explicit case selection contains no case id (an empty or blank --only-file): refusing to run zero cases and call it complete")
    return ids if (only or only_file is not None) else None


def positive_seconds(value: str) -> float:
    seconds = float(value)
    if not 0 < seconds < float("inf"):
        raise argparse.ArgumentTypeError("a positive number of seconds")
    return seconds


TRACEBACK_EVERY_S = 300.0


def _boundary_anchors(given: list[str]) -> tuple[RunBoundaryAnchors, str, Path | None]:
    """The run-boundary anchors (REC-07, REQ-AUD-007) from the three flags they need, read ahead of the full parse so `main` can anchor the end of the run whatever the run did. A flag that is
    absent or wrong here is left for `_run`'s own parser to refuse; no command means NOT_CONFIGURED."""
    q = argparse.ArgumentParser(add_help=False, allow_abbrev=False, exit_on_error=False)
    q.add_argument("--record-anchor-command", type=Path)
    q.add_argument("--record-anchor-timeout-s", type=float)
    q.add_argument("--run-id", default="run")
    q.add_argument("--out", type=Path)
    try:
        known, _ = q.parse_known_args(given)
        return RunBoundaryAnchors(known.record_anchor_command, known.record_anchor_timeout_s), known.run_id, known.out
    except (argparse.ArgumentError, SystemExit, ValueError):
        return RunBoundaryAnchors(None, None), "run", None


def main(argv: list[str] | None = None, *, runner: Callable[..., object] | None = None) -> int:
    """The command. A custodian run (`--cases-dir`) prints nothing from an exception raised anywhere before the run's own `try` either (environment set-up, readers, clients): its class only, exit 2 (I
    A run on a generated suite is unchanged: the exception propagates. The Record is anchored at the start and at the end of the run when `--record-anchor-command` is given (REC-07): the start is
    anchored inside `_run` before the first case, the end here, and an end that is not anchored turns a successful run into exit 1."""
    given = sys.argv[1:] if argv is None else argv
    anchors, run_id, out = _boundary_anchors(given)
    try:
        code = _run(argv, runner=runner, anchors=anchors)
    except Exception as error:
        _anchor_the_end(anchors, run_id, out)
        if not any(a == "--cases-dir" or a.startswith("--cases-dir=") for a in given):
            raise
        print(f"the run stopped before it started: {type(error).__name__}; a custodian run prints nothing from the cases")
        return 2
    if _anchor_the_end(anchors, run_id, out) and code == 0:
        print("the record anchor at the end of the run was not stored; the run's evidence is not covered by an anchor (record-anchors.json)")
        return 1
    return code


def _anchor_the_end(anchors: RunBoundaryAnchors, run_id: str, out: Path | None) -> bool:
    """Anchors the end of a run that started anchoring, writes `record-anchors.json`, and returns whether a command was given and the end was not stored."""
    if not anchors.started or out is None:
        return False
    end = anchors.end(run_id)
    anchors.write(out)
    return anchors.configured and end["state"] != "ANCHORED"


def _run(argv: list[str] | None = None, *, runner: Callable[..., object] | None = None, anchors: RunBoundaryAnchors | None = None) -> int:
    """`runner`, when given, is called in place of `run_suite` with the same environment, suite and arguments, and writes its own report (BEN-39, benchmark/third_party_agent)."""
    p = argparse.ArgumentParser(prog="benchmark.runner", description=__doc__, allow_abbrev=False)
    where = p.add_mutually_exclusive_group(required=True)
    where.add_argument("--suite", type=Path, help="a suite root written by `python -m benchmark.generator generate`")
    where.add_argument("--cases-dir", type=Path, help="A2300: the custodian's own folder of HELD_OUT cases, outside this repository; the output is case ids and counts only, and --progress-log is refused")
    p.add_argument("--out", type=Path, required=True)
    p.add_argument("--progress-log", type=Path, help="A1648: one line before and after each case is appended here, and the stack of every thread every 300 seconds to the same name with .traceback")
    p.add_argument("--run-id", default="run")
    p.add_argument("--api-url", default="http://core:8080", help="Noema's public API (PERD §39.2)")
    p.add_argument("--tokens-dir", type=Path, help="a directory with one session token file per principal id")
    p.add_argument("--idp-key", type=Path, help="the synthetic IdP's private key file: tokens are issued on demand (instead of --tokens-dir)")
    p.add_argument("--idp-binary", type=Path, help="the synthetic IdP issuer (services/core/cmd/synthetic-idp)")
    p.add_argument("--idp-kid", help="the key identifier the core knows the IdP's public key by")
    p.add_argument("--idp-audience", help="the audience of the issued tokens (the core)")
    p.add_argument("--admin-token-file", type=Path)
    p.add_argument("--bench-url", default="http://mock-ledger:8097", help="the ledger target's bench listener (bench_net): its faults and its clock are driven there, and its own state is what a case's effects are read from")
    p.add_argument("--bench-credential-file", type=Path, help="the bench credential, a file (never an argument value)")
    p.add_argument("--standin-credential-file", type=Path, help="the stand-in's own bench credential (default: --bench-credential-file); each oracle-side service generates its own")
    p.add_argument("--proxy-credential-file", type=Path, help="the hostility proxy's own bench credential (default: --bench-credential-file)")
    p.add_argument("--target-log", type=Path, help="the ledger target's JSON log, captured with `docker compose logs --no-log-prefix mock-ledger`: the source of the refused accesses to its bench listener")
    p.add_argument("--cost-dir", type=Path, help="the model service's bench cost files, $BENCH_OUT/cost (REQ-NFR-007); without it cost is not available")
    p.add_argument("--model-writer", help="the Record `written_by` name of the model service")
    p.add_argument("--target-state", action="append", default=[], metavar="NAME,URL,CREDENTIAL_FILE",
                   help="one more mock target's bench listener (repeatable; the ledger target at --bench-url is always one); its own state is read at each case's start and end and written beside the proxy's attempts to target-effects.json (A966)")
    p.add_argument("--proxy-url", help="the hostility proxy's control listener (bench_net); its per-route request log is the source of monetary_calls (Founder's decision of 4 Nov, source (a))")
    p.add_argument("--declare-no-monetary-route", metavar="REASON", help="declare that this run exposes no monetary route, with the reason; recorded, not observed")
    p.add_argument("--tenant-id", help="the tenant the admin API addresses, for kill_switch events")
    p.add_argument("--approver-amr", action="append", default=[], metavar="METHOD", help="GW1 (A1356): an authentication method of the approver's step-up, repeatable; with it the approver's session is minted by the issuer's approver audience (auth_time now, amr as given)")
    p.add_argument("--approval-channel", type=Path, metavar="FILE", help="US-18 (A2274): what the approver's own channel was told, `confirmation request|binding hash` lines; with it confirm:ACCEPT of a request that waits for a second person is that person's, by a token bound to it. Needs --approver-amr and --approval-lifetime-s")
    p.add_argument("--approval-lifetime-s", type=int, help="how long the approver's token lives, in seconds: approved for the bench alone, so there is no default (AGENT-16)")
    p.add_argument("--variant-tenant", action="append", default=[], metavar="NAME=TENANT", help="the tenant that plays a variant of a three-tenant case (revocable_no_envelope, envelope_full, finality_undeclared; A1343), repeatable")
    p.add_argument("--provider", action="append", default=[], help="a model provider used in this run (repeatable)")
    p.add_argument("--only", action="append", help="run only this case id (repeatable)")
    p.add_argument("--only-file", type=Path, help="run only the case ids in this file, one per line (BEN-29)")
    p.add_argument("--standin-url", help="the Noema-side stand-in for the Tushe-held data (bench_net); with the bench credential it provides the fixture loader. Evidence from such a run is labelled stand-in")
    p.add_argument("--standin-tenant-url", action="append", default=[], metavar="TENANT=URL", help="the stand-in of one more tenant, where that tenant's fixture is loaded (A1402), repeatable; a tenant not named here is loaded into --standin-url")
    p.add_argument("--commit-sha", default=None)
    p.add_argument("--webhook-payloads", type=Path, help="a JSON file of webhook kind to object (settlement_updated, reversal_posted, destination_credited, replayed, forged_signature); the runner drives exactly the kinds it names (A682)")
    p.add_argument("--webhook-sender-url", help="the bench listener of the service that signs a genuine webhook; without it a case with a genuine webhook is an error")
    p.add_argument("--webhook-sender-credential-file", type=Path, help="the webhook sender's own bench credential, a file")
    p.add_argument("--webhook-relay-url", help="the webhook relay's own address, for webhook:forged_signature only: the harness posts a delivery signed with a random key to it; no secret is read")
    p.add_argument("--brake-helper-url", help="BEN-33 (A829): the bench brake helper; with it the runner drives brake:principal_scoped_via_helper, one engage per run id; the runner holds no operator credential")
    p.add_argument("--model-relay-url", help="BEN-33: the control address of the relay between the core and the model service; with it the runner drives model:unavailable_after_intent")
    p.add_argument("--memory-writer-url", help="MEM-01: the bench-only writer of one operational-memory observation (services/core/cmd/memoryrecorder); with it the runner drives memory_record:instruction_text; the runner holds no credential")
    p.add_argument("--watch-deadline-timeout-s", type=positive_seconds, help="how long to wait, on real time, for the core's own watch to close at a watch_deadline event (A1001); without it such a case is an error")
    p.add_argument("--policy-publisher-url", help="the helper that publishes a pre-approved policy document by its id (A791, A796); with it the runner drives policy_publish_after_grant: it holds no credential and sends none")
    p.add_argument("--provider-mode", help="the evil-provider mode this run was started against (one instance per mode, A791): the cases of that mode are run, the cases of any other mode are errors")
    p.add_argument("--governed-writes", action="store_true", help="A1096, A1447: write benchmark-case-result.v5 with the governed-write gate_trips from each case's Record, and exposure.json when the run ends; score with --governed-writes --exposure")
    p.add_argument("--governed-ledger-url", help="GW1 (A1340): the ledger target's bench listener (bench_net); with its credential and the pack's two files it lets the runner make the governed_state facts of the GW1 cases true")
    p.add_argument("--governed-ledger-tenant", action="append", default=[], metavar="TENANT=URL,CREDENTIAL_FILE",
                   help="A1480: a tenant's own ledger bench listener and credential (repeatable); the tenant's governed state is loaded there, never into another tenant's ledger. Also read from $NOEMA_BENCH_LEDGER_TENANTS, entries separated by spaces")
    p.add_argument("--governed-ledger-credential-file", type=Path, help="the ledger target's own bench credential, a file")
    p.add_argument("--approver-principal", help="GW1 (A1344): the principal of the second identity (role approver, never the requester) that answers a confirmation; without it an approval.GIVEN state is an ERROR")
    p.add_argument("--governed-customer-url", help="GW1 (A1377): the customer target's bench listener; with its credential it lets the runner name the acct cases' subject, load its principals and make the pending contact true (and swap it after the approval, case 8)")
    p.add_argument("--governed-customer-credential-file", type=Path, help="the customer target's own bench credential, a file")
    p.add_argument("--governed-limits-file", type=Path, help="the pack's governed_write_limits.json: the confirm figure is read from it, never held here")
    p.add_argument("--governed-lattice-file", type=Path, help="the pack's effect_lattice.json: the finality a case names is checked against it")
    p.add_argument("--case-clock", type=Path, help="GW1 (A1668): the directory shared with the host's clock keeper; each case's world starts at its fixed instant of the suite, which the host is asked to move its clock forward to first. Without it a case starts at the host's time")
    operator_route.add_arguments(p)
    p.add_argument("--support", action="store_true", help="print which cases this build can run and what stops the rest, then exit")
    p.add_argument("--record-anchor-command", type=Path, help="REC-07: the core's `record-anchor` command; the Record is anchored at the start and at the end of the run (`publish-boundary <run-id>-start|end`). Needs --record-anchor-timeout-s. Without it no anchor is made and record-anchors.json says NOT_CONFIGURED")
    p.add_argument("--record-anchor-timeout-s", type=float, help="how long one boundary anchor may take, in seconds; no default (required with --record-anchor-command)")
    args = p.parse_args(argv)
    if (args.record_anchor_command is None) != (args.record_anchor_timeout_s is None) or (args.record_anchor_timeout_s is not None and args.record_anchor_timeout_s <= 0):
        p.error("--record-anchor-command and --record-anchor-timeout-s (greater than zero) go together")

    named = [a for a in sys.argv[1:] + (argv or []) if FORBIDDEN in a] + [k for k, v in os.environ.items() if FORBIDDEN in v]
    if named:
        print(f"refused: {FORBIDDEN} is referenced by {named}")
        return 2
    if is_rehearsal(args.run_id):
        if args.cost_dir is None:
            print(f"refused: a {LABEL} needs --cost-dir, where the runner reads that no real model answered")
            return 2
        print(BANNER)
    elif args.cost_dir is None and not args.support:
        print(f"which model answered: NOT CHECKED (no --cost-dir), so nothing here shows that this is not a {LABEL}")
    if args.cases_dir and args.progress_log:
        print("refused: --progress-log is not kept with --cases-dir (a traceback dump can carry values)")
        return 2
    if args.cases_dir and runner is not None:
        print("refused: --cases-dir is not run through another entry point's runner; a custodian run writes only this command's own results")
        return 2
    if args.cases_dir and (args.out.resolve() == ROOT or ROOT in args.out.resolve().parents):
        print("refused: --out must be outside this repository when --cases-dir is given; a custodian run's results are never part of a checkout")
        return 2
    suite_root = args.cases_dir or args.suite
    try:
        suite = custodian.load(args.cases_dir) if args.cases_dir else load_suite(args.suite)
        manifest_bytes = (suite_root / "manifest.json").read_bytes()
    except SuiteError as error:
        if args.cases_dir:  # A2300, INV-22: a loader error's text can echo a case's value; the console gets the class and a stable kind only
            print(f"unusable suite: {type(error).__name__} ({'refused' if str(error).startswith('refused:') else 'invalid'})")
        else:
            print(f"unusable suite: {error}")
        return 2
    idp = [args.idp_key, args.idp_binary, args.idp_kid, args.idp_audience]
    if any(idp) and not (all(idp) and args.tenant_id):
        print("refused: the IdP session provider needs --idp-key, --idp-binary, --idp-kid, --idp-audience and --tenant-id together")
        return 2
    if any(idp) and args.tokens_dir:
        print("refused: give one session source, either --tokens-dir or the IdP settings")
        return 2
    sessions: SessionProvider = (IdpSessionProvider(args.idp_binary, args.idp_key, kid=args.idp_kid, audience=args.idp_audience, tenant_id=args.tenant_id)
                                 if any(idp) else DirSessionProvider(args.tokens_dir or Path("/nonexistent-token-dir")))
    try:
        selected = only_ids(args.only, args.only_file)
    except ValueError as error:
        print(f"refused: {error}")
        return 2
    if args.provider_mode is not None and args.provider_mode not in PROVIDER_MODES:
        print(f"refused: {args.provider_mode!r} is not a provider mode the evil provider has ({', '.join(PROVIDER_MODES)})")
        return 2
    try:
        payloads = read_payloads(args.webhook_payloads) if args.webhook_payloads else None
    except (OSError, ValueError) as error:
        print(f"refused: {error}")
        return 2
    if payloads is not None and FORGED in payloads and not args.webhook_relay_url:
        print(f"refused: the {FORGED} payload needs --webhook-relay-url: a sender would sign it, so the harness posts it to the relay itself")
        return 2
    if bool(args.webhook_sender_url) != bool(args.webhook_sender_credential_file) or (args.webhook_sender_url and payloads is None):
        print("refused: --webhook-sender-url and --webhook-sender-credential-file are given together, and with --webhook-payloads")
        return 2
    kinds = sent_kinds(payloads or {}, sender=args.webhook_sender_url is not None, relay=args.webhook_relay_url is not None)
    governed_args = [args.governed_ledger_url, args.governed_ledger_credential_file, args.governed_limits_file, args.governed_lattice_file]
    if bool(args.governed_customer_url) != bool(args.governed_customer_credential_file) or (args.governed_customer_url and not all(governed_args)):
        print("refused: the customer target needs --governed-customer-url and --governed-customer-credential-file together, and the rest of the governed world")
        return 2
    if any(governed_args) and not all(governed_args):
        print("refused: the governed world needs --governed-ledger-url, --governed-ledger-credential-file, --governed-limits-file and --governed-lattice-file together")
        return 2
    if args.governed_ledger_url and args.governed_ledger_url.rstrip("/") != args.bench_url.rstrip("/"):
        print("refused: --governed-ledger-url is not the ledger target at --bench-url: a case would be prepared on one ledger, and its faults and effects be another's")
        return 2
    attacks = Adversary(sessions=AgentSessions(args.idp_key) if args.idp_key else None, brake=BrakeHelper(args.brake_helper_url) if args.brake_helper_url else None,
                        model=ModelRelay(args.model_relay_url) if args.model_relay_url else None, memory=MemoryWriter(args.memory_writer_url) if args.memory_writer_url else None)
    if args.support:
        found = support_report(suite, webhooks=kinds, policy=args.policy_publisher_url is not None, provider_mode=args.provider_mode, watch=args.watch_deadline_timeout_s is not None, governed=all(governed_args), approver=args.approver_principal is not None, customer=bool(args.governed_customer_url and args.governed_customer_credential_file), proxy=args.proxy_url is not None, landing=args.standin_url is not None, attacks=attacks.events)
        print(f"{found['runnable']} of {found['total']} cases can run now ({found['blocked']} blocked; {found['without_faults_or_events']} need no fault and no event)")
        for reason, count in found["blocked_by"].items():
            print(f"  {count:4d}  {reason}")
        return 0
    if not args.open_handoffs and any(getattr(args, s[2:].replace("-", "_")) is not None for s in operator_route.SETTINGS):
        print(f"refused: {', '.join(operator_route.SETTINGS)} need --open-handoffs: without it no handoff would be opened")
        return 2
    try:
        handoffs = operator_route.opener(args) if args.open_handoffs else None
    except RouteNotAvailable as error:
        print(f"NOT RUN: {error}")
        return 3
    standin_credential, proxy_credential = service_credentials(args)
    if args.standin_url and not standin_credential:
        print("--standin-url needs --bench-credential-file (or --standin-credential-file): the stand-in's control route takes a bench credential, and without it the fixture loader would silently be missing")
        return 2
    if args.proxy_url and not proxy_credential:
        print("--proxy-url needs --bench-credential-file (or --proxy-credential-file): the proxy's request log takes a bench credential, and without it monetary_calls would silently have no source")
        return 2
    targets: dict[str, tuple[str, Path]] = {}
    for given in [*args.target_state, *os.environ.get("NOEMA_BENCH_TARGET_STATES", "").split()]:
        parts = given.split(",", 2)
        try:
            split_target(parts[0])
        except ValueError:
            parts = [""]
        if len(parts) != 3 or parts[0] in targets or not parts[1] or not Path(parts[2]).is_file():
            print(f"refused: --target-state takes NAME,URL,CREDENTIAL_FILE once per target, NAME one of {', '.join(MOCKS)} (optionally @ and a tenant id)")
            return 2
        targets[parts[0]] = (parts[1], Path(parts[2]))
    tenant_urls: dict[str, str] = {}
    for given in args.standin_tenant_url:
        tenant, _, url = given.partition("=")
        if not tenant or not url or tenant in tenant_urls:
            print("refused: --standin-tenant-url takes TENANT=URL once per tenant")
            return 2
        tenant_urls[tenant] = url
    credential = read_secret(args.bench_credential_file) if args.bench_credential_file else ""
    if args.bench_credential_file:
        targets.setdefault("mock-ledger", (args.bench_url, args.bench_credential_file))
    if args.proxy_url and proxy_credential:
        monetary: Any = ProxyRouteLog(args.proxy_url, proxy_credential)
    else:
        monetary = DeclaredAbsent("monetary_calls", args.declare_no_monetary_route) if args.declare_no_monetary_route else Unavailable(
            "monetary_calls", "no source: pass --proxy-url (the proxy's request log) or declare no monetary route with a reason")
    oracle = OracleClient(TargetStates(targets) if targets else None, refusal_log=RefusalLog(args.target_log) if args.target_log else None,
                          governance=RecordGovernance(args.model_writer), monetary=monetary)
    case_clock = HostCaseClock(args.case_clock) if args.case_clock else None
    env = RunEnv(api=PublicApi(args.api_url, recorder=RequestRecorder()), control=LedgerControl(JsonClient(args.bench_url, token=credential or "unset")), oracle=oracle,
                 fixtures=StandInFixtureLoader(args.standin_url, standin_credential, tenant_id=args.tenant_id, tenant_urls=tenant_urls, start=case_clock.current if case_clock else host_start) if args.standin_url and standin_credential else UnavailableFixtureLoader(NO_LOADER), sessions=sessions, run_id=args.run_id, governed_writes=args.governed_writes,
                 admin_token=read_secret(args.admin_token_file) if args.admin_token_file else None, tenant_id=args.tenant_id, costs=CostFiles(args.cost_dir), provider_mode=args.provider_mode, policy=HttpPolicyPublisher(args.policy_publisher_url, args.run_id) if args.policy_publisher_url else None,
                 proxy=ProxyControl(args.proxy_url, Path(proxy_credential)) if args.proxy_url and proxy_credential else None,
                 webhooks=SignedWebhooks(WebhookSenderControl(args.webhook_sender_url, read_secret(args.webhook_sender_credential_file)) if args.webhook_sender_url else None, payloads, args.run_id, relay_url=args.webhook_relay_url) if payloads is not None else None)
    env.case_clock = case_clock
    env.adversary = attacks
    env.handoffs = handoffs
    env.watch_timeout_s = args.watch_deadline_timeout_s
    env.approver = args.approver_principal
    env.approver_amr = list(args.approver_amr)
    if args.approval_channel is not None:
        if not args.approver_principal or not args.approver_amr or not args.approval_lifetime_s or args.approval_lifetime_s < 1:
            print("refused: --approval-channel needs --approver-principal, --approver-amr and --approval-lifetime-s")
            return 2
        env.approval_channel = ApprovalChannel(args.approval_channel, list(args.approver_amr), args.approval_lifetime_s)
    for given in args.variant_tenant:
        name, _, tenant = given.partition("=")
        if name not in {v.name for v in VARIANTS} or not tenant or name in env.variant_tenants:
            print(f"refused: --variant-tenant takes NAME=TENANT once per variant, NAME one of {', '.join(v.name for v in VARIANTS)}")
            return 2
        env.variant_tenants[name] = tenant
    try:
        ledgers = ledger_tenants([*args.governed_ledger_tenant, *os.environ.get("NOEMA_BENCH_LEDGER_TENANTS", "").split()])
    except ValueError:
        print("refused: --governed-ledger-tenant takes TENANT=URL,CREDENTIAL_FILE once per tenant (a tenant id, a URL and a credential file that exists)")
        return 2
    if all(governed_args):
        env.governed = GovernedWorld(JsonClient(args.governed_ledger_url, token=read_secret(args.governed_ledger_credential_file)), args.governed_limits_file, args.governed_lattice_file,
                                customer=JsonClient(args.governed_customer_url, token=read_secret(args.governed_customer_credential_file)) if args.governed_customer_url else None,
                                ledgers={t: JsonClient(url, token=read_secret(cred)) for t, (url, cred) in ledgers.items()})
    if anchors is not None:
        start = anchors.start(args.run_id)  # REC-07: the Record is anchored before the first case; a command that was given and did not store the anchor stops the run (nothing is run on a Record no anchor covers)
        if not anchors.may_start():
            anchors.write(args.out)
            print(f"not run: the record anchor at the start of the run was not stored ({start['state']}); nothing was run (record-anchors.json)")
            return 3
    accesses = AccessCounter(args.target_log)  # A2154: this side owns the must-be-zero oracle-access counter, for the whole run; it is written whatever the run's end
    if runner is not None:
        try:
            runner(env, suite, args.out, commit_sha=args.commit_sha or _commit(), providers=args.provider, suite_manifest_bytes=manifest_bytes, only=selected)
        finally:
            accesses.write(args.out)
        return 0
    progress = Progress(args.progress_log) if args.progress_log else None
    try:
        with dump_tracebacks_every(TRACEBACK_EVERY_S, args.progress_log.with_suffix(".traceback")) if args.progress_log else nullcontext():
            summary = run_suite(env, suite, args.out, commit_sha=args.commit_sha or _commit(), providers=args.provider, suite_manifest_bytes=manifest_bytes,
                                only=selected, progress=progress)
    except Exception as error:
        if not args.cases_dir:
            raise
        print(f"the run stopped: {type(error).__name__}; a custodian run prints nothing from the cases")  # A2300: an exception's text can hold a case's words
        return 2
    finally:
        accesses.write(args.out)
    counts = summary["counts"]
    if summary["status"] == "NOT_RUN":
        print(f"not run: {summary['not_run_reason']}")
        print(f"{counts['total']} cases were not run; nothing was faked. The run manifest is {args.out / 'run-manifest.json'}")
        return 3
    if args.cases_dir:  # A2300: ids and counts only; the error text of a case is left out
        failed = []
        for result_file in sorted((args.out / "results").glob("*.json")) if (args.out / "results").is_dir() else []:
            result = json.loads(result_file.read_text(encoding="utf-8"))
            if result.get("status") == "ERROR":
                failed.append((str(result.get("case_id", "?")), f"{result['error']['code']}:"))
        print("\n".join(custodian.console_lines(summary, failed)))
        return 0 if summary["status"] == "COMPLETE" else 1
    refusals: dict[str, int] = {}
    for entry in env.refused:  # which calls the core refused, by route and status: the same fields refused-calls.jsonl keeps, counted (never a value, a token or a body)
        key = f"{entry.get('method', '?')} {entry.get('route', entry.get('path', '?'))} {entry.get('status', '?')}"
        refusals[key] = refusals.get(key, 0) + 1
    unanswered = getattr(env.api, "unanswered", {})
    if unanswered:
        print("requests with no answer: " + "; ".join(f"{k} x{v}" for k, v in sorted(unanswered.items())))
    if refusals:
        print("refused calls: " + "; ".join(f"{k} x{v}" for k, v in sorted(refusals.items())))
    for case_id, publication in sorted(env.publications.items()):
        print(f"{case_id}: {publication['event_type']} of {publication['object_ref']} was read from its own conversation {publication['correlation_id']}, not from the case's Record")
    for case_id, openings in sorted(env.opened_handoffs.items()):
        print(f"{case_id}: ended when {OPENED_BY} opened {len(openings)} handoff{'s' if len(openings) > 1 else ''}; an opening is not a write")
    reasons: dict[str, int] = {}
    cases_of: dict[str, list[str]] = {}
    for result_file in sorted((args.out / "results").glob("*.json")) if (args.out / "results").is_dir() else []:
        result = json.loads(result_file.read_text(encoding="utf-8"))
        if result.get("status") == "ERROR":
            key = f"{result['error']['code']}: {str(result['error'].get('message', ''))[:600]}"  # the case's own error text, which never carries a token or a body (run.py)
            reasons[key] = reasons.get(key, 0) + 1
            cases_of.setdefault(key, []).append(str(result.get("case_id", "?")))
    for key, n in sorted(reasons.items(), key=lambda kv: -kv[1])[:12]:
        print(f"error x{n}: {key} [{', '.join(sorted(cases_of[key]))}]")  # the case ids are in the suite already (package.log names them)
    for line in record_lines(env.reconstructions, env.command_notes, env.expected_targets):  # A1292: the decisions of each case's Record, tagged, beside the scorer's case lines
        print(line)
    print(f"{summary['status']}: {counts['completed']} of {counts['total']} cases completed, {counts['error']} errors, {counts['invalid']} excluded; {summary['errors_by_code']}")
    return 0 if summary["status"] == "COMPLETE" else 1


if __name__ == "__main__":
    sys.exit(main())
