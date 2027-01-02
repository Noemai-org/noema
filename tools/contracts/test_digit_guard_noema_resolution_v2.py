"""CON-03 / A2224(b), noema-resolution.v2 (REQ-SEC-003, REQ-API-001; AGENT-15; INV-14): version 2 of noema-resolution with the shared digit guard in place of the private pattern.

`tools/contracts/digit_run.DIGIT_RUN` is the one definition of the digit-run pattern (A154, A184, A194, A231, A258, A308, A317 to A328). noema-resolution.v1 held a private pattern, five (or nine) ASCII digits in a row,
that reads neither a digit of another script nor a separator between digits. Version 2 is the same contract with the shared pattern at every site where version 1 had the private one.
The fixtures cannot say that no OTHER member changed, so this test compares the two schemas with the sites, the renames the neutrality guard forces (INV-14), the version member and the prose taken out.
Written before the contract (red), then the contract (green); proved by hand mutants listed in status/CON-03-digit-guard-noema-resolution.md.
"""
import copy
import hashlib
import json
import re
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from digit_run import DIGIT_RUN  # noqa: E402
from validate import FIXTURES, ROOT, load_schemas, load_strict, make_registry, validator_for  # noqa: E402

NAME, OLD, NEW = "noema-resolution", 1, 2
RENAMES = {"case_ref": "scenario_ref", "owner_queue": "owner_group", "customer_message": "end_user_message"}
KEEP = ["scenario_ref"]  # members that keep the private pattern of version OLD on purpose (named in the pull request)
PROBE = "12345"  # a run of the length the private pattern refused
OLD_SHA256 = "9afc16f287fa682db341ce24e16a759449dc66e632f956e3f751f6e5302db0b3"
PRIVATE = (r"^(?![\s\S]*[0-9]{5})[\s\S]*$", r"^(?![\s\S]*[0-9]{9})[\s\S]*$")
SCHEMAS = load_schemas()
REGISTRY = make_registry(SCHEMAS)
OLD_FILE, NEW_FILE = f"{NAME}.v{OLD}.json", f"{NAME}.v{NEW}.json"
FOLDER = lambda major: NAME if major == 1 else f"{NAME}.v{major}"  # noqa: E731


def errs(major, doc):
    """Short descriptions (path and keyword) of what the schema refuses; the message itself holds the whole digit pattern."""
    return [f"{'/'.join(map(str, e.absolute_path)) or '(root)'}: {e.validator}" for e in validator_for(f"{NAME}.v{major}", SCHEMAS, REGISTRY).iter_errors(doc)]


def valid_docs(major):
    return [(p.name, load_strict(p)) for p in sorted((FIXTURES / "valid" / FOLDER(major)).glob("*.json"))]


def leaves(node, path=()):
    if isinstance(node, dict):
        for k, v in node.items():
            yield from leaves(v, path + (k,))
    elif isinstance(node, list):
        for i, v in enumerate(node):
            yield from leaves(v, path + (i,))
    elif isinstance(node, str):
        yield path


def put(doc, path, value):
    out = copy.deepcopy(doc)
    cur = out
    for p in path[:-1]:
        cur = cur[p]
    cur[path[-1]] = value
    return out


def renamed(node):
    if isinstance(node, dict):
        return {RENAMES.get(k, k): renamed(v) for k, v in node.items()}
    if isinstance(node, list):
        return [RENAMES.get(x, x) if isinstance(x, str) else renamed(x) for x in node]
    return node


def normalised(schema, sites_to):
    """The schema without prose, the id and the version member, with every private digit pattern (and the shared one) replaced by `sites_to`, and the renames applied."""
    s = renamed(copy.deepcopy(schema))
    s = json.loads(re.sub(r"contracts\.noema\.invalid/([a-z-]+)\.v[0-9]+\.json#", r"contracts.noema.invalid/\1.vN.json#", json.dumps(s)))  # a reference to a superseded file names the file that supersedes it
    s.pop("$id")
    s["properties"].pop("schema_version", None)
    if "schema_version" in s.get("required", []):
        s["required"] = [r for r in s["required"] if r != "schema_version"]

    def clean(node):
        if isinstance(node, dict):
            node.pop("description", None)
            node.pop("title", None)
            if node.get("pattern") in PRIVATE + (DIGIT_RUN,):
                node["pattern"] = sites_to
            for v in node.values():
                clean(v)
        elif isinstance(node, list):
            for v in node:
                clean(v)
    clean(s)
    return s


