"""BEN-42 (EXE-18; REQ-TRU-010, REQ-SEC-001, REQ-SEC-006; INV-12; A1891, A2021): the runner's client of the operator route, over a real mutual-TLS connection to a small server that answers what
`services/core/cmd/ops/opslistener/README.md` states. The server is a stand-in: the run against the real `cmd/ops` code is described in `status/BEN-42.md`. Keys and tokens are made here, at run time. SYNTHETIC."""
import argparse
import contextlib
import http.server
import io
import json
import shutil
import socket
import ssl
import subprocess
import tempfile
import threading
import time
import unittest
from collections.abc import Callable
from pathlib import Path
from typing import Any

from benchmark.runner.__main__ import main
from benchmark.runner.handoffs import NotOpened, RouteNotAvailable
from benchmark.runner.operator_route import SETTINGS, OperatorRoute, add_arguments, opener
from benchmark.runner.test_suite import suite_dir

TENANT, REF = "ten_synth", "hof_01SYNTHETIC"
PATH = f"/v1/ops/tenants/{TENANT}/handoffs/{REF}/open"
OPENED = {"handoff": "opened", "handoff_ref": REF, "opened_by": "operator:op_synthetic_1", "opened_at": "2026-12-24T09:00:00Z", "first": True}
PRIVATE = "text-nobody-may-repeat"


def openssl(folder: Path, *args: str) -> None:
    subprocess.run(["openssl", *args], cwd=folder, check=True, capture_output=True, timeout=60)


def authority(folder: Path, name: str) -> None:
    openssl(folder, "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256", "-nodes", "-keyout", f"{name}.key", "-out", f"{name}.crt", "-days", "2", "-subj", f"/CN=SYNTHETIC {name}",
            "-addext", "keyUsage=critical,keyCertSign,cRLSign")


