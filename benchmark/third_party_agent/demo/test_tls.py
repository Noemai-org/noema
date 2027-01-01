"""BEN-39 M4: the demo agent reaches the facade over mutual TLS only (SR's condition (1) on noema#1595; the Architect's ruling of 22 Dec 2026 under
A1743: the facade's listener is mTLS, with no plain-HTTP mode). The settings name the agent's client certificate, its key and the CA the facade's
certificate must chain to, as file paths, each required with no default; an error names the setting, never a value. A1783: a facade whose reply bound
is not configured forwards the call and passes no reply on; the demo reports it as no answer. Every certificate and key here is made at run time by
`synthetic_pki` in a temporary directory and is SYNTHETIC; none is committed."""
import json
import shutil
import tempfile
import unittest
from pathlib import Path
from typing import Any

from benchmark.third_party_agent.demo import driver, synthetic_pki
from benchmark.third_party_agent.demo.test_a1741 import PROPOSALS, cli_rc, listed_agent, stand_in_facade
from benchmark.third_party_agent.demo.test_demo import agent_files

TLS_SETTINGS = ("client_cert_file", "client_key_file", "ca_file")


class TheTlsSettings(unittest.TestCase):
    def test_each_tls_file_is_required_and_named(self) -> None:
        for name in TLS_SETTINGS:
            with self.subTest(name=name), agent_files() as (path, _, _b):
                doc = json.loads(path.read_text(encoding="utf-8"))
                doc.pop(name)
                path.write_text(json.dumps(doc), encoding="utf-8")
                with self.assertRaisesRegex(driver.DemoError, name):
                    driver.load_settings(path)

    def test_an_unreadable_tls_file_is_unusable_input_named_by_its_setting(self) -> None:
        for name in TLS_SETTINGS:
            override: dict[str, Any] = {name: "/nonexistent/SECRETVALUE.pem"}
            with self.subTest(name=name), agent_files(None, **override) as (path, _, _b):
                rc, text = cli_rc("check", "--settings", str(path))
                self.assertEqual(rc, 2, text)
                self.assertIn(name, text)
                self.assertEqual([n for n in TLS_SETTINGS if n != name and n in text], [])  # the one setting at fault, alone
                self.assertNotIn("SECRETVALUE", text)


class TheHandshake(unittest.TestCase):
    def test_the_agent_presents_its_certificate_and_the_facade_serves_it(self) -> None:
        with stand_in_facade() as (url, seen), listed_agent(facade_url=url) as (path, _, _b):
            rc, text = cli_rc("probe", "--settings", str(path))
        self.assertEqual(rc, 0, text)

    def test_a_client_certificate_of_another_ca_or_a_facade_outside_the_ca_is_refused(self) -> None:
        other_dir = Path(tempfile.mkdtemp(prefix="ben39-m4-other-pki-"))
        try:
            other = synthetic_pki.make(other_dir, "SYNTHETIC other")
            overrides: list[tuple[str, dict[str, Any]]] = [
                ("another CA's client certificate", {"client_cert_file": str(other.client_cert), "client_key_file": str(other.client_key)}),
                ("a facade outside the configured CA", {"ca_file": str(other.ca)})]
            for name, override in overrides:
                with self.subTest(name=name), stand_in_facade() as (url, seen), listed_agent(None, facade_url=url, **override) as (path, _, _b):
                    script = path.parent / "script.json"
                    script.write_text(json.dumps({"label": "SYNTHETIC", "proposals": PROPOSALS[:1]}), encoding="utf-8")
                    rc, text = cli_rc("run", "--settings", str(path), "--script", str(script), "--out", str(path.parent / "out"))
                    self.assertEqual((rc, seen), (3, []), text)
                    self.assertIn("did not answer", text)
        finally:
            shutil.rmtree(other_dir, ignore_errors=True)


class TheReplyBound(unittest.TestCase):
    def test_a1783_a_reply_not_passed_on_is_no_answer(self) -> None:
        with stand_in_facade(not_passed_on=True) as (url, seen), listed_agent(facade_url=url) as (path, _, _b):
            script = path.parent / "script.json"
            script.write_text(json.dumps({"label": "SYNTHETIC", "proposals": PROPOSALS[:1]}), encoding="utf-8")
            rc, _ = cli_rc("run", "--settings", str(path), "--script", str(script), "--out", str(path.parent / "out"))
            report = json.loads((path.parent / "out" / "demo-report.json").read_text(encoding="utf-8"))
        self.assertEqual((rc, len(seen), report["sent"][0]["answer"], report["sent"][0]["failure"]), (3, 1, "NO_ANSWER", "FacadeReplyNotPassedOn"))


if __name__ == "__main__":
    unittest.main()
