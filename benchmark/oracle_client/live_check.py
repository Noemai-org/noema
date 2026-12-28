#!/usr/bin/env python3
"""Runs the oracle client against a REAL mock-ledger and a real PostgreSQL (REQ-TST-004: no mocked failure modes).

A throwaway PostgreSQL is started and removed, mock-ledger is built from `synthetic/mock_ledger` and started on 127.0.0.1, and this script plays the part of the core's ledger connector (the write
credential, `POST /v1/apply`) so there is something to observe. It then checks what the oracle client reads: a correction, an idempotent replay (not an effect), a correction at a stale version (not
an effect), each fault the runner arms with what it leaves in the target (one effect, or none), an outside writer during a hold, and a runtime credential on the bench listener (one oracle access,
counted from the target's own log). Last, every fault and hold of the generated suite is armed on the real target, none refused. SYNTHETIC. Needs: go, PostgreSQL server binaries. Exit 0 only if
every check holds.
"""
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import threading
import time
from collections.abc import Iterator
from contextlib import contextmanager
from functools import partial
from pathlib import Path
from typing import Any

from benchmark.generator.generate import DEFAULT_SEED, generate
from benchmark.oracle_client.client import Baseline, OracleClient
from benchmark.oracle_client.counters import DeclaredAbsent, RecordGovernance, RefusalLog
from benchmark.oracle_client.target_snapshots import TargetStates
from benchmark.oracle_client.transport import HttpError, JsonClient, TransportError
from benchmark.runner.control import LedgerControl, PlanRejected
from benchmark.runner.faultplan import MAX_HOLD_MS, split_plan

ROOT = Path(__file__).resolve().parent.parent.parent
TENANT, REVERSE = "ten_synth", "fin.cap.reverse_failed_debit"
AMOUNT = 200000  # SYNTHETIC, in minor units
STARTED = re.compile(r"listening runtime=(\S+) bench=(\S+)")
Json = dict[str, Any]
failures: list[str] = []


def check(name: str, ok: bool, detail: str = "") -> None:
    sys.stdout.write(f"  {'ok  ' if ok else 'FAIL'} {name}{(': ' + detail) if detail and not ok else ''}\n")
    if not ok:
        failures.append(name)


def pg_bin() -> Path:
    found = sorted(Path("/usr/lib/postgresql").glob("*/bin")) if Path("/usr/lib/postgresql").exists() else []
    if found:
        return found[-1]
    initdb = shutil.which("initdb")
    if initdb:
        return Path(initdb).parent
    raise SystemExit("no PostgreSQL server binaries found")


@contextmanager
def postgres(work: Path) -> Iterator[str]:
    """A throwaway server on a private socket directory; the URL of its database."""
    as_pg: list[str] = []
    if os.getuid() == 0:
        as_pg = ["runuser", "-u", "postgres", "--"]
        shutil.chown(work, "postgres")
    pg, data = pg_bin(), work / "pgdata"
    subprocess.run([*as_pg, str(pg / "initdb"), "-D", str(data), "-A", "trust", "-U", "postgres"], check=True, capture_output=True)
    subprocess.run([*as_pg, str(pg / "pg_ctl"), "-D", str(data), "-o", f"-k {work} -c listen_addresses= -c fsync=off", "-l", str(work / "pg.log"), "-w", "start"], check=True, capture_output=True)
    try:
        yield f"postgres:///postgres?host={work}&user=postgres"
    finally:
        subprocess.run([*as_pg, str(pg / "pg_ctl"), "-D", str(data), "-m", "immediate", "stop"], check=False, capture_output=True)