def leaf(folder: Path, ca: str, name: str, extra: str) -> None:
    openssl(folder, "req", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256", "-nodes", "-keyout", f"{name}.key", "-out", f"{name}.csr", "-subj", f"/CN={name}")
    (folder / f"{name}.ext").write_text("authorityKeyIdentifier=keyid\nsubjectKeyIdentifier=hash\nkeyUsage=critical,digitalSignature\n" + extra)
    openssl(folder, "x509", "-req", "-in", f"{name}.csr", "-CA", f"{ca}.crt", "-CAkey", f"{ca}.key", "-CAcreateserial", "-days", "1", "-out", f"{name}.crt", "-extfile", f"{name}.ext")


class Route(http.server.ThreadingHTTPServer):
    status, answer, wait_s = 200, json.dumps(OPENED), 0.0
    headers: dict[str, str] = {}

    def __init__(self) -> None:
        super().__init__(("127.0.0.1", 0), _Handler)
        self.seen: list[tuple[str, str, list[str], str, str]] = []

    def handle_error(self, request: Any, client_address: Any) -> None:
        """A refused handshake is what some tests ask for: it is not printed."""


class _Handler(http.server.BaseHTTPRequestHandler):
    server: Route

    def do_POST(self) -> None:
        peer = self.connection.getpeercert() if isinstance(self.connection, ssl.SSLSocket) else None
        name = dict(x[0] for x in (peer or {}).get("subject", ()))  # type: ignore[misc]
        self.server.seen.append((self.command, self.path, self.headers.get_all("Authorization") or [], str(self.headers.get("Content-Length")), str(name.get("commonName"))))
        time.sleep(self.server.wait_s)
        self.send_response(self.server.status)
        for k, v in self.server.headers.items():
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(self.server.answer.encode())

    do_GET = do_POST

    def log_message(self, format: str, *args: Any) -> None:
        """Nothing is printed."""


class Rig(unittest.TestCase):
    pki: Path

    @classmethod
    def setUpClass(cls) -> None:
        cls.pki = Path(tempfile.mkdtemp())
        cls.addClassCleanup(shutil.rmtree, cls.pki)
        for ca in ("operator-ca", "other-ca"):
            authority(cls.pki, ca)
        leaf(cls.pki, "operator-ca", "ops", "subjectAltName=IP:127.0.0.1\nextendedKeyUsage=serverAuth\n")
        leaf(cls.pki, "operator-ca", "op_synthetic_1", "extendedKeyUsage=clientAuth\n")
        leaf(cls.pki, "other-ca", "stranger", "extendedKeyUsage=clientAuth\n")

    def setUp(self) -> None:
        self.route = Route()
        tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        tls.load_cert_chain(self.pki / "ops.crt", self.pki / "ops.key")
        tls.load_verify_locations(self.pki / "operator-ca.crt")
        tls.verify_mode = ssl.CERT_REQUIRED
        self.route.socket = tls.wrap_socket(self.route.socket, server_side=True, do_handshake_on_connect=False)
        thread = threading.Thread(target=self.route.serve_forever, kwargs={"poll_interval": 0.01})
        thread.start()
        self.addCleanup(self.route.server_close)
        self.addCleanup(thread.join)
        self.addCleanup(self.route.shutdown)
        self.dir = Path(self.enterContext(tempfile.TemporaryDirectory()))

    def program(self, body: str = 'echo x >> "$0.asked"; echo "$*" > "$0.args"; echo "c3lu.dGhldGlj.$(wc -l < "$0.asked" | tr -d " ")"') -> Path:
        path = self.dir / "token-program"
        path.write_text(f"#!/bin/sh\n{body}\n")
        path.chmod(0o700)
        return path

    def argv(self, **changed: str | None) -> list[str]:
        values = {"--ops-url": f"https://127.0.0.1:{self.route.server_address[1]}", "--ops-ca": str(self.pki / "operator-ca.crt"), "--operator-cert": str(self.pki / "op_synthetic_1.crt"),
                  "--operator-key": str(self.pki / "op_synthetic_1.key"), "--operator-token-program": str(self.program()), "--operator-timeout-s": "5"}
        given = {**values, **{"--" + k.replace("_", "-"): v for k, v in changed.items()}}
        return [part for k, v in given.items() if v is not None for part in (k, v)]

    def client(self, **changed: str | None) -> OperatorRoute:
        p = argparse.ArgumentParser()
        add_arguments(p)
        return opener(p.parse_args(self.argv(**changed)))

    def fails(self, via: OperatorRoute, says: str, tenant: str = TENANT, ref: str = REF) -> None:
        with self.assertRaisesRegex(NotOpened, says) as caught:
            via.open(tenant, ref)
        self.assertNotIn(PRIVATE, str(caught.exception))
        self.assertNotIn("c3lu", str(caught.exception))


class TheCall(Rig):
    def test_it_asks_once_as_the_operator_with_a_fresh_token_and_no_body(self) -> None:
        via = self.client()
        via.open(TENANT, REF)
        self.assertEqual(self.route.seen, [("POST", PATH, ["Bearer c3lu.dGhldGlj.1"], "0", "op_synthetic_1")])
        self.assertEqual((self.dir / "token-program.args").read_text().split(), ["-action=handoff.open", f"-tenant={TENANT}", f"-handoff={REF}"])
        via.open(TENANT, REF)
        self.assertEqual(self.route.seen[1][2], ["Bearer c3lu.dGhldGlj.2"])

    def test_a_handoff_that_was_opened_before_is_opened(self) -> None:
        self.route.answer = json.dumps({**OPENED, "first": False})
        self.assertEqual(self.client().open(TENANT, REF), REF)

    def test_it_says_which_reference_stands_for_the_matter(self) -> None:
        """A matter decided twice is one handoff (A2037), and the route answers with the reference it is known by. Whether that is one of the case's own is the runner's step to say (`open_one`)."""
        self.route.answer = json.dumps({**OPENED, "handoff_ref": "hof_01OTHER"})
        self.assertEqual(self.client().open(TENANT, REF), "hof_01OTHER")

    def test_a_refusal_says_its_status_and_only_a_word_the_route_states_and_is_not_retried(self) -> None:
        refused = [(409, {"error": "refused", "code": "TOKEN_REPLAYED", "reason": PRIVATE}, "answered 409 TOKEN_REPLAYED$"), (409, {"error": "refused", "code": "HANDOFF_IN_SHADOW"}, "answered 409 HANDOFF_IN_SHADOW$"),
                   (409, {"error": "refused", "code": "HANDOFF_NOT_OPENABLE"}, "answered 409 HANDOFF_NOT_OPENABLE$"),
                   (403, {"error": "refused", "code": "NOT_PERMITTED"}, "answered 403 NOT_PERMITTED$"), (404, {"error": "not_found"}, "answered 404 not_found$"), (500, {"error": PRIVATE}, "answered 500$"),
                   (401, [PRIVATE], "answered 401$"), (201, OPENED, "answered 201$"), (500, {"error": {"code": PRIVATE}}, "answered 500$")]
        for n, (status, answer, says) in enumerate(refused, 1):
            with self.subTest(says):
                self.route.status, self.route.answer = status, json.dumps(answer)
                self.fails(self.client(), says)
                self.assertEqual(len(self.route.seen), n)

    def test_a_200_that_names_no_handoff_as_opened_is_not_an_opening(self) -> None:
        for answer in ("", PRIVATE, "[]", "{}", json.dumps({**OPENED, "handoff_ref": "dec_01OTHER"}), json.dumps({**OPENED, "handoff_ref": 7}), json.dumps({**OPENED, "handoff_ref": REF + " "}), json.dumps({"handoff": "opened"}), json.dumps({**OPENED, "handoff": "refused"})):
            with self.subTest(answer):
                self.route.answer = answer
                self.fails(self.client(), "does not say that the handoff is opened")

    def test_a_redirect_is_not_followed(self) -> None:
        self.route.status, self.route.headers = 307, {"Location": f"https://127.0.0.1:{self.route.server_address[1]}/elsewhere"}
        self.fails(self.client(), "answered 307$")
        self.assertEqual(len(self.route.seen), 1)

    def test_a_route_that_does_not_answer_in_time_leaves_the_opening_unknown(self) -> None:
        self.route.wait_s = 0.8
        self.fails(self.client(operator_timeout_s="0.3"), "no answer from the route: TimeoutError; it is not known whether the handoff was opened$")

    def test_a_route_that_is_not_there_was_never_asked(self) -> None:
        with socket.socket() as free:
            free.bind(("127.0.0.1", 0))
            self.fails(self.client(ops_url=f"https://127.0.0.1:{free.getsockname()[1]}"), "could not be reached: ConnectionRefusedError$")

    def test_a_tenant_or_a_reference_of_another_form_reaches_neither_the_program_nor_the_route(self) -> None:
        for tenant, ref in ((f"{TENANT}/x", REF), ("", REF), (f"{TENANT}\n", REF), (TENANT, "dec_01SYNTHETIC"), (TENANT, "hof_../../modes"), (TENANT, f"{REF}\n"), (TENANT, "hof_" + "a" * 33)):
            with self.subTest(tenant=tenant, ref=ref):
                self.fails(self.client(), "not in the form", tenant, ref)
        self.assertEqual((self.route.seen, (self.dir / "token-program.asked").exists()), ([], False))


class TheIdentity(Rig):
    def test_a_server_the_operator_ca_did_not_sign_is_never_given_a_token(self) -> None:
        self.fails(self.client(ops_ca=str(self.pki / "other-ca.crt")), "could not be reached: SSLCertVerificationError$")
        self.assertEqual(self.route.seen, [])

    def test_a_server_of_another_name_is_never_given_a_token(self) -> None:
        self.fails(self.client(ops_url=f"https://localhost:{self.route.server_address[1]}"), "could not be reached: SSLCertVerificationError$")
        self.assertEqual(self.route.seen, [])

    def test_a_client_certificate_of_another_ca_opens_nothing(self) -> None:
        self.fails(self.client(operator_cert=str(self.pki / "stranger.crt"), operator_key=str(self.pki / "stranger.key")), "no answer from the route|could not be reached")
        self.assertEqual(self.route.seen, [])

    def test_a_program_that_gives_no_token_ends_the_call_before_the_route(self) -> None:
        for body, says in ((f"echo {PRIVATE}; echo {PRIVATE} >&2", r"gave no token \(exit 0\)"), ("echo c3lu.dGhl.dGlj; exit 3", r"gave no token \(exit 3\)"), ("exit 0", "gave no token"),
                           ("printf 'c3lu.a.b\\r\\nX: y'", "gave no token"), ("exec sleep 5", "did not answer in time")):
            with self.subTest(body):
                via = self.client(operator_timeout_s="0.5")
                self.program(body)
                self.fails(via, says)
        (self.dir / "token-program").unlink()
        self.fails(via, "could not run: FileNotFoundError")
        self.assertEqual(self.route.seen, [])


class TheSettings(Rig):
    def test_each_setting_is_required_and_has_no_default(self) -> None:
        for name in SETTINGS:
            with self.subTest(name), self.assertRaisesRegex(RouteNotAvailable, f"needs {name}: required, with no default"):
                self.client(**{name[2:].replace("-", "_"): None})

    def test_a_setting_that_cannot_be_used_is_named_and_its_value_is_not(self) -> None:
        openssl(self.pki, "ec", "-in", "op_synthetic_1.key", "-aes256", "-passout", "pass:synthetic", "-out", "locked.key")
        (self.dir / PRIVATE).write_text("not a program")
        port = self.route.server_address[1]
        bad: list[tuple[str, str]] = [("ops_url", u) for u in (f"http://127.0.0.1:{port}", "127.0.0.1", f"https://{PRIVATE}@127.0.0.1", f"https://127.0.0.1/{PRIVATE}", f"https://127.0.0.1?{PRIVATE}", "https://127.0.0.1:x", "https://")]
        bad += [("ops_ca", str(self.dir / PRIVATE)), ("ops_ca", str(self.dir / "none")), ("operator_cert", str(self.dir / PRIVATE)), ("operator_key", str(self.pki / "stranger.key")), ("operator_key", str(self.pki / "locked.key")),
                ("operator_token_program", str(self.dir / PRIVATE)), ("operator_token_program", str(self.dir / "none")), ("operator_timeout_s", "0"), ("operator_timeout_s", "-1"), ("operator_timeout_s", "nan"), ("operator_timeout_s", "inf")]
        for name, value in bad:
            with self.subTest(name=name, value=value), self.assertRaisesRegex(RouteNotAvailable, "--" + name.replace("_", "-")) as caught:
                self.client(**{name: value})
            self.assertNotIn(PRIVATE, str(caught.exception))


class TheCommand(Rig):
    def command(self, *settings: str) -> tuple[int, str, list[Any]]:
        printed, ran = io.StringIO(), list[Any]()
        runner: Callable[..., object] = lambda env, *a, **k: ran.append(env.handoffs)  # noqa: E731
        with contextlib.redirect_stdout(printed):
            code = main(["--suite", str(suite_dir()), "--out", str(self.dir), "--only", "BEN-CLEAN-0001", *settings], runner=runner)
        return code, printed.getvalue(), ran

    def test_with_its_settings_the_run_has_the_operator(self) -> None:
        code, _, ran = self.command("--open-handoffs", *self.argv())
        self.assertEqual((code, [type(r) for r in ran]), (0, [OperatorRoute]))

    def test_without_one_of_them_no_case_is_run(self) -> None:
        code, said, ran = self.command("--open-handoffs", *self.argv(operator_key=None))
        self.assertEqual((code, ran), (3, []))
        self.assertIn("NOT RUN: --open-handoffs needs --operator-key", said)

    def test_settings_without_the_flag_open_nothing_and_are_refused(self) -> None:
        code, said, ran = self.command(*self.argv())
        self.assertEqual((code, ran), (2, []))
        self.assertIn("need --open-handoffs", said)


if __name__ == "__main__":
    unittest.main()