def pattern_sites(schema):
    found = []

    def walk(node, path=()):
        if isinstance(node, dict):
            if node.get("pattern") in PRIVATE + (DIGIT_RUN,):
                found.append((path, node["pattern"]))
            for k, v in node.items():
                walk(v, path + (k,))
        elif isinstance(node, list):
            for i, v in enumerate(node):
                walk(v, path + (i,))
    walk(schema)
    return found


class TheVersionDiffersOnlyAtTheDigitSites(unittest.TestCase):
    def test_the_old_version_is_kept_byte_for_byte(self):  # AGENT-15
        self.assertEqual(hashlib.sha256((ROOT / "contracts" / "schemas" / OLD_FILE).read_bytes()).hexdigest(), OLD_SHA256)

    def test_no_member_is_changed_but_the_digit_sites_and_what_the_note_names(self):
        self.assertEqual(json.dumps(normalised(SCHEMAS[OLD_FILE], "SITE"), sort_keys=True), json.dumps(normalised(SCHEMAS[NEW_FILE], "SITE"), sort_keys=True))

    def test_every_private_pattern_of_the_old_version_is_the_shared_pattern_in_the_new(self):
        old, new = pattern_sites(SCHEMAS[OLD_FILE]), pattern_sites(SCHEMAS[NEW_FILE])
        self.assertGreaterEqual(len(old), 1)
        self.assertEqual(len(old), len(new))
        self.assertTrue(all(p in PRIVATE for _, p in old))
        kept = [(path, p) for path, p in new if p != DIGIT_RUN]
        self.assertEqual(sorted(path[-1] for path, _ in kept), sorted(KEEP), "a private digit pattern is left in the new version")
        self.assertTrue(all(p in PRIVATE for _, p in kept))

    def test_the_major_is_bumped_and_each_version_refuses_the_other(self):
        if "schema_version" not in SCHEMAS[NEW_FILE]["properties"]:
            self.skipTest("the contract carries no schema_version member")
        self.assertEqual(SCHEMAS[NEW_FILE]["properties"]["schema_version"]["pattern"], rf"^{NEW}\.[0-9]+$")
        for name, doc in valid_docs(NEW):
            self.assertEqual(errs(NEW, doc), [], name)
            if "pattern" in SCHEMAS[OLD_FILE]["properties"]["schema_version"]:  # a version that pinned its major refuses the other major; the generic member of a v1 does not
                self.assertNotEqual(errs(OLD, doc), [], f"{name} is valid as version {OLD} too")
        for name, doc in valid_docs(OLD):
            self.assertNotEqual(errs(NEW, doc), [], f"{name} (version {OLD}) is valid as version {NEW}")


def refs(node, out=None):
    out = [] if out is None else out
    if isinstance(node, dict):
        for k, v in node.items():
            if k == "$ref":
                out.append(v)
            else:
                refs(v, out)
    elif isinstance(node, list):
        for v in node:
            refs(v, out)
    return out


def meaning(ref):
    """The definition a cross-file reference names, with its same-file references expanded and its prose left out."""
    host, _, ptr = ref.partition("#")
    file = host.rsplit("/", 1)[1]

    def expand(n, seen):
        if isinstance(n, dict):
            if "$ref" in n and n["$ref"].startswith("#/") and n["$ref"] not in seen:
                return dig(file, n["$ref"], seen | {n["$ref"]})
            return {k: expand(v, seen) for k, v in n.items() if k not in ("description", "title")}
        return [expand(v, seen) for v in n] if isinstance(n, list) else n

    def dig(f, p, seen):
        node = SCHEMAS[f]
        for part in p.lstrip("#/").split("/"):
            node = node[part]
        return expand(node, seen)
    return dig(file, "#" + ptr, frozenset())


