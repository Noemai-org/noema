#!/usr/bin/env python3
"""The rule of the `channel_egress` network, offline (TRU-25; REQ-OPS-001, PERD section 65.1; A1874, A1877). SYNTHETIC host names only (RFC 2606).

test_profiles.py loads these tests, so `make net-matrix` runs them."""
import copy
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import channel_egress as rule  # noqa: E402
import profiles  # noqa: E402

A_HOST = "hooks.example.com"


def closed():
    """A stack that keeps the rule."""
    return {"networks": {"channel_egress": {"name": "x_channel_egress", "ipam": {}, "internal": True}, "svc_net": {"internal": True}},
            "services": {"core": {"networks": {"svc_net": None, "channel_egress": None}}, "model": {"networks": {"svc_net": None}}, "mock-case": {"networks": {}}, "init": {"network_mode": "none"}}}


class ChannelEgress(unittest.TestCase):
    def listed(self, content):
        tmp = tempfile.NamedTemporaryFile("wb", suffix=".json", delete=False)
        self.addCleanup(Path(tmp.name).unlink)
        with tmp:
            tmp.write(content if isinstance(content, bytes) else json.dumps(content).encode())
        return Path(tmp.name)

    def test_the_committed_list_is_empty_and_whole(self) -> None:
        self.assertEqual(rule.allowed_hosts(), (frozenset(), []))
        self.assertEqual(json.loads(rule.HOSTS_FILE.read_text(encoding="utf-8")), {"hosts": []})

    def test_an_empty_list_refuses_every_url(self) -> None:
        for url in (f"https://{A_HOST}/x", "https://example.com", "https://core:8080", "https://192.0.2.1", "https://", "", "https://[", f"http://{A_HOST}"):
            self.assertFalse(rule.permits(url), url)

    def test_a_listed_host_is_allowed_over_https_only_and_letter_for_letter(self) -> None:
        path = self.listed({"hosts": [A_HOST]})
        for url in (f"https://{A_HOST}/a?b=c", f"https://{A_HOST}:443/"):
            self.assertTrue(rule.permits(url, path), url)
        for url in (f"http://{A_HOST}/", f"https://{A_HOST}:8443/", f"https://a.{A_HOST}/", "https://example.com/", f"https://{A_HOST}.example.net/", f"https://{A_HOST}@example.net/",
                    f"https://user@{A_HOST}/", f"https://{A_HOST}./", f"//{A_HOST}/", A_HOST, f"https://{A_HOST}:x/", f"ftp://{A_HOST}/"):
            self.assertFalse(rule.permits(url, path), url)

    def test_a_missing_or_malformed_list_allows_nothing_and_says_so(self) -> None:
        cases = {"missing": Path(tempfile.gettempdir()) / "noema-no-such-list.json", "a directory": Path(tempfile.gettempdir())}
        for name, content in {"empty file": b"", "not JSON": b"hosts:", "not UTF-8": b'{"hosts": ["\xff"]}', "nested past the parser": b"[" * 200000, "hosts given twice": b'{"hosts": [], "hosts": ["hooks.example.com"]}',
                              "a bare list": [A_HOST], "null": None, "no hosts": {}, "hosts is text": {"hosts": A_HOST}, "hosts is null": {"hosts": None}, "another member": {"hosts": [A_HOST], "open": True}}.items():
            cases[name] = self.listed(content)
        for name, path in cases.items():
            hosts, bad = rule.allowed_hosts(path)
            self.assertEqual((hosts, bool(bad)), (frozenset(), True), name)
            self.assertFalse(rule.permits(f"https://{A_HOST}/", path), name)
            self.assertTrue(rule.problems(closed(), path), name)

    def test_an_entry_that_is_not_a_plain_host_refuses_the_whole_list(self) -> None:
        for entry in ("*", "*.example.com", "hooks.*.com", ".example.com", "192.0.2.1", "127.1", "0x7f.0x0.0x0.0x1", "2130706433", "2001:db8::1", "[2001:db8::1]", f"https://{A_HOST}", f"http://{A_HOST}", f"{A_HOST}:443",
                      f"{A_HOST}/path", f"user@{A_HOST}", f"{A_HOST}.", "Hooks.example.com", "", " ", f" {A_HOST}", f"{A_HOST}\n", "hooks..example.com", "-a.example.com", "a_b.example.com", "h\u00f6oks.example.com",
                      "core", "localhost", "a.localhost", "host.docker.internal", "printer.local", "1.0.0.127.in-addr.arpa", "a" * 64 + ".example.com", "a." * 126 + "example", None, 1, True, [A_HOST], {"host": A_HOST}):
            path = self.listed({"hosts": [A_HOST, entry]})
            hosts, bad = rule.allowed_hosts(path)
            self.assertEqual((hosts, bool(bad)), (frozenset(), True), repr(entry))
            self.assertFalse(rule.permits(f"https://{A_HOST}/", path), repr(entry))
        self.assertTrue(rule.allowed_hosts(self.listed({"hosts": [A_HOST, A_HOST]}))[1], "a host twice")

    def test_the_closed_stack_keeps_the_rule(self) -> None:
        self.assertEqual(rule.problems(closed()), [])

    def test_a_listed_host_is_refused_while_nothing_enforces_the_list(self) -> None:
        self.assertTrue(rule.problems(closed(), self.listed({"hosts": [A_HOST]})))

    def test_whatever_opens_the_network_or_adds_a_member_is_caught(self) -> None:
        for name, change in {
            "it is not internal": lambda c: c["networks"]["channel_egress"].pop("internal"), "internal is false": lambda c: c["networks"]["channel_egress"].update(internal=False),
            "internal is text": lambda c: c["networks"]["channel_egress"].update(internal="true"), "it is external": lambda c: c["networks"]["channel_egress"].update(external=True),
            "a driver option": lambda c: c["networks"]["channel_egress"].update(driver_opts={"a": "b"}), "another driver": lambda c: c["networks"]["channel_egress"].update(driver="macvlan"),
            "it is gone": lambda c: c["networks"].pop("channel_egress"), "the core left it": lambda c: c["services"]["core"]["networks"].pop("channel_egress"),
            "the model joins": lambda c: c["services"]["model"]["networks"].update(channel_egress=None), "a target joins": lambda c: c["services"]["mock-case"]["networks"].update(channel_egress=None),
            "a new service joins": lambda c: c["services"].update({"channel-target": {"networks": {"channel_egress": None}}}),
            "the model shares the core's namespace": lambda c: c["services"].update(model={"network_mode": "service:core"}), "a container namespace": lambda c: c["services"]["init"].update(network_mode="container:x"),
        }.items():
            cfg = copy.deepcopy(closed())
            change(cfg)
            self.assertTrue(rule.problems(cfg), name)

    def test_a_profile_without_the_core_has_no_such_network(self) -> None:
        cfg = {"networks": {"bench_net": {"internal": True}}, "services": {"mock-record": {"networks": {"bench_net": None}}}}
        self.assertEqual(rule.problems(cfg), [])
        cfg["networks"]["channel_egress"] = {"internal": True}
        cfg["services"]["mock-record"]["networks"]["channel_egress"] = None
        self.assertTrue(rule.problems(cfg), "a target on the network")

    def test_the_topology_check_applies_the_rule_to_every_profile(self) -> None:
        for profile in profiles.PROFILES:
            cfg = profiles.resolved(profile)
            self.assertEqual(rule.problems(cfg), [], profile)
            self.assertNotIn("channel_egress", cfg["services"]["model"]["networks"], profile)
            cfg["networks"]["channel_egress"]["internal"] = False
            self.assertTrue([p for p in profiles.check(cfg, profile) if "A1877" in p], profile)


if __name__ == "__main__":
    unittest.main()