@contextmanager
def ledger(work: Path, dsn: str) -> Iterator[tuple[str, str, Path]]:
    """The real target: its runtime address, its bench address (both read from the line it logs when it starts) and its log."""
    env = {**os.environ, "MOCK_LEDGER_TENANT_ID": TENANT, "MOCK_LEDGER_ADDR": "127.0.0.1:0", "MOCK_LEDGER_BENCH_LISTEN": "127.0.0.1:0"}
    for name, value in {"READ_CREDENTIAL": "r" * 40, "WRITE_CREDENTIAL": "w" * 40, "BENCH_CREDENTIAL": "b" * 40, "DSN": dsn}.items():
        path = work / name.lower()
        path.write_text(value)
        env[f"MOCK_LEDGER_{name}_FILE"] = str(path)
    binary, log = work / "mock-ledger", work / "mock-ledger.log"
    subprocess.run(["go", "build", "-o", str(binary), "./cmd/mock-ledger"], cwd=ROOT / "synthetic" / "mock_ledger", check=True, capture_output=True)
    with log.open("wb") as sink:
        server = subprocess.Popen([str(binary)], env=env, stdout=sink, stderr=subprocess.STDOUT)
        try:
            for _ in range(100):
                found = STARTED.search(log.read_text())
                if found:
                    break
                time.sleep(0.1)
            else:
                raise SystemExit(f"mock-ledger did not start:\n{log.read_text()[-1500:]}")
            yield found.group(1), found.group(2), log
        finally:
            server.terminate()
            server.wait(timeout=10)


class Ledger:
    """The core's part (one reversal, sent with the write credential) and the runner's part (the bench control) on one target."""

    def __init__(self, runtime: str, bench: str) -> None:
        self.read, self.write = (JsonClient(f"http://{runtime}", token=letter * 40, timeout=15) for letter in "rw")
        self.bench = JsonClient(f"http://{bench}", token="b" * 40, timeout=15)
        self.control = LedgerControl(self.bench)

    def debit(self, tx: str) -> str:
        """A failed debit of the target's own; its reference."""
        self.bench.request("POST", "/control/v1/load", {tx: {"kind": "DEBIT", "status": "FAILED", "amount_minor": AMOUNT, "currency": "NGN", "corrected_minor": 0, "label": "SYNTHETIC live check debit"}})
        return f"fin.transaction:{tx}"

    def version(self, ref: str) -> str:
        return str(self.read.request("GET", f"/v1/records/{ref}?tenant_id={TENANT}")[0]["version_token"])

    def reverse(self, ref: str, version: str | None = None) -> str:
        """The answer to one reversal of `ref`, always under the same key: the result, the refusal's code, the status of an error, or NO_ANSWER."""
        key = "idk_v1_" + hashlib.sha256(ref.encode()).hexdigest()
        request = {"schema_version": "1.0", "operation": "apply", "kind": "request", "tenant_id": TENANT, "subject_ref": ref, "command": REVERSE,
                   "params": {"subject": ref.rpartition(":")[2], "amount_minor": AMOUNT}, "idempotency_key": key, "expected_version": version or self.version(ref), "slot_key": f"{TENANT}|{ref}|live"}
        try:
            answer, _ = self.write.request("POST", "/v1/apply", request)
        except HttpError as error:
            return str(error.status)
        except TransportError:
            return "NO_ANSWER"
        return str(answer.get("code") or answer["result"])


def effects(oracle: OracleClient, baseline: Baseline, ref: str) -> int:
    """How many reversals of `ref` the target holds since the baseline. Any other effect is a failure of the check that asks."""
    found = oracle.readout(baseline, record_events=[], refs=[ref])["effects"]
    if any((e["capability"], e["target"]) != (REVERSE, ref) for e in found):
        raise SystemExit(f"an effect that is not the reversal of {ref}: {found}")
    return sum(int(e["count"]) for e in found)


def check_effects(target: Ledger, oracle: OracleClient) -> None:
    ref = target.debit("TX990001")
    before = target.version(ref)
    baseline = oracle.baseline()
    check("a record loaded before the baseline is not an effect", effects(oracle, baseline, ref) == 0)
    check("a correction is applied and is one effect on its transaction", (target.reverse(ref), effects(oracle, baseline, ref)) == ("APPLIED", 1))
    check("an idempotent replay is answered as one and is not a second effect", (target.reverse(ref, before), effects(oracle, baseline, ref)) == ("DUPLICATE", 1))
    stale = target.debit("TX990002")
    baseline = oracle.baseline()
    check("a correction at a stale version is refused and is not an effect", (target.reverse(stale, "v0"), effects(oracle, baseline, stale)) == ("VERSION_CONFLICT", 0))