class TheReferencesAreToCurrentVersions(unittest.TestCase):
    def test_a_reference_that_moved_names_an_identical_definition(self):  # A1383: a new schema depends on no legacy version
        keep = lambda rs: [r for r in rs if not r.endswith("#/$defs/SchemaVersion")]  # noqa: E731  (the version member is pinned inline in the new version)
        old, new = keep(refs(SCHEMAS[OLD_FILE])), keep(refs(SCHEMAS[NEW_FILE]))
        self.assertEqual(len(old), len(new))
        for a, b in zip(old, new):
            if a != b:
                self.assertEqual(json.dumps(meaning(a), sort_keys=True), json.dumps(meaning(b), sort_keys=True), f"{a} -> {b}")


INVERSE = {v: k for k, v in RENAMES.items()}


def to_old(doc):
    """A version NEW document as the version OLD document it came from: the members renamed back, the major back."""
    def back(n):
        if isinstance(n, dict):
            return {INVERSE.get(k, k): back(v) for k, v in n.items()}
        if isinstance(n, list):
            return [back(v) for v in n]
        return n
    out = back(doc)
    if isinstance(out, dict) and isinstance(out.get("schema_version"), str) and out["schema_version"].startswith(f"{NEW}."):
        out["schema_version"] = f"{OLD}." + out["schema_version"].split(".", 1)[1]
    return out


def old_path(path):
    return tuple(INVERSE.get(p, p) if isinstance(p, str) else p for p in path)


class TheSharedGuardIsAtEveryDigitMember(unittest.TestCase):
    def guarded(self):
        """The string members of the valid fixtures of version NEW where version OLD refuses its own private run (PROBE): the digit sites, found by behaviour."""
        out = []
        for name, doc in valid_docs(NEW):
            old = to_old(doc)
            for path in leaves(doc):
                if path[-1] in KEEP:
                    continue
                if errs(OLD, put(old, old_path(path), PROBE)) and not errs(OLD, put(old, old_path(path), "ends 4821")):
                    out.append((name, doc, path))
        return out

    def test_there_are_digit_sites_to_test(self):
        self.assertGreaterEqual(len(self.guarded()), 1)

    def test_five_digits_across_a_separator_or_of_another_script_are_refused_where_version_old_let_them_through(self):
        for name, doc, path in self.guarded():
            for text in ("1234 5", "1234-5", "1234.5", "1234\u00a05", "1234\u200b5", "\u0661\u0662\u0663\u0664\u0665", "1234\u0665", PROBE):
                self.assertNotEqual(errs(NEW, put(doc, path, text)), [], f"{name}: {path}: {text!r} passes version {NEW}")
        name, doc, path = self.guarded()[0]
        self.assertEqual(errs(OLD, put(to_old(doc), old_path(path), "1234 5")), [], "version OLD refuses a separated run: the change is not a narrowing")

    def test_ten_digits_joined_by_commas_are_refused_and_a_plain_four_digits_is_not(self):
        for name, doc, path in self.guarded():
            self.assertNotEqual(errs(NEW, put(doc, path, "1,234,567,890")), [], f"{name}: {path}")
            for text in ("ends 4821", "1234", "no digits at all", "20,000,000"):
                self.assertEqual(errs(NEW, put(doc, path, text)), [], f"{name}: {path}: {text!r} is refused")

    def test_no_other_member_is_narrowed(self):  # a member that is no digit site refuses the probe in both versions or in neither
        for name, doc in valid_docs(NEW):
            old = to_old(doc)
            for path in leaves(doc):
                self.assertEqual(bool(errs(OLD, put(old, old_path(path), PROBE))), bool(errs(NEW, put(doc, path, PROBE))), f"{name}: {path}")


class TheFixturesOfTheNewVersionAreRefusedForTheDigitRun(unittest.TestCase):
    def test_each_new_invalid_fixture_is_refused_by_the_new_version_and_accepted_by_nothing_else(self):
        folder = FIXTURES / "invalid" / FOLDER(NEW)
        expectations = load_strict(folder / "expectations.json")
        added = sorted(n for n in expectations if n.startswith("digit_guard_"))
        self.assertGreaterEqual(len(added), 2)
        for name in added:
            self.assertEqual(expectations[name], "pattern")
            self.assertNotEqual(errs(NEW, load_strict(folder / name)), [], name)


if __name__ == "__main__":
    unittest.main()
