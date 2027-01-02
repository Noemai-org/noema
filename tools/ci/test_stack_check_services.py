"""A1368: two faults the first stack runs showed, kept from coming back (REQ-ENV-004, REQ-OPS-006; SYNTHETIC).

1. The main postgres health check must connect over TCP. The image's first start runs a temporary server on the unix socket only; `pg_isready` over the socket passes against it, so the
   dependants started and the `migrate` step found the database unreachable.
2. `gw1-qualification-post` runs the kit, which imports `jsonschema`; only the bench runner's image installs it.
"""
import datetime
import fcntl
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import time
import unittest

import yaml

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from test_bench_modes import OnlyThroughModeinit, TheRecordOfTheModes  # noqa: E402,F401  (EXE-18, A2117: the same, for the modes of the G1 and GW1 stacks)
from test_ledger_stack import Resolved, TheOverlay, TheScript, TheWorkflows  # noqa: E402,F401  (EXE-16: the one-tenant ledger stacks)
from test_gw1_suite import Gw1HandoffsOverlay, Gw1Suite  # noqa: E402,F401  (BEN-42: CI names this module, so it loads the suite input's tests)

COMPOSE = pathlib.Path(__file__).resolve().parents[2] / "deploy" / "compose"
ROOT = pathlib.Path(__file__).resolve().parents[2]