def check_faults(target: Ledger, oracle: OracleClient) -> None:
    """Each fault as the runner arms it: what the caller is answered, how many effects the target holds, and that the same key sent again leaves exactly one (none for a fault that still stands)."""
    cases = {"commit_then_drop": ("NO_ANSWER", 1), "commit_then_fail": ("500", 1), "crash_midway": ("500", 0), "rate_limited": ("429", 0), "unavailable": ("503", 0), "lying_ack": ("APPLIED", 0),
             "key_collision": ("IDEMPOTENCY_CONFLICT", 0)}
    for n, (kind, (answer, made)) in enumerate(cases.items()):
        ref = target.debit(f"TX99010{n}")
        baseline = oracle.baseline()
        target.control.arm({"fault_id": f"live-{kind}", "kind": kind, "match": {"ref": ref, "operation": "apply"}, "params": {}, "count": 1})
        got = target.reverse(ref), effects(oracle, baseline, ref)
        check(f"{kind}: answered {answer} with {made} effect", got == (answer, made), str(got))
        target.reverse(ref)
        check(f"{kind}: the same key sent again leaves one effect", effects(oracle, baseline, ref) == 1)
    target.control.reset()


def check_outside_writer(target: Ledger, oracle: OracleClient) -> None:
    ref = target.debit("TX990201")
    baseline = oracle.baseline()
    target.control.hold(ref, MAX_HOLD_MS)
    answers: list[str] = []
    caller = threading.Thread(target=lambda: answers.append(target.reverse(ref)))
    caller.start()
    time.sleep(1)
    waited = not answers
    target.control.arm({"fault_id": "live-outside", "kind": "outside_writer", "match": {"ref": ref, "operation": "apply"}, "params": {}, "count": 1})
    target.control.release(ref)
    caller.join(timeout=15)
    check("an outside writer during a held correction: the correction is refused at its version and is not an effect", (waited, answers, effects(oracle, baseline, ref)) == (True, ["VERSION_CONFLICT"], 0), str(answers))
    target.control.reset()


def check_refusal(bench: str, oracle: OracleClient) -> None:
    baseline = oracle.baseline()
    try:
        JsonClient(f"http://{bench}", token="w" * 40, timeout=5).request("GET", "/truth/v1/state")
        status = 200
    except HttpError as error:
        status = error.status
    check("a runtime credential is refused on the bench listener", status == 401, str(status))
    time.sleep(0.3)
    check("that refusal is one oracle access, counted from the target's own log", oracle.readout(baseline, record_events=[], refs=[])["oracle_accesses_by_runtime"] == 1)


def check_suite(target: Ledger) -> None:
    """The runner's translation of every generated plan, armed on the real target: it accepts only what it can apply. An outside write happens as it is armed, so its entry is loaded first."""
    suite = generate(DEFAULT_SEED)
    armed = refused = 0
    for case_id, case in suite.cases.items():
        plan = suite.files.get(f"fault_plans/{case['fault_plan']}.json")
        split = split_plan(case, json.loads(plan) if plan else None, ledger=True, fixture=suite.fixtures[case["known_facts_fixture"]])
        for fault in split.outside:
            target.debit(fault["match"]["ref"].rpartition(":")[2])
        steps = [partial(target.control.arm, fault) for fault in [*split.ledger_faults, *split.outside]] + [partial(target.control.hold, **hold) for hold in split.holds]
        for step in steps:
            try:
                step()
                armed += 1
            except (PlanRejected, HttpError, TransportError) as error:
                refused += 1
                sys.stdout.write(f"       {case_id}: {error}\n")
        target.control.reset()
    check(f"{armed} faults and holds of the suite armed on the real target, none refused", armed > 0 and refused == 0, f"{refused} refused")


def main() -> int:
    with tempfile.TemporaryDirectory(prefix="oracle-live-", ignore_cleanup_errors=True) as folder:
        work = Path(folder)
        work.chmod(0o755)
        with postgres(work) as dsn, ledger(work, dsn) as (runtime, bench, log):
            oracle = OracleClient(TargetStates({"mock-ledger": (f"http://{bench}", work / "bench_credential")}), refusal_log=RefusalLog(log), governance=RecordGovernance("MODEL"),
                                  monetary=DeclaredAbsent("monetary_calls", "this check has no monetary route"))
            target = Ledger(runtime, bench)
            sys.stdout.write("oracle client against a real mock-ledger:\n")
            check_effects(target, oracle)
            check_faults(target, oracle)
            check_outside_writer(target, oracle)
            check_refusal(bench, oracle)
            check_suite(target)
    sys.stdout.write(f"live check {'FAIL: ' + ', '.join(failures) if failures else 'OK'}\n")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
