"""The G1 leak scan with a planted canary (tools/ci/g1_leakscan.py; SR criterion 8 on noema#436): a clean set passes only after the scanner proved it can see; a leak, a digit run of
5 or more and the canary itself in an artifact each fail; a blind scanner, or a scan that looked at nothing, is NOT RUN and never a pass."""
import io
import re
import subprocess
import sys
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import g1_leakscan  # noqa: E402


def run(args: list[str]) -> tuple[int, str]:
    out = io.StringIO()
    with redirect_stdout(out):
        code = g1_leakscan.main(args)
    return code, out.getvalue()


class G1Leakscan(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        self.art = self.root / "artifacts"
        self.art.mkdir()
        (self.art / "run.log").write_text("case completed in 1234 ms with status OK\n", encoding="utf-8")
        self.work = self.root / "work"

    def tearDown(self) -> None:
        self.tmp.cleanup()

    def test_a_clean_set_passes_after_the_scanner_proved_it_can_see(self) -> None:
        code, text = run(["--workdir", str(self.work), str(self.art)])
        self.assertEqual(code, 0, text)
        self.assertIn("every planted kind was found", text)
        for kind in ("canary", "account_number", "card_number", "named_secret_value", "jwt", "bearer_token"):
            self.assertIn(kind, text)

    def test_the_job_log_mode_ignores_runner_digits_but_proves_and_applies_every_other_rule(self) -> None:
        # SR's condition 2 on noema#730: the job log holds the runner's own digits (image version, run id, byte counts), which the digit-run rule cannot be applied to. Every other rule
        # still is, and the probe plants only the kinds that remain: a canary, an api_key value, a JWT-shaped value and a bearer token (no account or card number).
        (self.art / "joblog.log").write_text("Version: 20251105.1.0 run 44318438906 pulled 123456789 bytes\n", encoding="utf-8")
        code, text = run(["--workdir", str(self.work), str(self.art)])
        self.assertEqual(code, 1, text)  # the default scan refuses the runner's digits
        code, text = run(["--no-digit-rule", "--workdir", str(self.root / "w2"), str(self.art)])
        self.assertEqual(code, 0, text)
        self.assertIn("every planted kind was found (canary, card_number, named_secret_value, jwt, bearer_token)", text)
        self.assertNotIn("account_number", text)
        (self.art / "card.log").write_text("paid with " + "4111" + "1111" + "1111" + "1111" + "\n", encoding="utf-8")  # a Luhn-valid card in the public job log is still a finding
        self.assertEqual(run(["--no-digit-rule", "--workdir", str(self.root / "w4"), str(self.art)])[0], 1)
        (self.art / "card.log").unlink()
        (self.art / "leak.log").write_text("api_key=" + "ab12cd34ef56ab12cd34" + "\n", encoding="utf-8")
        self.assertEqual(run(["--no-digit-rule", "--workdir", str(self.root / "w3"), str(self.art)])[0], 1)

    def test_a_scanner_with_a_broken_rule_is_not_run_in_the_job_log_mode_too(self) -> None:
        real = HERE / "leakscan.py"
        for kind in ("canary", "card_number", "named_secret_value", "jwt", "bearer_token"):
            with self.subTest(kind):
                wrapper = self.root / f"nodigit_broken_{kind}.py"
                wrapper.write_text(
                    "import subprocess, sys\n"
                    f"r = subprocess.run([sys.executable, '-I', {str(real)!r}, *sys.argv[1:]], capture_output=True, text=True)\n"
                    f"print(chr(10).join(l for l in (r.stdout + r.stderr).splitlines() if {kind!r} not in l))\n"
                    "sys.exit(r.returncode)\n", encoding="utf-8")
                code, text = run(["--no-digit-rule", "--scanner", str(wrapper), "--workdir", str(self.root / f"nd_{kind}"), str(self.art)])
                self.assertEqual(code, 3, text)

    def test_the_canary_is_one_fixed_synthetic_value_built_from_split_literals_and_its_hash_is_pinned(self) -> None:
        # A354: the planted canary is pinned. A fixed value means every run looks for the same thing and a change of it is a visible diff; its SHA-256 is asserted here, so it cannot drift
        # silently. It is written as split literals so the source file is not itself a finding for the scanner, and the scan reports the KIND (canary) and never echoes the value.
        import hashlib
        value = g1_leakscan.CANARY
        self.assertEqual(hashlib.sha256(value.encode("utf-8")).hexdigest(), "c12514abd44bb4a4813641dea880805a560379678110039c14f6eb2fe493aa19")
        self.assertTrue(value.startswith("CANARY-"))
        self.assertNotIn(value, (HERE / "g1_leakscan.py").read_text(encoding="utf-8"), "the value is spelled out in one piece in the source")
        self.assertEqual(g1_leakscan.planted_values(value)["canary"].count(value), 1)
        code, text = run(["--workdir", str(self.work), str(self.art)])
        self.assertEqual(code, 0, text)
        self.assertNotIn(value, text)
        (self.art / "leak.log").write_text("the value " + value + " leaked" + chr(10), encoding="utf-8")
        code, text = run(["--workdir", str(self.root / "w9"), str(self.art)])
        self.assertEqual(code, 1, text)
        self.assertIn("canary", text)
        self.assertNotIn(value, text)

    def test_a_digit_run_of_five_or_more_fails(self) -> None:
        (self.art / "b.log").write_text("amount 123456 here\n", encoding="utf-8")
        code, text = run(["--workdir", str(self.work), str(self.art)])
        self.assertEqual(code, 1, text)
        self.assertIn("digit_run", text)

    def test_the_allow_file_lets_only_the_named_integer_fields_through(self) -> None:
        allow = HERE / "g1_leakscan.allow"
        fields = ['{', '  "seed": 20261103,', '  "cost_usd_micros": 326693,', '  "latency_ms": 12345', '}', '']
        (self.art / "evidence.json").write_text("\n".join(fields), encoding="utf-8")
        self.assertEqual(run(["--allow", str(allow), "--workdir", str(self.work), str(self.art)])[0], 0)
        self.assertEqual(run(["--workdir", str(self.root / "w2"), str(self.art)])[0], 1, "without the allow file the same fields are findings")
        (self.art / "other.json").write_text("\n".join(['{', '  "account_number": 1234567890', '}', '']), encoding="utf-8")
        code, text = run(["--allow", str(allow), "--workdir", str(self.root / "w3"), str(self.art)])
        self.assertEqual(code, 1, text)
        self.assertIn("account_number", text)  # a run of exactly 10 digits is reported as an account number

    def test_the_reconstructions_integer_money_members_are_allowed_and_a_look_alike_is_not(self) -> None:  # A1405 (Architect, relayed), A1463: the Record's own exposure members, by key name and shape only
        allow = HERE / "g1_leakscan.allow"
        ok = ['{', '  "used_magnitude": 1234567,', '  "limit_magnitude": 100000000,', '  "magnitude": 654321', '}', '']
        (self.art / "reconstructions.json").write_text("\n".join(ok), encoding="utf-8")
        self.assertEqual(run(["--allow", str(allow), "--workdir", str(self.work), str(self.art)])[0], 0)
        self.assertEqual(run(["--workdir", str(self.root / "w2"), str(self.art)])[0], 1, "without the allow file the same members are findings")
        for bad in ('  "note": 1234567,', '  "magnitude": "1234567",', '  "magnitude": 1234567890,', '  "magnitude": 1234567, "x": 1', '  "magnitude": 123456.5,'):
            (self.art / "reconstructions.json").write_text("{\n" + bad + "\n}\n", encoding="utf-8")
            self.assertEqual(run(["--allow", str(allow), "--workdir", str(self.root / "w3"), str(self.art)])[0], 1, bad)

    def test_only_the_members_a_committed_emitter_needs_are_allowed_at_most_eight(self) -> None:  # A1463 (A1426 ruled eight): the three exposure members of the served Record events
        allow = HERE / "g1_leakscan.allow"
        members = {m for line in allow.read_text(encoding="utf-8").splitlines() if "magnitude" in line for m in re.findall(r"\(([a-z_|]+)\)", line)[0].split("|")}
        self.assertEqual(members, {"used_magnitude", "limit_magnitude", "magnitude"})
        self.assertLessEqual(len(members), 8)
        for name in ("amount_minor", "amount", "wanted_minor", "candidate_minor", "min_minor", "max_minor", "minor", "magnitude_bound"):
            (self.art / "reconstructions.json").write_text("{\n" + f'  "{name}": 654321' + "\n}\n", encoding="utf-8")
            self.assertEqual(run(["--allow", str(allow), "--workdir", str(self.root / "w4"), str(self.art)])[0], 1, name)

    def test_a_full_match_ranking_score_is_allowed_for_its_three_keys_and_nothing_wider(self) -> None:  # A1479 (A154 amended): top_bp, second_bp and margin_bp may be 10000 in the served Record
        allow = HERE / "g1_leakscan.allow"
        ok = ['{', '  "top_bp": 10000,', '  "second_bp": 10000,', '  "margin_bp": 10000', '}', '']
        (self.art / "reconstructions.json").write_text("\n".join(ok), encoding="utf-8")
        self.assertEqual(run(["--allow", str(allow), "--workdir", str(self.work), str(self.art)])[0], 0)
        self.assertEqual(run(["--workdir", str(self.root / "w2"), str(self.art)])[0], 1, "without the allow file the same scores are findings")
        for bad in ('  "top_bp": 10001,', '  "top_bp": 100000,', '  "attempt": 10000,', '  "slot_epoch": 10000,', '  "top_bp_x": 10000,', '  "top_bp": "10000",', '  "top_bp": 10000, "x": 1', '  "top_bp": 10000.5,', '  x "top_bp": 10000,'):
            (self.art / "reconstructions.json").write_text("{\n" + bad + "\n}\n", encoding="utf-8")
            self.assertEqual(run(["--allow", str(allow), "--workdir", str(self.root / "w3"), str(self.art)])[0], 1, bad)

    def test_the_case_generators_own_summary_line_is_allowed_and_a_look_alike_is_not(self) -> None:  # Codex P1 on noema#727: the seed it prints is a digit run in the job log
        allow = HERE / "g1_leakscan.allow"
        line = "noema-casegen 1.3.3 seed 20261020: 118 cases written to /tmp/bench-out/cases (manifest sha256:" + "ab12" * 16 + ")"
        (self.art / "generate.log").write_text(line + "\n", encoding="utf-8")
        self.assertEqual(run(["--allow", str(allow), "--workdir", str(self.work), str(self.art)])[0], 0)
        self.assertEqual(run(["--workdir", str(self.root / "w2"), str(self.art)])[0], 1, "without the allow file the line is a finding")
        for bad in (line + " account 1234567890", "x " + line, line.replace("seed 20261020", "seed 20261020123456"), line.replace("noema-casegen", "other-tool")):
            (self.art / "generate.log").write_text(bad + "\n", encoding="utf-8")
            self.assertEqual(run(["--allow", str(allow), "--workdir", str(self.root / "w3"), str(self.art)])[0], 1, bad)

    def test_the_canary_in_an_artifact_fails_and_is_never_printed(self) -> None:
        # The canary is made inside the run, so the artifact cannot carry it by accident; plant it the way a leak would: by reading it from the work directory after the probe.
        real_scan = g1_leakscan.scan

        def leaking(scanner: Path, canary_file: Path, paths: list[Path], allow: Path | None = None, digits: bool = True) -> tuple[int, str]:
            if paths == [self.art.resolve()]:
                (self.art / "leak.log").write_text(canary_file.read_text(encoding="utf-8"), encoding="utf-8")
            return real_scan(scanner, canary_file, paths, allow, digits)

        g1_leakscan.scan = leaking
        try:
            code, text = run(["--workdir", str(self.work), str(self.art)])
        finally:
            g1_leakscan.scan = real_scan
        self.assertEqual(code, 1, text)
        self.assertNotRegex(text, r"CANARY-[0-9a-f]{24}")

    def test_a_blind_scanner_is_not_run_and_never_clean(self) -> None:
        blind = self.root / "blind.py"
        blind.write_text("import sys\nprint('leakscan OK: scanned 1 files, 1 lines')\nsys.exit(0)\n", encoding="utf-8")
        code, text = run(["--scanner", str(blind), "--workdir", str(self.work), str(self.art)])
        self.assertEqual(code, 3, text)
        self.assertIn("NOT RUN", text)

    def test_a_scanner_with_one_broken_rule_is_not_run(self) -> None:
        # Security Reviewer's condition on noema#591: a canary alone proves the scanner runs, not that its rules work. Each wrapper is the real scanner with the findings of ONE kind
        # removed from its output, as if that rule were broken; the probe must refuse it.
        real = HERE / "leakscan.py"
        for kind in ("canary", "account_number", "card_number", "named_secret_value", "jwt", "bearer_token"):
            with self.subTest(kind):
                wrapper = self.root / f"broken_{kind}.py"
                wrapper.write_text(
                    "import subprocess, sys\n"
                    f"r = subprocess.run([sys.executable, '-I', {str(real)!r}, *sys.argv[1:]], capture_output=True, text=True)\n"
                    f"print(chr(10).join(l for l in (r.stdout + r.stderr).splitlines() if {kind!r} not in l))\n"
                    "sys.exit(r.returncode)\n", encoding="utf-8")
                code, text = run(["--scanner", str(wrapper), "--workdir", str(self.root / f"w_{kind}"), str(self.art)])
                self.assertEqual(code, 3, text)
                self.assertIn(kind, text.split("not reported:")[1])

    def test_a_scanner_that_names_another_kind_for_a_planted_file_is_not_run(self) -> None:
        # Codex P2 on noema#591: the kind is read from the finding, not from the file name. The wrapper keeps every finding but renames ONE kind to digit_run, as a scanner that lost that
        # rule (and still saw the digits) would; the file name still contains the kind, and the probe must refuse it all the same.
        real = HERE / "leakscan.py"
        for kind in ("account_number", "card_number", "named_secret_value", "jwt", "bearer_token"):
            with self.subTest(kind):
                wrapper = self.root / f"renamed_{kind}.py"
                wrapper.write_text(
                    "import subprocess, sys\n"
                    f"r = subprocess.run([sys.executable, '-I', {str(real)!r}, *sys.argv[1:]], capture_output=True, text=True)\n"
                    f"print((r.stdout + r.stderr).replace(': {kind} (length', ': digit_run (length'))\n"
                    "sys.exit(r.returncode)\n", encoding="utf-8")
                code, text = run(["--scanner", str(wrapper), "--workdir", str(self.root / f"r_{kind}"), str(self.art)])
                self.assertEqual(code, 3, text)
                self.assertIn(kind, text.split("not reported:")[1])

    def test_the_planted_values_are_fresh_and_of_the_right_shape(self) -> None:
        a, b = g1_leakscan.planted_values("CANARY-x"), g1_leakscan.planted_values("CANARY-x")
        self.assertNotEqual(a, b)
        self.assertRegex(a["account_number"], r"\d{10}$")
        digits = a["card_number"].split()[-1]
        self.assertEqual(len(digits), 16)
        total = sum(sum(divmod(int(c) * 2, 10)) if i % 2 == 1 else int(c) for i, c in enumerate(reversed(digits)))
        self.assertEqual(total % 10, 0, "a Luhn-valid number")

    def test_a_scanner_that_fails_without_naming_a_canary_is_not_run(self) -> None:
        noisy = self.root / "noisy.py"
        noisy.write_text("import sys\nprint('leakscan FAIL: something')\nsys.exit(1)\n", encoding="utf-8")
        self.assertEqual(run(["--scanner", str(noisy), "--workdir", str(self.work), str(self.art)])[0], 3)

    def test_a_scan_that_looked_at_nothing_is_not_run(self) -> None:
        empty = self.root / "empty"
        empty.mkdir()
        code, text = run(["--workdir", str(self.work), str(empty)])
        self.assertEqual(code, 3, text)

    def test_a_missing_path_and_a_work_directory_inside_a_scanned_path_are_refused(self) -> None:
        self.assertEqual(run([str(self.root / "nope")])[0], 2)
        self.assertEqual(run(["--workdir", str(self.art / "work"), str(self.art)])[0], 2)

    def test_the_command_line_runs(self) -> None:
        done = subprocess.run([sys.executable, "-I", str(HERE / "g1_leakscan.py"), str(self.art)], capture_output=True, text=True, check=False)
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)

    def test_a_clean_scan_writes_a_stamped_inventory_of_the_files_it_read(self) -> None:
        # Codex P2 on #875: the package compares this list with the upload list exactly.
        (self.art / "sub").mkdir()
        (self.art / "sub" / "b.log").write_text("fine\n", encoding="utf-8")
        inv = self.root / "inventory.txt"
        code, text = run(["--workdir", str(self.work), "--root", str(self.root), "--stamp", "a" * 40 + " 44980792", "--inventory", str(inv), str(self.art)])
        self.assertEqual(code, 0, text)
        self.assertEqual(inv.read_text(encoding="utf-8"), "stamp: " + "a" * 40 + " 44980792\nartifacts/run.log\nartifacts/sub/b.log\n")

    def test_the_inventory_needs_a_well_formed_stamp_and_is_not_written_on_a_leak_or_a_blind_scan(self) -> None:
        inv = self.root / "inventory.txt"
        for bad in (None, "", "onlyone", "a b c", "a\nb c"):
            args = ["--workdir", str(self.work), "--root", str(self.root), "--inventory", str(inv), str(self.art)] + ([] if bad is None else ["--stamp", bad])
            self.assertEqual(run(args)[0], 2, repr(bad))
            self.assertFalse(inv.exists())
        (self.art / "leak.log").write_text("api_key=" + "ab12cd34ef56ab12cd34" + "\n", encoding="utf-8")
        inv.write_text("stale\n", encoding="utf-8")
        self.assertEqual(run(["--workdir", str(self.root / "w2"), "--root", str(self.root), "--stamp", "a b", "--inventory", str(inv), str(self.art)])[0], 1)
        self.assertFalse(inv.exists(), "a stale inventory must not survive a failed scan")
        (self.art / "leak.log").unlink()
        blind = self.root / "blind.py"
        blind.write_text("import sys\nsys.exit(0)\n", encoding="utf-8")
        inv.write_text("stale\n", encoding="utf-8")
        self.assertEqual(run(["--scanner", str(blind), "--workdir", str(self.root / "w3"), "--root", str(self.root), "--stamp", "a b", "--inventory", str(inv), str(self.art)])[0], 3)
        self.assertFalse(inv.exists())

    def test_the_inventory_is_what_the_real_scan_read_not_the_planted_files(self) -> None:
        inv = self.root / "inventory.txt"
        run(["--workdir", str(self.work), "--root", str(self.root), "--stamp", "a b", "--inventory", str(inv), str(self.art)])
        self.assertNotIn("planted", inv.read_text(encoding="utf-8"))


if __name__ == "__main__":
    unittest.main()
