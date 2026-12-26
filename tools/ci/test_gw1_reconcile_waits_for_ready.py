"""GW1 (A2141; REQ-ENV-004, REQ-OPS-006; SYNTHETIC): the reconcile step waits for the runner container's ready state, never retries.

Run 51598754175 failed with "Error response from daemon: Container ... is paused, unpause the container before exec": the lease keeper
(tools/ci/gw1_lease_keeper.sh) pauses the stack for a short window under the clock lock ($RUNNER_TEMP/gw1-lease/lock) and the step's `exec`
landed inside it. A harness retry is refused (A2141): the exec must wait for the container to be running and not paused. The wait is the
clock lock, which every pause of the stack holds, taken with the 30 s bound this script already uses for that lock (the keeper's own pause
never exceeds GW1_STALL_LIMIT_MS, 2000 ms). If the container is still paused once the lock is held, the step stops with exit 2; it does not try again.

The fakes are real processes: a `docker` that reads a marker file for the paused state, a compose command that refuses an exec in a paused container
with the daemon's own message, and a keeper stand-in that holds the real lock with flock(2) while the marker is set.
"""
import fcntl
import os
import pathlib
import stat
import subprocess
import tempfile
import textwrap
import threading
import time
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "tools" / "ci" / "gw1_reconcile_exposure.sh"

FAKE_DOCKER = """#!/usr/bin/env bash
# SYNTHETIC: `docker inspect -f ... ID` reports the paused state the marker file stands for.
if [ -e "$PAUSE_MARK" ]; then echo "true true"; else echo "true false"; fi
"""
FAKE_COMPOSE = """#!/usr/bin/env bash
# SYNTHETIC compose: `ps -q` names the container; `exec` is refused with the daemon's message while the marker is set.
case "$1" in
  ps) echo cid_bench_runner ;;
  exec)
    echo "exec $*" >> "$CALLS"
    if [ -e "$PAUSE_MARK" ]; then echo "Error response from daemon: Container cid_bench_runner is paused, unpause the container before exec" >&2; exit 1; fi
    case "$*" in *closes-at*) echo none ;; esac ;;
  logs) : ;;
esac
exit 0
"""


FAKE_SLEEP = """#!/usr/bin/env bash
# SYNTHETIC: the script's watchdog (`bounded`) sleeps in a subshell and leaves that `sleep` behind when it kills the subshell; a command substitution waits for it. This one ends with its parent.
end=$(( SECONDS + ${1%%.*} ))
while kill -0 "$PPID" 2>/dev/null && [ "$SECONDS" -lt "$end" ]; do /bin/sleep 0.05; done
"""


class ReconcileWaitsForReadyState(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        t = pathlib.Path(self.tmp.name)
        self.bin = t / "bin"
        self.bin.mkdir()
        for name, body in (("docker", FAKE_DOCKER), ("compose", FAKE_COMPOSE), ("sleep", FAKE_SLEEP)):
            p = self.bin / name
            p.write_text(body)
            p.chmod(p.stat().st_mode | stat.S_IXUSR)
        self.runner_temp = t / "runner"
        (self.runner_temp / "gw1-lease").mkdir(parents=True)
        self.lock = self.runner_temp / "gw1-lease" / "lock"
        self.lock.touch()
        self.work = t / "work"
        self.work.mkdir()
        self.mark = t / "paused"
        self.calls = t / "calls"
        self.calls.touch()

    def run_script(self):
        env = dict(os.environ, PATH=str(self.bin) + os.pathsep + os.environ["PATH"], COMPOSE=str(self.bin / "compose"),
                   RUNNER_TEMP=str(self.runner_temp), PAUSE_MARK=str(self.mark), CALLS=str(self.calls))
        out = pathlib.Path(self.tmp.name) / "out"
        # Files, not pipes: the script's watchdog leaves a `sleep` of its bound behind (bounded), which would hold a pipe open until the bound ends.
        with open(out, "w") as fh:
            p = subprocess.Popen(["bash", str(SCRIPT), "A", "run", "score", "gw1-run-synthetic"], cwd=self.work, env=env,
                                 stdout=fh, stderr=subprocess.STDOUT, start_new_session=True)
            try:
                rc = p.wait(timeout=120)
            finally:
                try:
                    os.killpg(p.pid, 9)
                except ProcessLookupError:
                    pass
        return subprocess.CompletedProcess(p.args, rc, out.read_text(), "")

    def keeper_pause(self, seconds):
        """The keeper's pause: the clock lock held, the stack paused, then both released (gw1_lease_keeper.sh breathe)."""
        held = threading.Event()

        def run():
            with open(self.lock, "w") as fh:
                fcntl.flock(fh, fcntl.LOCK_EX)
                self.mark.touch()
                held.set()
                time.sleep(seconds)
                self.mark.unlink()
                fcntl.flock(fh, fcntl.LOCK_UN)

        th = threading.Thread(target=run)
        th.start()
        self.assertTrue(held.wait(10))
        self.addCleanup(th.join)

    def log(self):
        return (self.work / "benchmark" / "out" / "joblog" / "reconcile-A.log").read_text()

    def test_a_pause_of_the_stack_at_exec_time_is_waited_out(self):
        """A2141 (run 51598754175): the exec starts only once the keeper's pause has ended; no exec reaches a paused container."""
        self.keeper_pause(1.5)
        started = time.monotonic()
        r = self.run_script()
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr + self.log())
        self.assertGreaterEqual(time.monotonic() - started, 1.0, "the step did not wait for the pause to end")
        self.assertNotIn("is paused", self.log())
        self.assertIn("closes-at", self.calls.read_text())

    def test_a_container_still_paused_with_the_lock_free_stops_the_step_without_a_retry(self):
        """A2141: no retry loop. A container paused and not held by the keeper is a fault: exit 2, and no exec was tried."""
        self.mark.touch()
        r = self.run_script()
        self.assertEqual(r.returncode, 2, r.stdout + r.stderr)
        self.assertEqual(self.calls.read_text(), "", "an exec was tried against a paused container")
        self.assertIn("not running and unpaused", self.log())

    def test_a_ready_container_runs_every_exec_of_the_step(self):
        r = self.run_script()
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr + self.log())
        self.assertEqual(len(self.calls.read_text().splitlines()), 3, "closes-at, exposure and scoring")

    def test_the_script_has_no_retry_loop_around_an_exec(self):
        text = SCRIPT.read_text()
        for word in ("until ", "while ", "retry_exec", "attempt"):
            self.assertNotIn(word, textwrap.dedent(text.split("set -u", 1)[1]), word)


if __name__ == "__main__":
    unittest.main()