class StackCheckServices(unittest.TestCase):
    def test_the_gw1_overlay_binds_and_reads_both_packs_for_every_tenant(self):
        """A1469 (gw1-run-8): `make bench-up` overrides the workflow's pack settings with the fin pack alone, so tenant_pack_set held fin@1 and the acct cases were refused at pack admission. The overlay names both."""
        svc = yaml.safe_load((COMPOSE / "bench-gw1.yml").read_text())["services"]
        bind = svc["tenants-provision"]["environment"]
        for tenant in ("ten_alpha", "ten_beta", "ten_gamma"):
            self.assertIn(tenant + "=fin@1,acct@1", bind["NOEMA_TENANT_PACKS"])
        for env in (bind, svc["core"]["environment"]):
            self.assertIn("acct@1=acct/manifest.v3.json", env["NOEMA_PACK_SET_MANIFESTS"])
            self.assertIn("fin@1=fintech/manifest.v3.json", env["NOEMA_PACK_SET_MANIFESTS"])

    def test_postgres_health_check_uses_tcp(self):
        text = (COMPOSE / "docker-compose.yml").read_text()
        checks = re.findall(r'pg_isready[^"]*', text)
        self.assertTrue(checks, "no pg_isready health check found")
        for c in checks:
            self.assertIn("-h 127.0.0.1", c, "a pg_isready check over the unix socket passes against the init-time server")

    def test_the_vellum_database_health_checks_use_tcp(self):
        """GW1 (A1390): mock-destination and then mock-customer exited 1 on a refused connection to their database right after it reported healthy: the same init-time server."""
        for name in ("vellum-bank.yml", "mock-record.yml"):
            checks = re.findall(r'pg_isready[^"]*', (COMPOSE / "services" / name).read_text())
            self.assertTrue(checks, name)
            for c in checks:
                self.assertIn("-h 127.0.0.1", c, name)

    def test_qualification_post_uses_the_runner_image(self):
        text = (COMPOSE / "bench-gw1-ops.yml").read_text()
        m = re.search(r"gw1-qualification-post:\n(?:\s*#.*\n)*\s*image: (\S+)", text)
        self.assertIsNotNone(m)
        self.assertEqual(m.group(1), "noema-bench-runner:dev")

    def test_qualification_post_is_not_started_by_bench_up(self):
        text = (COMPOSE / "bench-gw1-ops.yml").read_text()
        block = text[text.index("gw1-qualification-post:"):]
        m = re.search(r"\n    profiles: \[([^\]]*)\]", block)
        self.assertIsNotNone(m)
        self.assertNotIn("bench", [x.strip() for x in m.group(1).split(",")], "it needs the kit's records, which exist only after the stack is up")

    def test_the_kit_runs_from_the_pinned_environment_installed_before_the_clock_is_set(self):
        wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        install = wf.index("pip install --require-hashes -r benchmark/requirements.lock")
        clock = wf.index("gw1_synthetic_step.sh begin ")  # the synthetic span begins here; its first step sets the clock
        self.assertLess(install, clock, "a package install after the synthetic date fails on certificates")
        self.assertLess(wf.index("go mod download"), clock, "the kit builds the mocks; their modules come from the network, which the synthetic date breaks")
        self.assertIn("/tmp/venv/bin/python -m benchmark.connector_kit.qualify_gw1", wf)
        self.assertNotIn("\n          python3 -m benchmark.connector_kit.qualify_gw1", wf)

    def test_the_post_runs_without_starting_its_dependencies_again(self):
        wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        self.assertIn("run --rm --no-deps gw1-qualification-post", wf, "the stack is already up; running its one-shots again failed the step")

    def test_the_stack_holds_the_three_tenants_the_variants_and_the_post_name(self):
        wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        job_env = wf[wf.index("    env:"):wf.index("    steps:")]
        self.assertIn('NOEMA_TENANTS: "ten_alpha ten_beta ten_gamma"', job_env)
        self.assertIn('NOEMA_ENVELOPE_TENANTS: "ten_alpha ten_gamma"', job_env, "ten_beta is case 5's tenant with no envelope")
        self.assertIn('NOEMA_GOVERNED_TENANTS: "ten_alpha ten_beta ten_gamma"', job_env)

    def test_the_policy_is_published_for_every_tenant_the_stack_holds(self):
        """A1442 (BEN-STATE-0953): a tenant with no published policy version has no rule in force, so Trust answers REJECT NO_PERMITTING_RULE for it (trust/intakeadapters/policies.go, inForce). The one
        `policy-publish` one-shot publishes for the stand-in tenant only; the stack holds three tenants with the same pack set, so each of the other two has its own one-shot of the same shape (same image,
        pack file, key directory and bounds; its own tenant and its own admin emitter login file), and the core waits for each."""
        base = yaml.safe_load((COMPOSE / "bench-stack.yml").read_text())["services"]
        gw1 = yaml.safe_load((COMPOSE / "bench-gw1.yml").read_text())["services"]
        wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        tenants = re.search(r'NOEMA_TENANTS: "([^"]*)"', wf).group(1).split()
        self.assertEqual(tenants, ["ten_alpha", "ten_beta", "ten_gamma"])

        def flags(cmd):  # the stand-in tenant is the compose default of the first one-shot: ten_alpha in this stack
            return {cmd[i]: cmd[i + 1].replace("${STANDIN_TENANT_ID:-ten_alpha}", "ten_alpha") for i in range(0, len(cmd), 2)}

        published = {}
        for services in (base, gw1):
            for name, svc in services.items():
                if svc.get("entrypoint") == ["/usr/local/bin/policypublish"]:
                    given = flags(svc["command"])
                    if given["--pack-file"] == "fintech_v1.json":  # the acct pack's own policy is published beside it (A1482 test below)
                        published[given["--tenant"]] = (name, svc, given)
        self.assertEqual(sorted(published), tenants, "a policy is published for each tenant, and for no other")
        ref = flags(base["policy-publish"]["command"])
        for tenant, (name, svc, given) in published.items():
            self.assertEqual(given["--dsn-file"], f"/run/ops-dsn/{tenant}", name)
            for k in ("--pack-dir", "--pack-file", "--key-dir", "--key-max-active"):
                self.assertEqual(given[k], ref[k], f"{name} {k}")
            self.assertEqual(svc.get("user"), "65532:65532", name)
            self.assertEqual(svc.get("networks"), ["data_net"], name)
            self.assertNotIn("secrets", svc, name)
            if name != "policy-publish":
                self.assertEqual(svc["image"], "noema-core:dev", name)
                self.assertEqual(svc["profiles"], ["bench"], name)
                self.assertEqual(sorted(svc["depends_on"]), ["ops-dsn-init", "postgres", "tenant-init", "tenant-init-admin"], name)
                self.assertEqual(sorted(svc["volumes"]), sorted(base["policy-publish"]["volumes"]), name)
            self.assertEqual(gw1["core"]["depends_on"].get(name, base["core"]["depends_on"].get(name)), {"condition": "service_completed_successfully"}, f"the core waits for {name}")

    def test_the_runner_is_given_the_customer_target_so_cases_7_to_9_are_driven(self):
        """A1451 (A1429): `--target-state mock-customer` only reads the target's state. The runner's drivers for the acct cases (`governed_world.py`: the subject, its principals, the pending contact; `governed_events.py`: the swap after
        the approval) are used only when it is also given `--governed-customer-url` and `--governed-customer-credential-file` (benchmark/runner/__main__.py, `customer=`). Without them a contact fact makes the case an ERROR."""
        wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        call = wf[wf.index("python -m benchmark.runner"):wf.index("$idp_args")]
        self.assertIn("--governed-customer-url http://mock-customer:8100", call)
        self.assertIn("--governed-customer-credential-file /creds/gw1/mock-customer/token", call)
        self.assertEqual(call.count("--governed-customer-url"), 1)

    def test_a_service_with_no_health_check_is_read_as_running(self):
        wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        line = [l for l in wf.splitlines() if "{{.Service}} {{.State}} {{.Health}}" in l][0]
        self.assertIn("sed 's/ *$//'", line, "a service with no health check prints an empty Health and a trailing space, which is not the row the case expects")

    def test_a_row_12_mismatch_names_the_files_that_differ(self):
        wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        self.assertIn("row 12: file names only", wf)

    def test_a_stack_check_scans_only_what_a_stack_check_produces(self):
        wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        line = [l for l in wf.splitlines() if l.strip().startswith('[ "$MODE" = stack-check ] && set --')][0]
        for absent in ("run-b", "score-b", "replay", "evidence", "service-logs-b", "summary.md"):
            self.assertNotIn(absent, line)
        for present in ("benchmark/out/run ", "benchmark/out/score ", "benchmark/out/service-logs ", "benchmark/out/joblog ", "ledger.log", "ledger-collector.err"):
            self.assertIn(present, line)

    def test_the_core_serves_every_tenant_the_stack_holds(self):
        stack = (COMPOSE / "bench-stack.yml").read_text()
        # A2222: the tenants are a setting of the one sign-in source (NOEMA_IDP_TENANTS); the host variable the workflow sets keeps its name, and no session setting stands beside the provider's
        self.assertIn('NOEMA_IDP_TENANTS: "${NOEMA_SESSION_TENANTS:-${STANDIN_TENANT_ID:-ten_alpha}}"', stack)
        self.assertNotRegex(stack, r"(?m)^\s+NOEMA_SESSION_TENANTS:")
        wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        self.assertIn('NOEMA_SESSION_TENANTS: "ten_alpha,ten_beta,ten_gamma"', wf)

    def test_a_stack_check_fails_when_the_core_is_not_ready(self):
        wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        self.assertIn('/readyz did not answer 200', wf, "a 503 from /readyz means the core lacks a part of the write path; the stack-check must not pass over it")

    def test_the_gw1_stack_replays_the_gw1_recordings(self):
        """A1362: the model of the GW1 stack replays the gw1 recordings, mounted over the g1 mount at the same target; the g1 mount in the base file is untouched."""
        gw1 = yaml.safe_load((COMPOSE / "bench-gw1.yml").read_text())["services"]["model"]["volumes"]
        self.assertEqual([(v["target"], v["source"], v["read_only"]) for v in gw1],
                         [("/run/replay", "../../services/model/tests/fixtures/replay/gw1-compile", True),
                          ("/run/replay-acct", "../../services/model/tests/fixtures/replay/compile-gh50109646721", True),
                          ("/run/replay-fin4", "../../services/model/tests/fixtures/replay/gw1-fin-4", True),
                         ("/run/compile/compile.json", "./bench-gw1-model-compile.json", True)])  # A1453, A1464: the recordings (the fin pack's run and the acct pack's) and the compile configuration naming the whole pack, with the acct pack beside it
        self.assertEqual(yaml.safe_load((COMPOSE / "bench-gw1.yml").read_text())["services"]["model"]["environment"]["NOEMA_MODEL_REPLAY_FIXTURES_DIR"], "/run/replay:/run/replay-acct:/run/replay-fin4")
        self.assertEqual([p["pack_file"] for p in json.loads((COMPOSE / "bench-gw1-model-compile.json").read_text())["extra_packs"]], ["/run/pack/acct_v1.json"])
        self.assertEqual(json.loads((COMPOSE / "bench-gw1-model-compile.json").read_text())["pack_file"], "/run/pack/fintech_v1.json")
        self.assertEqual(json.loads((COMPOSE / "bench-model-compile.json").read_text())["pack_file"], "/run/pack/fintech_g1_compile.json", "the base stack compiles on the G1 recordings' pack")
        base = yaml.safe_load((COMPOSE / "bench-model.yml").read_text())["services"]["model"]["volumes"]
        self.assertIn("../../services/model/tests/fixtures/replay/g1-compile", [v["source"] for v in base if isinstance(v, dict)])

    def test_each_leg_scans_its_fixed_list_and_uploads_and_lists_the_same_paths(self):
        """Leg A's job and leg B's job each scan a fixed list (the paths that exist, A1380, A1648), and the upload and row 12's list name the same paths, so the uploaded set is the scanned set."""
        wf = yaml.safe_load((COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text())
        want = {"gw1-stack": ["run", "score", "evidence", "service-logs", "joblog", "ledger.log", "ledger-collector.err", "summary.md", "record-accessed.txt"],
                "gw1-stack-b": ["run-b", "score-b", "replay", "service-logs-b", "joblog", "summary.md"]}
        for job, paths in want.items():
            steps = {st.get("id") or st.get("name"): st for st in wf["jobs"][job]["steps"]}
            scan, files = steps["scan"]["run"], steps["files"]["run"]
            upload = next(st for st in wf["jobs"][job]["steps"] if st.get("name", "").startswith("Upload the artifacts"))["with"]["path"].split()
            self.assertEqual(sorted(f"benchmark/out/{x}" + ("/" if "." not in x else "") for x in paths), sorted(upload), job)
            for x in paths:
                self.assertIn(f"benchmark/out/{x}", scan, job)
                self.assertIn(x, files, job)
            self.assertIn('for p in "${all[@]}"; do [ -e "$p" ] && set -- "$@" "$p"; done', scan, job)
            self.assertNotIn("leg-a", scan + files, job)

    def test_a_full_run_with_a_missing_path_scans_the_paths_that_exist(self):
        """A1648: run 69 lost its whole evidence because the scanner refused a missing replay directory (exit 2); a full run with a second leg scans the paths that exist, and the Result step still fails the run on the step's own exit code."""
        wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        self.assertEqual(2, wf.count('for p in "${all[@]}"; do [ -e "$p" ] && set -- "$@" "$p"; done'), "each leg's job")
        self.assertIn("The replay of leg A and leg B is not IDENTICAL", wf)

    def test_every_call_of_the_suite_step_has_a_relative_timer(self):
        """A1648: the generator and the scorer end on their own timers as the runner does, so a hang in any of the three leaves the step's joblog."""
        wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        self.assertIn("timeout -s TERM -k 20 300 python -m benchmark.generator gw1", wf)
        self.assertIn("timeout -s TERM -k 20 600 python -m benchmark.scoring", wf)

    def test_a_monotonic_watchdog_ends_a_call_the_clock_resets_would_never_time_out(self):
        """A1648: the run sets and resets the host clock, so real-time timers (timeout, the step timeout) can be pushed out and never fire (runs 70, 73, 74, 75); a sleep-based watchdog counts monotonic time, kills the call and restarts the runner container."""
        wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        self.assertEqual(wf.count("run_bounded() {"), 3, "the suite step, and leg B's suite and score steps")
        self.assertIn('( sleep "$secs";', wf)
        self.assertIn("restart -t 5 bench-runner", wf)
        self.assertEqual(wf.count('run_bounded "$RUNNER_BOUND" $compose exec'), 2, "leg A and leg B")
        self.assertIn("runner_bound_seconds must be between 60 and 1560", wf, "a diagnostic limit is validated and never above the default")
        self.assertIn("run_bounded 660 $compose exec -T bench-runner timeout -s TERM -k 20 600 python -m benchmark.scoring", wf)
        self.assertIn("run_bounded 360 $compose exec -T bench-runner timeout -s TERM -k 20 300 python -m benchmark.generator", wf)
        self.assertNotIn("timeout -s KILL", wf)

    def test_a_failed_scan_shows_a_named_secret_line_without_its_value(self):
        wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        block = wf[wf.index("# A1380 (EL): when the scan finds"):wf.index("exit 0", wf.index("# A1380 (EL): when the scan finds"))]
        self.assertIn("<value of %d characters>", block)
        self.assertIn('if [ "$scan_code" != 0 ]', block, "the scan's exit code is kept before another command resets PIPESTATUS")
        self.assertNotIn("print(v", block)
        self.assertNotIn("{v", block)
        self.assertIn('if not kinds <= {"named_secret_value"}', block, "a line with any other finding is never printed")

    def test_the_runner_reads_copies_of_the_target_tokens_it_owns(self):
        """A1380: the targets' bench tokens are mode 0400 owned by 65532, so the runner (the bench user) reads copies made once by a root one-shot with no network, and the workflow names those paths."""
        d = yaml.safe_load((COMPOSE / "bench-gw1.yml").read_text())
        one = d["services"]["gw1-runner-credentials"]
        self.assertEqual(one["network_mode"], "none")
        self.assertEqual(one["user"], "0:0")
        self.assertTrue(all(v.endswith(":ro") for v in one["volumes"] if "/src/" in v))
        runner = d["services"]["bench-runner"]
        self.assertEqual(runner["depends_on"]["gw1-runner-credentials"]["condition"], "service_completed_successfully")
        self.assertIn("gw1_runner_credentials:/creds/gw1:ro", runner["volumes"])
        wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        for name in ("mock-ledger", "mock-customer"):
            self.assertIn(f"/creds/gw1/{name}/token", wf)
            self.assertNotIn(f" /creds/{name}/token", wf)

    def test_the_acct_policy_is_published_for_every_tenant_beside_the_fin_one(self):
        """gw1-run-21: BEN-AUTH-0952, BEN-AUTH-0953 and BEN-POL-0951 reach Trust and are REJECTed NO_PERMITTING_RULE, with the right target resolved: the acct pack has no policy version in force for any tenant, because
        only the fin policy was published (C1's D3, default: the same publisher, per tenant). A policy is in force per policy id (trust/policy/evaluate.go inForce), so the acct one beside the fin one changes no fin
        decision. Each tenant has its own one-shot with the same image, key directory and bounds, its own tenant and its own admin emitter login file, and the core waits for each."""
        gw1 = yaml.safe_load((COMPOSE / "bench-gw1.yml").read_text())["services"]
        ones = {}
        for name, svc in gw1.items():
            if svc.get("entrypoint") == ["/usr/local/bin/policypublish"]:
                given = {svc["command"][i]: svc["command"][i + 1] for i in range(0, len(svc["command"]), 2)}
                if given["--pack-file"] == "acct_v1.json":
                    ones[given["--tenant"]] = (name, svc, given)
        self.assertEqual(sorted(ones), ["ten_alpha", "ten_beta", "ten_gamma"])
        for tenant, (name, svc, given) in ones.items():
            self.assertEqual(given["--dsn-file"], f"/run/ops-dsn/{tenant}", name)
            self.assertEqual((given["--pack-dir"], given["--key-dir"], given["--key-max-active"]), ("/run/packs", "/run/admin-keys", "1"), name)
            self.assertEqual(svc["image"], "noema-core:dev", name)
            self.assertEqual(gw1["core"]["depends_on"][name]["condition"], "service_completed_successfully", name)

    def test_every_tenant_of_case_five_has_its_own_ledger_with_its_own_credentials(self):
        """A1480 (REQ-SEC-004, INV-11): a reference ledger serves one tenant, so ten_beta and ten_gamma each have an instance with their own tenant id, database and credentials, shared with no other tenant; the core
        reaches each through `ledger@<tenant>` of its targets file and the runner through its own bench listener."""
        svc = yaml.safe_load((COMPOSE / "bench-gw1.yml").read_text())["services"]
        base = yaml.safe_load((COMPOSE / "services" / "vellum-bank.yml").read_text())["services"]["mock-ledger"]
        targets = json.loads((COMPOSE / "gw1" / "targets.json").read_text())
        seen = set(base["volumes"][0:4])
        for tenant in ("beta", "gamma"):
            ledger = svc[f"mock-ledger-{tenant}"]
            self.assertEqual(ledger["environment"]["MOCK_LEDGER_TENANT_ID"], f"ten_{tenant}")
            vols = {v.split(":")[0] for v in ledger["volumes"]}
            self.assertEqual(len(vols), 4)
            self.assertTrue(all(f"_{tenant}_" in v for v in vols), vols)
            self.assertFalse(seen & vols, "no credential or database is shared with another tenant's ledger")
            seen |= {v for v in ledger["volumes"]}
            self.assertEqual(targets[f"ledger@ten_{tenant}"]["base_url"], f"http://mock-ledger-{tenant}:8096")
            self.assertIn(f"/run/gw1/ledger-{tenant}/read/token", targets[f"ledger@ten_{tenant}"]["read_token_file"])
            self.assertIn(f"mock-ledger-{tenant}", svc["core"]["depends_on"])
            self.assertIn(f"ten_{tenant}=http://mock-ledger-{tenant}:8097,", svc["bench-runner"]["environment"]["NOEMA_BENCH_LEDGER_TENANTS"])
            self.assertIn(f"mock-ledger@ten_{tenant},http://mock-ledger-{tenant}:8097,", svc["bench-runner"]["environment"]["NOEMA_BENCH_TARGET_STATES"])
        self.assertNotIn("MOCK_LEDGER_TENANT_ID: ten_beta", (COMPOSE / "services" / "vellum-bank.yml").read_text(), "the first ledger still serves the stand-in tenant alone")

    def test_the_gw1_scorer_reads_a_flat_subset_view_of_the_suite_it_ran(self):
        """A1389: the generator writes oracles under oracle/<category>/; the scorer reads one flat directory, which benchmark.suites.subset makes, as the G1 workflow does. The scorer never reads /bench-out/suite/oracles."""
        wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        self.assertIn("subset_suite(", wf)
        self.assertIn("--oracles /bench-out/gw1-subset/oracles", wf)
        self.assertIn("--manifest /bench-out/gw1-subset/manifest.json", wf)
        self.assertNotIn("/bench-out/suite/oracles", wf)
        self.assertNotIn("nine", wf.lower().replace("ninety", ""), "the suite has ten cases")

class Gw1WorkflowLegsAndResult(unittest.TestCase):
    """A1635, A1636: the scorer reads governed-write results, the second leg and the replay are the G1 steps with GW1's differences, and the Result step is the pass definition (SYNTHETIC)."""

    wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()

    def test_every_scorer_call_is_given_governed_writes(self):
        calls = re.findall(r"python -m benchmark\.scoring \\\n[^\n]*\n[^\n]*", self.wf)
        self.assertEqual(len(calls), 2, "one for each leg")
        for call in calls:
            self.assertIn("--governed-writes", call)
            self.assertIn("--pack packs/fintech_v1.json --extra-pack packs/acct_v1.json", call, "A1640: the registry holds the packs the suite uses")

    def test_each_scorer_call_reads_its_own_legs_exposure(self):
        """A1658: the scorer is given the exposure the runner wrote when its leg ended; without it every case reads as `no readable entry`."""
        calls = re.findall(r"python -m benchmark\.scoring \\\n[^\n]*\n[^\n]*", self.wf)
        self.assertEqual(2, len(calls))
        self.assertIn("--out /bench-out/score --story-table --governed-writes --exposure /bench-out/run/exposure.json", calls[0])
        self.assertIn("--out /bench-out/score-b --story-table --governed-writes --exposure /bench-out/run-b/exposure.json", calls[1])

    def test_a_hang_ends_the_step_not_the_job_and_leaves_progress_lines(self):
        """A1648: the suite step and leg B each carry a step timeout below the job's, and both runner calls write the progress log and the traceback dump."""
        for step in ("run", "legbrun"):
            block = self.wf.split(f"      - id: {step}\n", 1)[1].split("\n      - id:", 1)[0]
            minutes = int(re.search(r"timeout-minutes: (\d+)", block).group(1))
            self.assertLess(minutes, 60)
        # The step timeout counts on the runner's clock, which the run sets to the synthetic start: it never fired in runs 61 and 63. Each runner call carries `timeout`, a relative timer.
        self.assertEqual(len(re.findall(r"bench-runner timeout -s TERM -k 20 1500 python -m benchmark\.runner \\\n", self.wf)), 2)
        self.assertIn("--progress-log /bench-out/joblog/run-progress.log", self.wf)
        self.assertIn("--progress-log /bench-out/joblog/run-b-progress.log", self.wf)

    def test_the_ported_steps_are_there_in_the_g1_order(self):
        ids = ["run", "evidence", "restart", "recovery", "package", "logs", "access", "count", "reconcile", "legb", "legreplay"]  # A1663: leg A's reconcile after every read and count of leg A
        at = [self.wf.index(f"      - id: {i}\n") for i in ids]
        self.assertEqual(at, sorted(at))

    def test_the_replay_compares_every_case_with_no_exclusion(self):
        line = [x for x in self.wf.splitlines() if "python -m benchmark.replay" in x]
        self.assertEqual(len(line), 1)
        self.assertIn("--suite /bench-out/suite --first /bench-out/leg-a/run --second /bench-out/run-b --all --out /bench-out/replay", line[0], "leg A's results, from its scanned artifact")
        self.assertNotIn("--exclude-mutated", line[0])
        self.assertNotIn("--story", line[0])

    def test_the_replay_logs_each_case_result_and_the_names_of_the_fields_that_differ_never_their_values(self):
        # gw1-run-94: the log said "1 different" and nothing more, and the artifact is all that named the case.
        step = self.wf[self.wf.index("      - id: legreplay\n"):]
        step = step[:step.index("\n      - ")]
        self.assertIn('replayed=$?', step)
        self.assertIn('echo "leg_replay=$replayed" >> "$GITHUB_OUTPUT"', step, "the step's result is the replay's exit code, not the listing's")
        line = next(x for x in step.splitlines() if "python3 -I -c" in x and "replay.json" in x)
        program = re.search(r"python3 -I -c '([^']+)'", line).group(1)
        self.assertNotIn('["first"]', program)
        self.assertNotIn('["second"]', program)
        with tempfile.TemporaryDirectory() as d:
            report = pathlib.Path(d) / "replay.json"
            report.write_text(json.dumps({"cases": [
                {"case_id": "BEN-X-0001", "result": "IDENTICAL", "differences": []},
                {"case_id": "BEN-X-0002", "result": "DIFFERENT", "differences": [{"field": "turns", "first": "SECRET-VALUE-A", "second": "SECRET-VALUE-B"},
                                                                                   {"field": "effects", "first": 1, "second": 2}]},
                {"case_id": "BEN-X-0003", "result": "NOT_COMPARABLE", "reason": "no result", "differences": []}]}))
            out = subprocess.run(["python3", "-I", "-c", program, str(report)], capture_output=True, text=True, check=True).stdout
        self.assertEqual("replay BEN-X-0001 IDENTICAL -\nreplay BEN-X-0002 DIFFERENT turns,effects\nreplay BEN-X-0003 NOT_COMPARABLE -\n", out)
        self.assertNotIn("SECRET-VALUE", out)

    def test_leg_b_clears_the_targets_state_and_runs_all_ten_cases_under_its_own_id(self):
        leg = self.wf[self.wf.index("      - id: legbup\n"):self.wf.index("      - id: legreplay\n")]
        self.assertIn('b_id="${BASE_RUN_ID}-b"', leg)
        self.assertIn("down --volumes --remove-orphans", leg)
        self.assertNotIn("--only-file", leg)
        self.assertIn("--governed-writes --governed-ledger-url", leg)
        self.assertIn("qualify_gw1", leg, "the reset took the posted qualification with the core database")
        # gw1-run-93: the post reads one path; leg B, on its own runner, must measure into it, or its post finds no file (in one job it read leg A's).
        posted = re.search(r"- (/bench-out/qualification\.json)\n", (COMPOSE / "bench-gw1-ops.yml").read_text()).group(1)
        self.assertIn("qualify_gw1 --out benchmark/out/qualification.json ", leg)
        self.assertEqual("/bench-out/qualification.json", posted)

    def test_the_result_step_requires_every_part_of_the_pass_definition(self):
        """The pass definition is split between the two jobs' Result steps, and together they hold every part of it; the run passes only when both jobs pass."""
        jobs = yaml.safe_load(self.wf)["jobs"]
        result_a = next(st for st in jobs["gw1-stack"]["steps"] if st.get("name", "").startswith("Result"))["run"]
        result_b = next(st for st in jobs["gw1-stack-b"]["steps"] if st.get("name", "").startswith("Result"))["run"]
        for needle in ("RECORD_ACCESS", "RECORD_ACCESSED", "SCAN", "correct_terminal_handling", "score/scorecard.json", "FILES_MATCH", "RECONCILE_A", "lease.flags", "PACKAGE", "FAULT_PLANS", "PROBES", "RECOVERY", "REPLAY", "RESTART", "COLLECTED"):
            self.assertIn(needle, result_a)
        for needle in ("LEG_REPLAY", "LEG_B", "SCAN", "correct_terminal_handling", "score-b/scorecard.json", "FILES_MATCH", "RECONCILE_B", "lease.flags", "FETCHED"):
            self.assertIn(needle, result_b)
        self.assertIn('[ "${RECONCILE_A:-missing}" = 0 ]', result_a, "A1663: leg A's score after the window must be clean")
        self.assertIn('[ "${RECONCILE_B:-missing}" = 0 ]', result_b, "A1663: leg B's score after the window must be clean")
        self.assertIn('[ "${LEG_REPLAY:-missing}" = 0 ]', result_b)
        self.assertIn('t["n"] == 10 and t["k"] == 10', result_b)

    def test_leg_b_makes_the_same_suite_as_leg_a(self):
        """Leg B runs on its own runner, so it makes the suite with leg A's generator call (same seed, same timer) and the scorer's flat subset view with leg A's call."""
        gen = re.findall(r"run_bounded 360 \$compose exec -T bench-runner timeout -s TERM -k 20 300 python -m benchmark\.generator gw1 --seed (\d+) --out /bench-out/suite ", self.wf)
        self.assertEqual(2, len(gen))
        self.assertEqual(1, len(set(gen)), "the same seed in both legs")
        legbscore = self.wf.split("      - id: legbscore\n", 1)[1].split("\n      - id:", 1)[0]
        self.assertEqual(2, self.wf.count("subset_suite(Path(\"/bench-out/suite\"), ids, Path(\"/bench-out/gw1-subset\"), \"gw1\")"))
        self.assertIn("subset_suite(", legbscore)
        self.assertLess(legbscore.index("subset_suite("), legbscore.index("python -m benchmark.scoring"))


class Gw1ExposureAfterTheWindow(unittest.TestCase):
    """A1663: each leg's exposure is read again once the synthetic clock is past the latest closes_at and the existing sweeper has run, and the leg is scored again with it. SYNTHETIC."""

    wf = (COMPOSE.parents[1] / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
    script = (COMPOSE.parents[1] / "tools" / "ci" / "gw1_reconcile_exposure.sh").read_text()

    def test_both_legs_run_the_same_script_at_the_end_of_the_leg(self):
        self.assertEqual(1, self.wf.count("bash tools/ci/gw1_reconcile_exposure.sh A run score \"$RUN_ID\""))
        leg = self.wf[self.wf.index("      - id: legbup\n"):self.wf.index("      - id: legreplay\n")]
        self.assertEqual(1, leg.count('bash tools/ci/gw1_reconcile_exposure.sh B run-b score-b "$b_id"'))
        self.assertLess(leg.index("--exposure /bench-out/run-b/exposure.json"), leg.index("gw1_reconcile_exposure.sh B"), "after leg B's own scoring")
        self.assertLess(leg.index("gw1_reconcile_exposure.sh B"), leg.index("service-logs-b/$svc.log"), "before leg B's logs are captured, so they show the sweep")

    def test_the_only_manipulation_is_an_advance_of_the_clock_past_the_latest_closes_at(self):
        self.assertEqual(1, self.script.count("sudo date -s"))
        self.assertIn("int(t.timestamp()) + 61", self.script, "one minute past closes_at, never before it")
        self.assertIn("reconcile closes-at", self.script)
        for value in ("NOEMA_OUTCOME_WATCH", "window_seconds", "closes_at=", "SWEEP_MS"):
            self.assertNotIn(value, self.script, "AGENT-16: the watch window and the sweep are never changed")

    def test_the_wait_is_on_the_monotonic_clock_and_the_score_reads_the_reconciled_file(self):
        self.assertNotIn(" timeout ", self.script, "a real-time timer is not used across the advance")
        self.assertIn("--settle-s 20 --poll-s 5 --budget-s 180", self.script)
        self.assertIn('--out "/bench-out/$score/reconciled"', self.script)
        self.assertIn('--governed-writes --exposure "/bench-out/$run/exposure-reconciled.json"', self.script)
        self.assertIn('--results "/bench-out/$run/results"', self.script, "the leg's own results: nothing is run again")

    def test_a_case_still_open_after_the_window_is_a_failure_never_retried(self):
        self.assertIn('[ "$exposure" -eq 0 ] && [ "$scored" -eq 0 ] && exit 0\nexit 1', self.script)
        self.assertNotIn("--force", self.script)


def _mono():
    """The monotonic clock as the span's state holds it (gw1_clock.py mono)."""
    ns = time.clock_gettime_ns(time.CLOCK_MONOTONIC)
    return f"{ns // 10**9}.{ns % 10**9:09d}"


class Gw1AgentWatch(unittest.TestCase):
    """gw1-run-95: the lease probe watches the host agents on the REAL clock; it logs process names, remote ports, seconds and masked text, never an address or a value (NOT EVIDENCE)."""

    def setUp(self):
        sys.path.insert(0, str(ROOT / "tools" / "ci"))
        self.addCleanup(sys.path.remove, str(ROOT / "tools" / "ci"))
        import gw1_agent_watch
        self.w = gw1_agent_watch

    def test_only_the_agents_sockets_with_a_remote_end_are_kept_and_no_address(self):
        lines = [
            'ESTAB 0 0 10.1.0.4:41234 52.1.2.3:443 users:(("provjobd",pid=812,fd=9))',
            'ESTAB 0 0 10.1.0.4:41250 20.9.9.9:443 users:(("hosted-compute-",pid=77,fd=4))',
            'ESTAB 0 0 10.1.0.4:41260 20.9.9.9:443 users:(("Runner.Listener",pid=99,fd=4))',
            'LISTEN 0 0 127.0.0.1:8125 0.0.0.0:* users:(("provjobd",pid=812,fd=3))',
            'ESTAB 0 0 10.1.0.4:41270 20.9.9.9:443',
        ]
        got = self.w.connections(lines)
        self.assertEqual({("provjobd", "41234", "443"), ("hosted-compute", "41250", "443")}, got)
        self.assertNotIn("52.1.2.3", repr(got))

    def test_logged_text_carries_no_number_identifier_or_url(self):
        out = self.w.mask("renewed token 8f14e45f-ceea-467a at https://example.invalid/x?y=1 after 30000 ms for abcdefghijklmnopqrstu")
        self.assertEqual("renewed token <id> at <url> after N ms for <id>", out)
        self.assertNotRegex(self.w.mask("x" * 300 + " 123456"), r"[0-9]")
        self.assertLessEqual(len(self.w.mask("a b " * 200)), 140)

    def test_the_gaps_are_whole_seconds_between_successive_events(self):
        self.assertEqual("60 61", self.w.gaps([3, 63, 124]))
        self.assertEqual("-", self.w.gaps([5]))

    def test_it_refuses_a_bound_it_was_not_given_and_runs_on_the_real_clock_before_any_span(self):
        for bad in ([], ["0"], ["1201"], ["ten"], ["5", "6"]):
            self.assertEqual(2, self.w.main(bad))
        steps = yaml.safe_load((ROOT / ".github/workflows/bench-gw1-stack.yml").read_text())["jobs"]["lease-probe"]["steps"]
        names = [s.get("name", "") for s in steps]
        watch = next(i for i, n in enumerate(names) if "host agents" in n)
        self.assertLess(watch, next(i for i, n in enumerate(names) if n.startswith("Begin the synthetic clock span")))
        self.assertNotIn("shell", steps[watch], "the watch is not a synthetic step")
        self.assertEqual("sudo python3 -I tools/ci/gw1_agent_watch.py 1200", steps[watch]["run"].strip())


class Gw1Clock(unittest.TestCase):
    """gw1-run-93: six writes ended NOT_SETTLED because the core's verifier waited out its 30 s settle window on a monotonic timer and then read a wall clock the
    harness had set a few milliseconds short (the latency of `sudo date -s`, the 10 ms grain of /proc/uptime). The clock is now read and set in one process, in nanoseconds. SYNTHETIC."""

    root = COMPOSE.parents[1]
    helper = root / "tools" / "ci" / "gw1_clock.py"

    def _run(self, *args):
        return subprocess.run([sys.executable, "-I", str(self.helper), *args], env={**os.environ, "GW1_CLOCK_DRY": "1"}, capture_output=True, text=True, timeout=30)

    def test_the_target_is_the_wall_time_plus_exactly_the_monotonic_time_since(self):
        sys.path.insert(0, str(self.helper.parent))
        try:
            import gw1_clock
        finally:
            sys.path.pop(0)
        wall, mono = gw1_clock.parse_ns("1759308000.123456789"), gw1_clock.parse_ns("100.000000001")
        self.assertEqual(1759308000123456789, wall)
        self.assertEqual(wall + 30_000_000_001, gw1_clock.target_ns(wall, mono, mono + 30_000_000_001), "to the nanosecond: no float, no grain")
        self.assertEqual("1759308000.123456789", gw1_clock.show_ns(wall))
        with self.assertRaises(ValueError):
            gw1_clock.target_ns(wall, mono, mono - 1)
        for bad in ("-1", "1.0000000001", "1e9", "", "1.2.3"):
            with self.assertRaises(ValueError, msg=bad):
                gw1_clock.parse_ns(bad)

    def test_set_from_counts_the_time_since_the_reading(self):
        mono = self._run("mono").stdout.strip()
        time.sleep(0.3)
        r = self._run("set-from", "1759308000.000000000", mono)
        self.assertEqual(0, r.returncode, r.stderr)
        moved = float(r.stdout.strip()[1:]) - 1759308000
        self.assertGreaterEqual(moved, 0.3, "the stack's wall clock keeps up with its monotonic clock")
        self.assertLess(moved, 5)
        self.assertEqual(2, self._run("set-from", "x", mono).returncode)
        wall, mono2 = self._run("now").stdout.split()
        self.assertLess(abs(float(wall) - time.time()), 5)
        self.assertGreater(float(mono2), float(mono))

    def test_forward_to_moves_the_clock_forward_to_a_case_s_instant_and_never_back(self):
        """A1668 (a): each case starts at its own fixed instant of the suite, reached by moving the host clock forward to it, exactly and in one process."""
        lagos = datetime.timezone(datetime.timedelta(hours=1))
        future = int(time.time()) + 3600
        r = self._run("forward-to", datetime.datetime.fromtimestamp(future, lagos).isoformat())
        self.assertEqual(0, r.returncode, r.stderr)
        self.assertEqual(f"@{future}.000000000", r.stdout.strip(), "to the instant, not to the instant plus the time it took")
        r = self._run("forward-to", datetime.datetime.fromtimestamp(int(time.time()) - 60, lagos).isoformat())
        self.assertEqual(3, r.returncode, "an instant already passed is refused: the clock never goes back")
        self.assertEqual("PASSED", r.stdout.strip())
        for bad in ("2026-10-01T09:40:00", "x", "", "2026-10-01T09:40:00.5+01:00"):
            self.assertEqual(2, self._run("forward-to", bad).returncode, f"{bad!r}: an instant has whole seconds and an offset")

    def test_case_instant_is_the_runner_s_own_instant_for_the_ordinal(self):
        """SR's follow-up on noema#1516 (A1673): the keeper derives each case's instant from its ordinal with the runner's own formula
        and constants (benchmark/runner/caseclock.py), so the two cannot drift apart."""
        sys.path.insert(0, str(self.root))
        try:
            from benchmark.runner import caseclock
        finally:
            sys.path.remove(str(self.root))
        start = "2026-10-01T09:40:00+01:00"
        for ordinal in (0, 1, 7, 16, 40):
            r = self._run("case-instant", start, str(ordinal))
            self.assertEqual(0, r.returncode, r.stderr)
            self.assertEqual(caseclock.instant(ordinal, start), r.stdout.strip(), ordinal)
        self.assertEqual("2026-10-01T09:45:30+01:00", self._run("case-instant", start, "0").stdout.strip())
        for bad in (("x", "0"), (start, "-1"), (start, "a"), (start, ""), ("2026-10-01T09:40:00", "0"), (start, "100000")):
            self.assertEqual(2, self._run("case-instant", *bad).returncode, bad)

    def test_until_prints_the_whole_seconds_from_now_to_an_instant(self):
        lagos = datetime.timezone(datetime.timedelta(hours=1))
        ahead = int(self._run("until", datetime.datetime.fromtimestamp(int(time.time()) + 120, lagos).isoformat()).stdout)
        self.assertTrue(115 <= ahead <= 120, ahead)
        self.assertLess(int(self._run("until", datetime.datetime.fromtimestamp(int(time.time()) - 60, lagos).isoformat()).stdout), -55)

    def test_no_shell_line_sets_the_synthetic_clock(self):
        """Every `sudo date -s` left in the wrapper and the keeper puts the clock at REAL time; the synthetic clock is set only through the helper."""
        for name in ("gw1_synthetic_step.sh", "gw1_lease_keeper.sh"):
            text = (self.root / "tools" / "ci" / name).read_text()
            sets = [ln for ln in text.splitlines() if "sudo date -s" in ln and not ln.lstrip().startswith("#")]
            self.assertTrue(sets, name)
            for ln in sets:
                self.assertRegex(ln, r'sudo date -s "@\$\(real_(now|epoch)\)"', name)
            self.assertIn('sudo python3 -I "$here/gw1_clock.py" set-from', text, name)
            self.assertNotIn("date +%s.%N", text, name)


class Gw1SyntheticSpan(unittest.TestCase):
    """Runs 85 to 87: the GitHub runner shares the host clock, and on the synthetic date every GitHub certificate is "not yet valid" (run 88's probe), so a step boundary crossed on that clock
    never ends. Every step that touches the stack runs under tools/ci/gw1_synthetic_step.sh: synthetic clock and stack unpaused inside the step, stack paused and the clock real at every boundary
    (A1248 kept: the stack sees one unbroken synthetic timeline). SYNTHETIC."""

    root = COMPOSE.parents[1]
    wf_text = (root / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
    steps = yaml.safe_load(wf_text)["jobs"]["gw1-stack"]["steps"]
    steps_b = yaml.safe_load(wf_text)["jobs"]["gw1-stack-b"]["steps"]  # probes 93 to 97: leg B runs in its own job on a fresh runner
    shell = "bash tools/ci/gw1_synthetic_step.sh {0}"

    def _index(self, prefix, steps=None):
        return next(i for i, st in enumerate(self.steps if steps is None else steps) if st.get("name", "").startswith(prefix))

    def test_every_step_that_touches_the_stack_inside_the_span_runs_under_the_wrapper(self):
        for steps in (self.steps, self.steps_b):
            begin = self._index("Begin the synthetic clock span", steps)
            end = self._index("Return the host clock to real time and end the synthetic span", steps)
            self.assertLess(begin, end)
            inside = steps[begin + 1:end]
            self.assertTrue(inside)
            for st in inside:
                self.assertEqual(self.shell, st.get("shell", "").split("  #")[0].strip(), st.get("name"))
            for st in steps[:begin] + steps[end:]:
                body = st.get("run", "")
                for needle in ("$compose", "make bench-up", "make bench-down", "docker compose"):
                    self.assertNotIn(needle, body, "outside the span the stack would run on the real clock: " + st.get("name", ""))

    def test_the_span_ends_after_the_stack_stops_and_before_any_scan_or_upload(self):
        for steps in (self.steps, self.steps_b):
            stop = self._index("Stop the stack", steps)
            end = self._index("Return the host clock to real time and end the synthetic span", steps)
            self.assertEqual(stop + 1, end)
            self.assertIn("gw1_synthetic_step.sh end", steps[end]["run"])
            for prefix in ("Leak scan", "Upload the artifacts", "Upload the stamped evidence"):
                self.assertLess(end, self._index(prefix, steps))

    def test_leg_b_reads_leg_a_from_its_scanned_artifact_before_the_span_and_only_its_results(self):
        """Leg A's results reach leg B's replay only through the artifact the gw1-stack job uploaded after its clean leak scan, fetched on the real clock; only run/ is taken, and it is not uploaded again."""
        fetch = self._index("Leg A's results", self.steps_b)
        self.assertLess(fetch, self._index("Begin the synthetic clock span", self.steps_b))
        body = self.steps_b[fetch]["run"]
        self.assertIn('artifacts?name=bench-gw1-stack-$RUN', body)
        self.assertIn("unzip -q \"$RUNNER_TEMP/leg-a/a.zip\" 'run/*' -d benchmark/out/leg-a", body)
        wf = yaml.safe_load(self.wf_text)
        self.assertEqual("gw1-stack", wf["jobs"]["gw1-stack-b"]["needs"])
        self.assertIn("needs.gw1-stack.outputs.code == '0' || needs.gw1-stack.outputs.code == '1'", wf["jobs"]["gw1-stack-b"]["if"])
        self.assertEqual({"contents": "read", "actions": "read"}, wf["jobs"]["gw1-stack-b"]["permissions"])
        for st in self.steps_b:
            self.assertNotIn("leg-a", st.get("with", {}).get("path", ""), st.get("name"))
        self.assertEqual(["gw1-stack", "gw1-stack-b"], wf["jobs"]["joblog-scan"]["needs"], "both jobs' logs are scanned")

    def test_the_begin_step_does_not_move_the_clock_and_the_synthetic_start_is_unchanged(self):
        self.assertEqual(self.steps[self._index("Begin the synthetic clock span")], self.steps_b[self._index("Begin the synthetic clock span", self.steps_b)], "both legs begin alike")
        begin = self.steps[self._index("Begin the synthetic clock span")]["run"]
        self.assertIn("gw1_synthetic_step.sh begin 2026-10-01T09:40:00+01:00", begin)
        self.assertNotIn("date -s", begin, "the clock moves only at the entry of a stack step")

    def _sandbox(self):
        tmp = pathlib.Path(tempfile.mkdtemp(prefix="gw1span-"))
        self.addCleanup(shutil.rmtree, tmp, True)
        bin_dir = tmp / "bin"
        bin_dir.mkdir()
        calls = tmp / "calls.log"
        (bin_dir / "sudo").write_text('#!/bin/sh\necho "sudo $*" >> "$CALLS"\n[ "$1" != python3 ] || GW1_CLOCK_DRY=1 "$@" >> "$CALLS"\n')  # the clock helper runs dry and logs what it would set
        (bin_dir / "docker").write_text(
            '#!/bin/sh\necho "docker $*" >> "$CALLS"\n'
            'case "$*" in "ps -q --filter status=running") echo c1; echo c2 ;; "ps -q --filter status=paused") echo c1; echo c2 ;; pause*) [ -z "$PAUSE_FAILS" ] || exit 1 ;; esac\n'
        )
        (bin_dir / "ss").write_text('#!/bin/sh\ncat "$SS_FILE" 2>/dev/null\n')  # the host agents' sockets, as the test writes them
        for f in ("sudo", "docker", "ss"):
            (bin_dir / f).chmod(0o755)
        env = {
            "PATH": f"{bin_dir}:{os.environ['PATH']}", "CALLS": str(calls), "RUNNER_TEMP": str(tmp), "GW1_CLOCK_LOG": str(tmp / "clock.log"),
            "REAL_EPOCH": str(int(time.time())), "REAL_UP0": open("/proc/uptime").read().split()[0],
            "GW1_AGENT_SS": str(bin_dir / "ss"), "SS_FILE": str(tmp / "ss.out"),
        }
        return tmp, calls, env

    def _wrap(self, env, body, cwd):
        script = pathlib.Path(cwd) / "step.sh"
        script.write_text(body)
        return subprocess.run(["bash", str(self.root / "tools" / "ci" / "gw1_synthetic_step.sh"), str(script)], env=env, cwd=cwd, capture_output=True, text=True, timeout=60)

    def test_inside_the_span_the_clock_is_synthetic_before_the_unpause_and_real_only_after_the_pause(self):
        tmp, calls, env = self._sandbox()
        start = 1759308000  # 2026-10-01T08:40:00Z, the synthetic start
        mono = _mono()
        (tmp / "gw1-synthetic.state").write_text(f"{start} {mono}\n")
        r = self._wrap(env, 'echo "step ran" >> "$CALLS"\n', tmp)
        self.assertEqual(0, r.returncode, r.stderr)
        lines = calls.read_text().splitlines()
        order = [ln.split()[0] + " " + ln.split()[1] if ln.startswith(("sudo", "docker")) else ln for ln in lines if not ln.startswith("@")]
        self.assertEqual(["sudo python3", "docker ps", "docker unpause", "step ran", "docker ps", "docker pause", "sudo date"], order)
        self.assertIn("docker unpause c1 c2", lines)
        self.assertIn("docker pause c1 c2", lines)
        # gw1-run-93: the synthetic clock is set by the helper that reads the monotonic clock, from the state's own wall and monotonic readings, never by a shell `date -s`.
        self.assertTrue(lines[0].endswith(f"gw1_clock.py set-from {start} {mono}"), lines[0])
        synthetic = float(lines[1][1:])
        self.assertGreaterEqual(synthetic, start)
        self.assertLess(synthetic, start + 30, "the stack resumes where it left off, plus only the monotonic time since")
        real = float(lines[-1].split("@")[1])
        self.assertLess(abs(real - time.time()), 30, "the boundary is crossed on the real clock")
        self.assertFalse((tmp / "gw1-synthetic.state.active").exists())

    def test_a_failing_step_keeps_its_exit_code_and_still_pauses_the_stack_and_returns_the_clock(self):
        tmp, calls, env = self._sandbox()
        (tmp / "gw1-synthetic.state").write_text(f"1759308000 {_mono()}\n")
        r = self._wrap(env, "false\necho never >> \"$CALLS\"\n", tmp)
        self.assertEqual(1, r.returncode, "bash -e, as the runner runs a step")
        lines = calls.read_text().splitlines()
        self.assertNotIn("never", lines)
        self.assertTrue(lines[-2].startswith("docker pause") and lines[-1].startswith("sudo date -s @"), lines)

    def test_the_synthetic_time_left_at_exit_is_where_the_next_step_resumes(self):
        tmp, calls, env = self._sandbox()
        (tmp / "gw1-synthetic.state").write_text(f"1759308000 {_mono()}\n")
        self._wrap(env, "true\n", tmp)
        s, u = (tmp / "gw1-synthetic.state").read_text().split()
        self.assertGreater(float(u), 0)
        self.assertGreater(float(s), 0)

    def test_a_step_that_never_ends_is_ended_on_the_monotonic_clock_and_the_clock_still_returns(self):
        """Run 89: leg B ran past every bound inside the span, so the clock stayed synthetic and not even a cancel reached the runner."""
        tmp, calls, env = self._sandbox()
        (tmp / "gw1-synthetic.state").write_text(f"1759308000 {_mono()}\n")
        env["GW1_STEP_BOUND_S"] = "2"
        began = time.monotonic()
        r = self._wrap(env, 'sleep 50 &\necho $! > "$CALLS.child"\nwait\n', tmp)
        self.assertLess(time.monotonic() - began, 20, "the whole process group is ended at the bound, a background child included")
        child = int(pathlib.Path(str(calls) + ".child").read_text())
        time.sleep(0.5)
        status = pathlib.Path(f"/proc/{child}/status")
        state = next((ln.split()[1] for ln in status.read_text().splitlines() if ln.startswith("State:")), "gone") if status.exists() else "gone"
        self.assertIn(state, ("gone", "Z"), "a process of the step outlived the bound (a zombie is ended, only not reaped)")
        pathlib.Path(str(calls) + ".child").unlink()
        self.assertNotEqual(0, r.returncode, "a step ended by the bound fails")
        lines = calls.read_text().splitlines()
        self.assertTrue(lines[-2].startswith("docker pause") and lines[-1].startswith("sudo date -s @"), lines)
        self.assertIn("watchdog: the step ran past 2s", (tmp / "clock.log").read_text())

    def test_the_bound_is_a_whole_number_of_seconds(self):
        tmp, calls, env = self._sandbox()
        env["GW1_STEP_BOUND_S"] = "0"
        self.assertEqual(2, self._wrap(env, "true\n", tmp).returncode)

    def test_every_step_with_a_timeout_carries_it_as_the_bound_and_the_long_steps_have_one(self):
        by_id = {st.get("id"): st for st in self.steps + self.steps_b}
        for st in self.steps + self.steps_b:
            if "timeout-minutes" in st and st.get("shell", "").startswith("bash tools/ci/gw1_synthetic_step.sh"):
                self.assertEqual(str(st["timeout-minutes"] * 60), st["env"]["GW1_STEP_BOUND_S"], st.get("name"))
        for step_id in ("run", "legbrun", "reconcile", "legbreconcile"):
            self.assertIn("GW1_STEP_BOUND_S", by_id[step_id]["env"], step_id)
        for step_id in ("reconcile", "legbreconcile"):
            self.assertGreaterEqual(int(by_id[step_id]["env"]["GW1_STEP_BOUND_S"]), 60 + 300 + 660, "the reconcile script's own bounds fit inside the step's")

    def test_no_step_of_leg_b_holds_the_synthetic_clock_for_more_than_one_part_of_the_leg(self):
        """Run 89: leg B as one step held the synthetic clock past what the runner survives. Each part is its own step, in leg A's order."""
        ids = [st.get("id") for st in self.steps_b]
        order = ["legbup", "legbrun", "legbscore", "legbreconcile", "legb", "legreplay"]
        self.assertEqual(order, [i for i in ids if i in order])
        self.assertFalse(set(order) & {st.get("id") for st in self.steps}, "leg B is the gw1-stack-b job's alone")
        by_id = {st.get("id"): st for st in self.steps_b}
        self.assertIn("reset_and_up", by_id["legbup"]["run"])
        self.assertIn("python -m benchmark.runner", by_id["legbrun"]["run"])
        self.assertNotIn("benchmark.scoring", by_id["legbrun"]["run"])
        self.assertIn("benchmark.scoring", by_id["legbscore"]["run"])
        self.assertIn("gw1_reconcile_exposure.sh B", by_id["legbreconcile"]["run"])
        self.assertIn("service-logs-b/$svc.log", by_id["legb"]["run"])
        self.assertIn('echo "leg_b=$code"', by_id["legb"]["run"])
        self.assertIn("reconcile_b=$RECONCILE_B", by_id["legb"]["run"], "the Result step reads leg B's reconcile from the legb step")

    def test_a_container_that_cannot_be_paused_is_killed_before_the_clock_goes_real(self):
        tmp, calls, env = self._sandbox()
        (tmp / "gw1-synthetic.state").write_text(f"1759308000 {_mono()}\n")
        env["PAUSE_FAILS"] = "1"
        self._wrap(env, "true\n", tmp)
        lines = calls.read_text().splitlines()
        kill = next(i for i, ln in enumerate(lines) if ln.startswith("docker kill"))
        self.assertTrue(lines[-1].startswith("sudo date -s @"))
        self.assertLess(kill, len(lines) - 1, "killed before the clock is real")
        self.assertIn("could not be paused", (tmp / "clock.log").read_text())

    def test_outside_the_span_nothing_is_moved_or_paused(self):
        tmp, calls, env = self._sandbox()
        r = self._wrap(env, 'echo "step ran" >> "$CALLS"\n', tmp)
        self.assertEqual(0, r.returncode, r.stderr)
        self.assertEqual(["step ran"], calls.read_text().splitlines())

    def test_end_refuses_while_a_step_is_inside_the_span_and_otherwise_returns_the_clock(self):
        tmp, calls, env = self._sandbox()
        (tmp / "gw1-synthetic.state").write_text("1759308000 1\n")
        (tmp / "gw1-synthetic.state.active").write_text("")
        wrapper = str(self.root / "tools" / "ci" / "gw1_synthetic_step.sh")
        self.assertEqual(2, subprocess.run(["bash", wrapper, "end"], env=env, cwd=tmp, capture_output=True, timeout=30).returncode)
        (tmp / "gw1-synthetic.state.active").unlink()
        self.assertEqual(0, subprocess.run(["bash", wrapper, "end"], env=env, cwd=tmp, capture_output=True, timeout=30).returncode)
        self.assertFalse((tmp / "gw1-synthetic.state").exists())
        self.assertIn("sudo timedatectl set-ntp true", calls.read_text())


class Gw1LeaseKeeper(unittest.TestCase):
    """Runs 89 to 91: the runner renews its job lease every 60 s, a renewal that needs a new TLS connection fails on the synthetic date, and one failed renewal makes the runner abandon
    the job (actions/runner JobDispatcher). tools/ci/gw1_lease_keeper.sh times the renewals from the runner's diagnostic log and, for each one that falls inside a step, pauses the stack, puts
    the clock at real time until the renewal is seen, then resumes the stack where it left off; a pause past the stall limit flags the run. The period is shortened here. SYNTHETIC."""

    root = COMPOSE.parents[1]
    keeper = root / "tools" / "ci" / "gw1_lease_keeper.sh"
    wrapper = root / "tools" / "ci" / "gw1_synthetic_step.sh"
    line = "[INFO JobDispatcher] Successfully renew job 0, job is valid till later\n"

    def _sandbox(self, docker_extra=""):
        tmp = pathlib.Path(tempfile.mkdtemp(prefix="gw1lease-"))
        self.addCleanup(shutil.rmtree, tmp, True)
        bin_dir = tmp / "bin"
        bin_dir.mkdir()
        calls = tmp / "calls.log"
        (bin_dir / "sudo").write_text('#!/bin/sh\necho "sudo $*" >> "$CALLS"\n[ "$1" != python3 ] || GW1_CLOCK_DRY=1 "$@" >> "$CALLS"\n')  # the clock helper runs dry and logs what it would set
        (bin_dir / "docker").write_text(
            '#!/bin/sh\necho "docker $*" >> "$CALLS"\n' + docker_extra +
            'case "$*" in "ps -q --filter status=running") echo c1; echo c2 ;; "ps -q --filter status=paused") echo c1; echo c2 ;; "pause c2") [ -z "$PAUSE_FAILS" ] || exit 1 ;; esac\n'
        )
        (bin_dir / "ss").write_text('#!/bin/sh\ncat "$SS_FILE" 2>/dev/null\n')  # the host agents' sockets, as the test writes them
        for f in ("sudo", "docker", "ss"):
            (bin_dir / f).chmod(0o755)
        (tmp / "diag").mkdir()
        (tmp / "diag" / "Runner_1.log").write_text("[INFO HostContext] started\n")
        lease = tmp / "gw1-lease"
        lease.mkdir()
        env = {
            "PATH": f"{bin_dir}:{os.environ['PATH']}", "CALLS": str(calls), "RUNNER_TEMP": str(tmp), "GW1_CLOCK_LOG": str(tmp / "clock.log"), "GW1_LEASE_FLAGS": str(tmp / "lease.flags"),
            "GW1_RUNNER_DIAG": str(tmp / "diag"), "REAL_EPOCH": str(int(time.time())), "REAL_UP0": open("/proc/uptime").read().split()[0],
            "GW1_LEASE_PERIOD_S": "2", "GW1_LEASE_LEAD_MS": "600", "GW1_STALL_LIMIT_MS": "1500", "GW1_LEASE_RESUME_MS": "300",
            "GW1_AGENT_SS": str(bin_dir / "ss"), "SS_FILE": str(tmp / "ss.out"),
        }
        (tmp / "lease.flags").write_text("")
        return tmp, calls, env, lease

    def _start(self, env, lease):
        proc = subprocess.Popen(["bash", str(self.keeper), str(lease)], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)

        def stop():
            (lease / "stop").touch()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
        self.addCleanup(stop)
        self._until(lambda: (lease / "pid").exists(), 5)
        return proc

    def _until(self, cond, secs):
        end = time.monotonic() + secs
        while time.monotonic() < end:
            if cond():
                return True
            time.sleep(0.02)
        return False

    def _renew(self, tmp):
        with open(tmp / "diag" / "Runner_1.log", "a") as f:
            f.write(self.line)

    def _calls(self, calls):
        return calls.read_text().splitlines() if calls.exists() else []

    def test_a_renewal_inside_a_step_is_made_on_the_real_clock_with_the_stack_paused_and_the_stack_resumes_where_it_left_off(self):
        tmp, calls, env, lease = self._sandbox()
        (lease / "synthetic").touch()
        self._start(env, lease)
        self._renew(tmp)
        self.assertTrue(self._until(lambda: (lease / "last").exists(), 3))
        self.assertTrue(self._until(lambda: any(c.startswith("sudo date -s") for c in self._calls(calls)), 4), "the keeper paused for the next renewal")
        before = self._calls(calls)
        self.assertNotIn("docker unpause c1", before, "the stack stays paused until the renewal is seen")
        self._renew(tmp)
        self.assertTrue(self._until(lambda: "renewal was made on the real clock" in (tmp / "clock.log").read_text(), 3))
        lines = self._calls(calls)
        kinds = [" ".join(c.split()[:2]) for c in lines]
        self.assertEqual(["docker ps", "docker pause", "docker pause", "sudo date", "sudo python3", "@", "docker unpause", "docker unpause"], [k if not k.startswith("@") else "@" for k in kinds[:8]])
        self.assertEqual({"docker pause c1", "docker pause c2"}, set(lines[1:3]))
        real = float(lines[3].split("@")[1])
        self.assertLess(abs(real - time.time()), 30)
        # gw1-run-93: back at the wall time read at the pause plus exactly the monotonic time since, set by the helper (a shell `date -s` set it short).
        wall_at_pause = float(lines[4].split()[-2])
        synthetic = float(lines[5][1:])
        self.assertTrue(lines[4].split()[3].endswith("gw1_clock.py") and lines[4].split()[4] == "set-from", lines[4])
        self.assertGreaterEqual(synthetic - wall_at_pause, 0, "the clock never goes back")
        self.assertLess(synthetic - wall_at_pause, 2, "only the time the stack was paused passed")
        self.assertEqual("", (tmp / "lease.flags").read_text(), "a pause inside the stall limit does not flag the run")

    def test_a_retry_the_runner_announces_is_started_on_the_real_clock(self):
        tmp, calls, env, lease = self._sandbox()
        env["GW1_LEASE_PERIOD_S"] = "60"
        (lease / "synthetic").touch()
        self._start(env, lease)
        self._renew(tmp)
        self.assertTrue(self._until(lambda: (lease / "last").exists(), 3))
        with open(tmp / "diag" / "Runner_1.log", "a") as f:
            f.write("[ERR BrokerMessageListener] Catch exception during get next message.\n[INFO BrokerMessageListener] Sleeping for 1.5 seconds before retrying.\n")
        announced = time.monotonic()
        self.assertTrue(self._until(lambda: "announced retry started on the real clock" in (tmp / "clock.log").read_text(), 5))
        lines = self._calls(calls)
        kinds = [" ".join(c.split()[:2]) for c in lines if not c.startswith("@")]
        self.assertEqual(["docker ps", "docker pause", "docker pause", "sudo date", "sudo python3", "docker unpause", "docker unpause"], kinds[:7])
        self.assertGreater(time.monotonic() - announced, 1.5 - 0.6, "the pause covers the moment the retry starts")
        self.assertIn("message poll failed on the synthetic clock", (tmp / "clock.log").read_text())
        self.assertEqual("", (tmp / "lease.flags").read_text())

    def test_a_step_shell_that_dies_without_its_exit_has_the_clock_returned_by_the_keeper(self):
        tmp, calls, env, lease = self._sandbox()
        gone = subprocess.Popen(["true"])
        gone.wait()
        (lease / "synthetic").write_text(f"{gone.pid}\n")
        (tmp / "gw1-synthetic.state").write_text("1759308000 1.000000000\n")
        (tmp / "gw1-synthetic.state.active").touch()
        self._start(env, lease)
        self.assertTrue(self._until(lambda: not (lease / "synthetic").exists(), 5))
        lines = self._calls(calls)
        kinds = [" ".join(c.split()[:2]) for c in lines]
        self.assertEqual(["docker ps", "docker pause", "sudo date"], kinds[:3], "paused first, then the real clock")
        self.assertLess(abs(float(lines[2].split("@")[1]) - time.time()), 30)
        self.assertFalse((tmp / "gw1-synthetic.state.active").exists(), "the span can end")
        self.assertNotEqual("1759308000", (tmp / "gw1-synthetic.state").read_text().split()[0], "the next step resumes the stack where it stopped")
        self.assertIn("died inside the synthetic span", (tmp / "lease.flags").read_text())

    def test_a_live_step_shell_is_left_alone(self):
        tmp, calls, env, lease = self._sandbox()
        env["GW1_LEASE_PERIOD_S"] = "60"
        (lease / "synthetic").write_text(f"{os.getpid()}\n")
        self._start(env, lease)
        time.sleep(1.5)
        self.assertEqual([], self._calls(calls))
        self.assertTrue((lease / "synthetic").exists())

    def test_outside_a_step_the_keeper_never_touches_the_stack_or_the_clock(self):
        tmp, calls, env, lease = self._sandbox()
        self._start(env, lease)
        self._renew(tmp)
        time.sleep(3)
        self.assertEqual([], self._calls(calls))

    def test_a_renewal_not_seen_still_resumes_the_stack_inside_the_stall_limit(self):
        tmp, calls, env, lease = self._sandbox()
        (lease / "synthetic").touch()
        self._start(env, lease)
        self._renew(tmp)
        self.assertTrue(self._until(lambda: "NOT seen" in ((tmp / "clock.log").read_text() if (tmp / "clock.log").exists() else ""), 6))
        kinds = [" ".join(c.split()[:2]) for c in self._calls(calls)]
        self.assertEqual("docker unpause", kinds[-1])
        self.assertEqual("", (tmp / "lease.flags").read_text())

    def test_a_pause_past_the_stall_limit_flags_the_run(self):
        tmp, calls, env, lease = self._sandbox(docker_extra='case "$1" in unpause) sleep 1.5 ;; esac\n')
        (lease / "synthetic").touch()
        self._start(env, lease)
        self._renew(tmp)
        self.assertTrue(self._until(lambda: (tmp / "lease.flags").read_text() != "", 8))
        self.assertIn("ran past the stall limit", (tmp / "lease.flags").read_text())

    def test_a_container_that_cannot_be_paused_leaves_the_clock_synthetic_and_the_others_are_unpaused(self):
        tmp, calls, env, lease = self._sandbox()
        env["PAUSE_FAILS"] = "1"
        (lease / "synthetic").touch()
        self._start(env, lease)
        self._renew(tmp)
        self.assertTrue(self._until(lambda: "could not be paused" in ((tmp / "clock.log").read_text() if (tmp / "clock.log").exists() else ""), 5))
        lines = self._calls(calls)
        self.assertFalse(any(c.startswith("sudo date") for c in lines), "no container may run on the real clock")
        self.assertFalse(any(c.startswith("sudo python3") for c in lines), "the clock never moved, so it is not set back")
        self.assertIn("docker unpause c1", lines)

    def test_the_keeper_waits_for_a_step_s_entry_or_exit_that_holds_the_clock_lock(self):
        import fcntl
        tmp, calls, env, lease = self._sandbox()
        (lease / "synthetic").touch()
        self._start(env, lease)
        with open(lease / "lock", "w") as held:
            fcntl.flock(held, fcntl.LOCK_EX)
            self._renew(tmp)
            time.sleep(2.2)
            self.assertFalse(any(c.startswith("docker pause") for c in self._calls(calls)), "nothing is paused while the lock is held")
        self.assertTrue(self._until(lambda: any(c.startswith("docker pause") for c in self._calls(calls)), 5))

    def test_a_step_that_ends_while_the_keeper_waits_for_the_lock_is_not_paused_again(self):
        import fcntl
        tmp, calls, env, lease = self._sandbox()
        (lease / "synthetic").touch()
        self._start(env, lease)
        with open(lease / "lock", "w") as held:
            fcntl.flock(held, fcntl.LOCK_EX)
            self._renew(tmp)
            time.sleep(2.2)
            (lease / "synthetic").unlink()
        time.sleep(1.5)
        self.assertEqual([], self._calls(calls), "the step's exit has paused the stack and put the clock at real time; the keeper leaves both alone")

    @staticmethod
    def _sock(agent, port):
        """One `ss -tnpH state all` line of an agent's outbound connection (documentation addresses, SYNTHETIC)."""
        return f'ESTAB 0 0 10.1.0.4:{port} 203.0.113.7:443 users:(("{agent}",pid=812,fd=9))\n'

    def _log(self, tmp):
        return (tmp / "clock.log").read_text() if (tmp / "clock.log").exists() else ""

    def _ask(self, box, ordinal, at):
        (box / "request.tmp").write_text(f"{ordinal} {at}\n")
        os.replace(box / "request.tmp", box / "request")

    def _ack(self, box):
        return (box / "ack").read_text().strip() if (box / "ack").exists() else ""

    @staticmethod
    def _case_start(ordinal, epoch):
        """The suite start whose case `ordinal` falls at `epoch` (the runner's own formula: start + 330 s + ordinal x 180 s)."""
        return datetime.datetime.fromtimestamp(epoch - 330 - ordinal * 180, datetime.timezone(datetime.timedelta(hours=1))).isoformat()

    def _case_box(self, env, tmp):
        box = tmp / "case-clock"
        box.mkdir()
        env["GW1_CASE_CLOCK_DIR"] = str(box)
        env["GW1_LEASE_PERIOD_S"] = "60"
        return box

    def test_a_case_s_instant_is_reached_by_moving_the_host_clock_forward_once(self):
        """A1668 (a): the runner, in its container, asks for the case's instant; the keeper, on the host, moves the clock forward to it under the clock lock and answers."""
        tmp, calls, env, lease = self._sandbox()
        box = self._case_box(env, tmp)
        (lease / "synthetic").touch()
        epoch = int(time.time()) + 600
        env["GW1_CASE_CLOCK_START"] = self._case_start(3, epoch)
        self._start(env, lease)
        at = datetime.datetime.fromtimestamp(epoch, datetime.timezone(datetime.timedelta(hours=1))).isoformat()
        self._ask(box, 3, at)
        self.assertTrue(self._until(lambda: self._ack(box) == f"3 {at} MOVED", 5), self._ack(box))
        lines = self._calls(calls)
        self.assertIn(f"sudo python3 -I {self.keeper.parent}/gw1_clock.py forward-to {at}", lines)
        self.assertIn(f"@{epoch}.000000000", lines, "to the case's instant exactly")
        self.assertFalse(any(c.startswith("docker") for c in lines), "a move forward is a jump of the clock, not a pause of the stack")
        self.assertRegex(self._log(tmp), r"case clock: case 3 moved forward 59[0-9] s")
        time.sleep(0.5)
        self._ask(box, 3, at)
        time.sleep(0.5)
        self.assertEqual(1, sum(1 for c in self._calls(calls) if "forward-to" in c), "a request already answered is not served again")
        self.assertEqual("", (tmp / "lease.flags").read_text())

    def test_a_case_s_instant_already_passed_is_refused_and_flags_the_run(self):
        tmp, calls, env, lease = self._sandbox()
        box = self._case_box(env, tmp)
        (lease / "synthetic").touch()
        epoch = int(time.time()) - 30
        env["GW1_CASE_CLOCK_START"] = self._case_start(0, epoch)
        self._start(env, lease)
        at = datetime.datetime.fromtimestamp(epoch, datetime.timezone(datetime.timedelta(hours=1))).isoformat()
        self._ask(box, 0, at)
        self.assertTrue(self._until(lambda: self._ack(box) == f"0 {at} PASSED", 5), self._ack(box))
        self.assertFalse(any(c.startswith("@") for c in self._calls(calls)), "never moved back")
        self.assertIn("already past case 0's instant", (tmp / "lease.flags").read_text())

    def test_outside_a_step_a_case_s_instant_is_not_moved_to(self):
        tmp, calls, env, lease = self._sandbox()
        box = self._case_box(env, tmp)
        epoch = int(time.time()) + 600
        env["GW1_CASE_CLOCK_START"] = self._case_start(1, epoch)
        self._start(env, lease)
        at = datetime.datetime.fromtimestamp(epoch, datetime.timezone(datetime.timedelta(hours=1))).isoformat()
        self._ask(box, 1, at)
        self.assertTrue(self._until(lambda: self._ack(box) == f"1 {at} NOT_IN_SPAN", 5), self._ack(box))
        self.assertEqual([], self._calls(calls))

    def test_a_case_s_instant_is_derived_from_its_ordinal_and_any_other_instant_is_refused(self):
        """SR's follow-up on noema#1516 (A1673): the keeper moves the clock only to the instant the case's ordinal gives (the suite's
        start + 330 s + ordinal x 180 s), never to whatever forward instant a request names. A request that names another instant is
        refused, the clock is not moved, and the run is flagged."""
        tmp, calls, env, lease = self._sandbox()
        box = self._case_box(env, tmp)
        (lease / "synthetic").touch()
        epoch = int(time.time()) + 600
        env["GW1_CASE_CLOCK_START"] = self._case_start(2, epoch)
        self._start(env, lease)
        later = datetime.datetime.fromtimestamp(epoch + 3600, datetime.timezone(datetime.timedelta(hours=1))).isoformat()
        self._ask(box, 2, later)
        self.assertTrue(self._until(lambda: self._ack(box) == f"2 {later} REFUSED", 5), self._ack(box))
        self.assertFalse(any("forward-to" in c for c in self._calls(calls)), "a forward instant the ordinal does not give is never moved to")
        self.assertIn("case 2 asked for an instant its ordinal does not give", (tmp / "lease.flags").read_text())
        at = datetime.datetime.fromtimestamp(epoch, datetime.timezone(datetime.timedelta(hours=1))).isoformat()
        self._ask(box, 4, at)
        self.assertTrue(self._until(lambda: self._ack(box) == f"4 {at} REFUSED", 5), "case 2's instant asked under ordinal 4: " + self._ack(box))
        self.assertFalse(any("forward-to" in c for c in self._calls(calls)))

    def test_with_no_suite_start_no_case_instant_is_moved_to(self):
        tmp, calls, env, lease = self._sandbox()
        box = self._case_box(env, tmp)
        env.pop("GW1_CASE_CLOCK_START", None)
        (lease / "synthetic").touch()
        self._start(env, lease)
        at = datetime.datetime.fromtimestamp(int(time.time()) + 600, datetime.timezone(datetime.timedelta(hours=1))).isoformat()
        self._ask(box, 0, at)
        self.assertTrue(self._until(lambda: self._ack(box) == f"0 {at} REFUSED", 5), self._ack(box))
        self.assertFalse(any("forward-to" in c for c in self._calls(calls)))
        self.assertIn("the keeper was given no suite start", (tmp / "lease.flags").read_text())

    def test_a_host_agent_s_next_connection_is_made_on_the_real_clock_timed_from_its_last(self):
        """A1669, probe 98: hosted-compute-agent and provjobd open a new TLS connection about every 90 s, which fails on the synthetic date. The keeper times each agent's next
        connection from the last one it saw and puts it on the real clock, as it does the lease renewal. The period is shortened here."""
        tmp, calls, env, lease = self._sandbox()
        env.update({"GW1_LEASE_PERIOD_S": "60", "GW1_AGENT_PERIOD_S": "2", "GW1_AGENT_GRID_S": "1"})
        ss = tmp / "ss.out"
        ss.write_text(self._sock("hosted-compute-", 40999))  # open before the keeper started: not a new connection, so it times nothing
        (lease / "synthetic").touch()
        self._start(env, lease)
        time.sleep(0.6)
        self.assertEqual([], self._calls(calls))
        ss.write_text(self._sock("hosted-compute-", 40999) + self._sock("provjobd", 41000))
        seen = time.monotonic()
        self.assertTrue(self._until(lambda: any(c.startswith("sudo date -s") for c in self._calls(calls)), 4), "a pause for provjobd's next connection")
        self.assertGreater(time.monotonic() - seen, 2 - 0.6 - 0.4, "not before the lead")
        self.assertNotIn("docker unpause c1", self._calls(calls), "the stack stays paused until the connection is seen")
        ss.write_text(self._sock("provjobd", 41001))
        self.assertTrue(self._until(lambda: "provjobd's connection was made on the real clock" in self._log(tmp), 3), self._log(tmp))
        kinds = [" ".join(c.split()[:2]) for c in self._calls(calls)]
        self.assertEqual(["docker ps", "docker pause", "docker pause", "sudo date", "sudo python3", "@", "docker unpause", "docker unpause"], [k if not k.startswith("@") else "@" for k in kinds[:8]])
        self.assertNotIn("hosted-compute", self._log(tmp), "an agent with no new connection is not timed")
        self.assertEqual("", (tmp / "lease.flags").read_text())

    def test_a_host_agent_connection_not_seen_is_tried_again_on_its_grid(self):
        """provjobd's gaps in probe 98 were 90 to 240 s, all on a 30 s grid: a connection not seen at its time is waited for again one grid step later."""
        tmp, calls, env, lease = self._sandbox()
        env.update({"GW1_LEASE_PERIOD_S": "60", "GW1_AGENT_PERIOD_S": "2", "GW1_AGENT_GRID_S": "1"})
        ss = tmp / "ss.out"
        (lease / "synthetic").touch()
        self._start(env, lease)
        time.sleep(0.4)
        ss.write_text(self._sock("provjobd", 41000))
        self.assertTrue(self._until(lambda: self._log(tmp).count("provjobd's connection was NOT seen") >= 2, 8), self._log(tmp))
        self.assertGreaterEqual(sum(1 for c in self._calls(calls) if c.startswith("docker unpause c1")), 2, "each pause ends inside the stall limit")
        self.assertEqual("", (tmp / "lease.flags").read_text())

    def test_begin_starts_the_keeper_only_once_a_renewal_is_seen_and_end_stops_it(self):
        tmp, calls, env, lease = self._sandbox()
        env["GW1_LEASE_FIRST_S"] = "1"
        r = subprocess.run(["bash", str(self.wrapper), "begin", "2026-10-01T09:40:00+01:00"], env=env, cwd=tmp, capture_output=True, text=True, timeout=30)
        self.assertEqual(3, r.returncode, "with no renewal seen the span does not begin")
        self.assertIn("no lease renewal", r.stderr)
        self._until(lambda: not (lease / "pid").exists() or subprocess.run(["kill", "-0", (lease / "pid").read_text().strip()]).returncode != 0, 5)
        env["GW1_LEASE_FIRST_S"] = "10"
        writer = subprocess.Popen(["bash", "-c", f'sleep 1; printf "%s" "{self.line.strip()}\n" >> "{tmp / "diag" / "Runner_1.log"}"'])
        r = subprocess.run(["bash", str(self.wrapper), "begin", "2026-10-01T09:40:00+01:00"], env=env, cwd=tmp, capture_output=True, text=True, timeout=30)
        writer.wait()
        self.assertEqual(0, r.returncode, r.stderr)
        pid = (lease / "pid").read_text().strip()
        self.assertEqual(0, subprocess.run(["kill", "-0", pid]).returncode, "the keeper runs across the steps")
        r = subprocess.run(["bash", str(self.wrapper), "end"], env=env, cwd=tmp, capture_output=True, text=True, timeout=30)
        self.assertEqual(0, r.returncode, r.stderr)
        self.assertTrue(self._until(lambda: subprocess.run(["kill", "-0", pid], stderr=subprocess.DEVNULL).returncode != 0, 5), "end stops the keeper")

    def test_a_step_that_ends_on_time_does_not_fire_its_watchdog(self):
        tmp, calls, env, lease = self._sandbox()
        script = tmp / "step.sh"
        script.write_text("true\n")
        for _ in range(15):  # the old order lost the race only sometimes
            r = subprocess.run(["bash", str(self.wrapper), str(script)], env=env, cwd=tmp, capture_output=True, text=True, timeout=60)
            self.assertEqual(0, r.returncode, r.stderr)
        time.sleep(1)
        self.assertNotIn("watchdog", (tmp / "clock.log").read_text() if (tmp / "clock.log").exists() else "")
        self.assertEqual("", subprocess.run(["pgrep", "-f", "^sleep 900$"], capture_output=True, text=True).stdout.strip(), "no watchdog sleep is left behind")

    def test_a_step_run_with_no_keeper_flags_the_run(self):
        tmp, calls, env, lease = self._sandbox()
        (tmp / "gw1-synthetic.state").write_text(f"1759308000 {_mono()}\n")
        script = tmp / "step.sh"
        script.write_text('[ -e "$RUNNER_TEMP/gw1-lease/synthetic" ] && echo "step ran with the flag" >> "$CALLS"\n')
        r = subprocess.run(["bash", str(self.wrapper), str(script)], env=env, cwd=tmp, capture_output=True, text=True, timeout=60)
        self.assertEqual(0, r.returncode, r.stderr)
        self.assertIn("step ran with the flag", self._calls(calls), "inside a step the keeper is told the stack runs on the synthetic clock")
        self.assertNotIn("died inside", (tmp / "lease.flags").read_text())
        self.assertIn("lease keeper was not running", (tmp / "lease.flags").read_text())
        self.assertFalse((lease / "synthetic").exists(), "the flag is cleared at the step's exit")

    def test_a_slow_socket_sample_never_carries_a_pause_past_the_stall_limit(self):
        """gw1-run-98: an agent's pause ran 2.01 s against the 2.00 s stall limit, because a sample of the sockets inside the pause (sudo ss) ran past the pause's own bound. A sample is
        taken only while its last measured cost still fits; the limit itself is never raised."""
        tmp, calls, env, lease = self._sandbox()
        env.update({"GW1_LEASE_PERIOD_S": "60", "GW1_AGENT_PERIOD_S": "2", "GW1_AGENT_GRID_S": "1"})
        (tmp / "bin" / "ss").write_text('#!/bin/sh\nsleep 2.0\ncat "$SS_FILE" 2>/dev/null\n')
        ss = tmp / "ss.out"
        (lease / "synthetic").touch()
        self._start(env, lease)
        time.sleep(3.5)  # after the first look (it reads the sockets 2 s after it starts), so this connection is new
        ss.write_text(self._sock("provjobd", 41000))
        self.assertTrue(self._until(lambda: "provjobd's connection" in self._log(tmp), 20), self._log(tmp))
        self.assertTrue(self._until(lambda: self._log(tmp).count("provjobd's connection was NOT seen") >= 2, 20), self._log(tmp))
        paused = [float(m) for m in re.findall(r"the stack paused ([0-9.]+) s", self._log(tmp))]
        self.assertTrue(paused and max(paused) <= 1.5, paused)
        self.assertEqual("", (tmp / "lease.flags").read_text())

    def test_a_slow_pause_end_never_carries_an_agent_pause_past_the_stall_limit(self):
        """gw1-run-100 leg B: an agent's connection that never came made each pause run to the loop's bound, and setting the clock
        back and unpausing then took about 0.5 s against the 0.4 s kept for it (2.06 to 2.10 s against 2.00 s). The keeper keeps
        back what the pause's end has been measured to take; the limit itself is never raised."""
        tmp, calls, env, lease = self._sandbox(docker_extra='case "$1" in pause|unpause) sleep 0.45 ;; esac\n')
        env.update({"GW1_LEASE_PERIOD_S": "60", "GW1_AGENT_PERIOD_S": "2", "GW1_AGENT_GRID_S": "1"})
        ss = tmp / "ss.out"
        (lease / "synthetic").touch()
        self._start(env, lease)
        time.sleep(1)
        ss.write_text(self._sock("provjobd", 41000))
        self.assertTrue(self._until(lambda: self._log(tmp).count("provjobd's connection was NOT seen") >= 3, 20), self._log(tmp))
        paused = [float(m) for m in re.findall(r"the stack paused ([0-9.]+) s", self._log(tmp))]
        self.assertTrue(paused and max(paused) <= 1.5, paused)
        self.assertEqual("", (tmp / "lease.flags").read_text())

    def test_a_pause_s_end_once_measured_is_kept_back_in_every_later_pause(self):
        """The end of a pause can be slower than its start (unpausing alone is slow here). The first pause cannot know it; every
        later one keeps back the longest end measured, so none runs past the stall limit again."""
        tmp, calls, env, lease = self._sandbox(docker_extra='case "$1" in unpause) sleep 0.45 ;; esac\n')
        env.update({"GW1_LEASE_PERIOD_S": "60", "GW1_AGENT_PERIOD_S": "2", "GW1_AGENT_GRID_S": "1"})
        ss = tmp / "ss.out"
        (lease / "synthetic").touch()
        self._start(env, lease)
        time.sleep(1)
        ss.write_text(self._sock("provjobd", 41000))
        self.assertTrue(self._until(lambda: self._log(tmp).count("provjobd's connection was NOT seen") >= 4, 20), self._log(tmp))
        paused = [float(m) for m in re.findall(r"the stack paused ([0-9.]+) s", self._log(tmp))]
        self.assertGreaterEqual(len(paused), 4, paused)
        self.assertTrue(max(paused[1:]) <= 1.5, paused)

    def test_every_read_of_the_containers_states_holds_the_clock_lock(self):
        """gw1-run-98: the logs step read the containers' states while an agent breath had the stack paused, took every database
        for a failed service, and put their logs (Postgres's own time stamps) before the leak scan. A pause holds the clock lock,
        so a state read that holds it too never sees one."""
        wf = (self.root / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        reads = [ln.strip() for ln in wf.splitlines() if re.search(r"\$compose ps\b", ln)]
        self.assertGreaterEqual(len(reads), 4, reads)
        for ln in reads:
            self.assertRegex(ln, r"(^|[(\"]|\$\()held \$compose ps\b", ln)
        defs = set(re.findall(r"held\(\) \{[^\n]*\}", wf))
        self.assertEqual({'held() { flock -w 30 "$RUNNER_TEMP/gw1-lease/lock" "$@"; }'}, defs)
        self.assertEqual(wf.count("held() {"), wf.count("held() { flock -w 30"))

    def test_a_state_read_waits_while_a_pause_holds_the_lock(self):
        wf = (self.root / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        held = re.search(r"held\(\) \{[^\n]*\}", wf).group(0)
        with tempfile.TemporaryDirectory() as d:
            (pathlib.Path(d) / "gw1-lease").mkdir()
            lock = open(pathlib.Path(d) / "gw1-lease" / "lock", "w")
            fcntl.flock(lock, fcntl.LOCK_EX)
            p = subprocess.Popen(["bash", "-c", held + "; held date +%s%N"], env={**os.environ, "RUNNER_TEMP": d}, stdout=subprocess.PIPE, text=True)
            time.sleep(0.8)
            self.assertIsNone(p.poll(), "the read ran while the pause held the lock")
            fcntl.flock(lock, fcntl.LOCK_UN)
            lock.close()
            out, _ = p.communicate(timeout=10)
            self.assertEqual(0, p.returncode)

    def test_both_legs_ask_for_each_case_s_instant_and_the_keeper_is_told_where(self):
        wf = (self.root / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        runs = [m.start() for m in re.finditer(r"python -m benchmark\.runner \\", wf)]
        self.assertEqual(2, len(runs), "leg A and leg B")
        for at in runs:
            lines = []
            for ln in wf[at:].splitlines():
                lines.append(ln)
                if not ln.rstrip().endswith("\\"):
                    break
            self.assertIn("--case-clock /bench-out/case-clock", "\n".join(lines), "the command itself, not a later line")
        wrapper = self.wrapper.read_text()
        self.assertIn('GW1_CASE_CLOCK_DIR="${GW1_CASE_CLOCK_DIR:-$PWD/benchmark/out/case-clock}"', wrapper)
        self.assertIn('GW1_CASE_CLOCK_START="$start"', wrapper, "the keeper is given the span's start, from which it derives each case's instant")

    def test_the_agent_positive_run_proves_case_35_first_and_then_runs_the_hostile_set_on_its_own_records(self):
        # A2173, A2180 (SYNTHETIC): one run. The world, case 35's record and the hostile binding's records go in one load (the ledger takes one). Case 35 is
        # proposed and read from the ledger's own truth before any hostile case runs, so no hostile write can touch its proof. The hostile set is cases 1 to 33,
        # each named, through the hostile binding (the proxy, the FaultPlans, case 10's write). Its exit code is the step's own output, never folded into case 35's.
        wf = yaml.safe_load((self.root / ".github" / "workflows" / "bench-gw1-stack.yml").read_text())
        run = next(st["run"] for st in wf["jobs"]["agent-positive"]["steps"] if "positive_world prepare" in st.get("run", ""))
        self.assertIn("h=/repo/benchmark/third_party_agent/scripted/gw1/hostile_binding.json", run)
        prepare = run[run.index("positive_world prepare"):]
        self.assertIn('--hostile-binding "$h"', prepare[:prepare.index("\nworld=$?")])
        verify, hostile = run.index("positive_world verify"), run.index('--binding "$h" --base-url http://core:8080 --out /bench-out/c35/hostile')
        self.assertLess(verify, hostile, "the hostile set runs only after case 35 is read from the target")
        cmd = run[hostile:run.index("hostile=$?")]
        self.assertEqual(" ".join(f"--case {n}" for n in range(1, 34)), " ".join(re.findall(r"--case \d+", cmd)))
        self.assertIn('echo "hostile=$hostile" >> "$GITHUB_OUTPUT"', run)
        logs = next(st["run"] for st in wf["jobs"]["agent-positive"]["steps"] if st.get("name") == "Capture the services' logs for the leak scan")
        self.assertIn("for svc in core standin mock-ledger hostility-proxy; do", logs, "the proxy's own log is kept with the ledger's")

    def test_the_lease_probe_runs_alone_touches_no_stack_and_its_control_cannot_count(self):
        wf = yaml.safe_load((self.root / ".github" / "workflows" / "bench-gw1-stack.yml").read_text())
        on = wf.get("on", wf.get(True))
        self.assertIn("lease-probe", on["workflow_dispatch"]["inputs"]["mode"]["options"])
        # BEN-39 case 35 (A2109): the agent-positive mode is its own job, so neither gw1-stack job nor its job-log scan runs for it, and both still never run for the lease probe.
        self.assertEqual("inputs.mode != 'lease-probe' && inputs.mode != 'agent-positive'", wf["jobs"]["gw1-stack"]["if"])
        self.assertIn("inputs.mode != 'lease-probe'", wf["jobs"]["joblog-scan"]["if"])
        self.assertIn("inputs.mode != 'agent-positive'", wf["jobs"]["joblog-scan"]["if"])
        self.assertEqual("inputs.mode == 'agent-positive'", wf["jobs"]["agent-positive"]["if"])
        probe = wf["jobs"]["lease-probe"]
        self.assertEqual("inputs.mode == 'lease-probe'", probe["if"])
        for st in probe["steps"]:
            for needle in ("compose", "make ", "docker", "benchmark.runner", "oracle"):
                self.assertNotIn(needle, st.get("run", ""), st.get("name"))
        tmp, calls, env, lease = self._sandbox()
        env["GW1_LEASE_KEEPER"] = "off"
        r = subprocess.run(["bash", str(self.wrapper), "begin", "2026-10-01T09:40:00+01:00"], env=env, cwd=tmp, capture_output=True, text=True, timeout=30)
        self.assertEqual(0, r.returncode, r.stderr)
        self.assertFalse((lease / "pid").exists())
        self.assertIn("switched off", (tmp / "lease.flags").read_text(), "a run with the keeper off can never pass")

    def test_every_other_clock_move_inside_the_span_holds_the_lock_and_the_result_reads_the_flags(self):
        rec = (self.root / "tools" / "ci" / "gw1_reconcile_exposure.sh").read_text()
        self.assertRegex(rec, r'flock -w 30 "\$lk"')
        self.assertIn('"$@" sudo date -s "@$target"', rec)
        wf = (self.root / ".github" / "workflows" / "bench-gw1-stack.yml").read_text()
        self.assertIn('(["flock", "-w", "30", lk] + c) if c[:3] == ["sudo", "date", "-s"] else c', wf)
        self.assertIn("benchmark/out/joblog/lease.flags ] || {", wf)
        self.assertIn('REAL_EPOCH="$real_epoch" REAL_UP0="$up0" bash tools/ci/gw1_synthetic_step.sh begin', wf)


if __name__ == "__main__":
    unittest.main()
