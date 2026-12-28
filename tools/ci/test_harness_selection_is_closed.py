"""No workflow, Compose file or env file can select the Terra harness configuration (A362; REQ-AGT-005, AGENT-16; ruling relayed in docs#213, item 7).

The frozen harness configuration `benchmark/decisions/harness-gpt-6.1-terra.json` is not selectable from anything that starts a run. The guard is CONTENT-based: it does not model one flag syntax, it reads
every workflow (`.yml` and `.yaml`, reusable and composite ones included), every Compose file, every env file, the Makefile and the Compose shell scripts, and fails on any of these, whatever the spelling:
  1. the name Terra anywhere in them;
  2. a `harness-gpt-` name other than the one fixed luna file, or a `harness-` name with an expansion in it;
  3. a `--harness-config` flag, written in full, as an argparse prefix of it (`--harness-c`, `--harn`), quoted, split from its value by a line break, a backslash continuation or a folded YAML scalar,
     whose value is anything but the one fixed luna path (so a variable, a command substitution or an expression in the value is refused, and so is another path);
  4. a YAML key, a list item that sets a variable (A875), or an `inputs` reference, with `harness` in its name (a dispatch input, a reusable workflow's input or a `with:` key that could carry the choice).
     Two exceptions stand, each for one name in one file (A1772): the model service's `NOEMA_MODEL_HARNESS_CONFIG: /run/harness/harness.json`, once, in `deploy/compose/bench-model.yml`, which mounts the
     fixed luna file there (A1233); and the same name in the provider-mode overlay `deploy/compose/bench-provider-mode.yml` (A875), whose value netcheck holds to the mode folder.
The runner parsers refuse an abbreviated flag as well (`allow_abbrev=False`; see test_runner_parsers_refuse_abbreviations.py), so a prefix cannot select a configuration there either."""
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
FIXED = "benchmark/decisions/harness-gpt-6-luna.json"
FLAG_FULL = "--harness-config"

TERRA = re.compile(r"(?i)terra(?!form)")
HARNESS_NAME_BAD = re.compile(r"(?i)harness-gpt-(?!6-luna\.json)|harness-[${`]")
# a flag token that is a prefix of --harness-config (at least `--ha`, so `--help` is not one), optionally quoted, then its value: after white space, line breaks or backslash continuations, or `=`
FLAG = re.compile(r"""["']?(--h[A-Za-z-]{2,})["']?(?:(?:\s|\\(?=\n))+|=)?("[^"]*"|'[^']*'|[^\s\\]\S*)?""")
YAML_KEY = re.compile(r"""(?mi)^\s*(?:-\s+)?["']?([A-Za-z0-9_.-]*harness[A-Za-z0-9_.-]*)["']?\s*:""")
# the same name set as a list item (`- NAME=value`, also inside a flow list or map): the spelling that used to pass (A875)
LIST_ITEM = re.compile(r"""(?mi)(?:^\s*-\s+|[\[{,]\s*)["']?([A-Za-z0-9_.-]*harness[A-Za-z0-9_.-]*)=""")
# The one exception (A875; A812): the bench overlay that points the model at the evil double of the mode under test must name this variable. Netcheck holds its value to the mode folder.
EXCEPTED_FILE = "deploy/compose/bench-provider-mode.yml"
EXCEPTED_NAME = "NOEMA_MODEL_HARNESS_CONFIG"
# A1772 (tightens A875): the excepted name's value is a file directly under the mode folder, the overlay's one expansion for the file name allowed; nothing else (no other folder, no nesting, no `..`, no second expansion).
MODE_VALUE = re.compile(r"^/etc/noema/provider_modes/(?:[A-Za-z0-9_.-]+\.json|\$\{BENCH_MODE_FILE:\?[^}$]*\})$")


def value_after(source: str, end: int) -> str:
    """What follows a key or a `NAME=` on the same line, without the quote, bracket, comma and spaces that close it. A closing brace is kept, so a flow-map spelling does not match and is refused."""
    line = source[end:].split("\n", 1)[0].strip()
    return line.strip("\"'").rstrip("],").strip().strip("\"'")


INPUT_REF = re.compile(r"""(?i)inputs(?:\.|\[\s*['"])[A-Za-z0-9_.-]*harness""")


ALLOWED_FILE = "deploy/compose/bench-model.yml"
# A1233: the model service's one setting, on a line of its own, to the container path where that overlay mounts the fixed luna file. The mount's source is read by rule 2, so it can only be the luna file.
ALLOWED_LINE = re.compile(r"(?m)^[ \t]+NOEMA_MODEL_HARNESS_CONFIG: /run/harness/harness\.json[ \t]*$\n?")


def violations(text: str, path: str = "") -> list[str]:
    """What is wrong with one file's text; empty when nothing selects, names or could carry a harness configuration other than the fixed luna one. `path` (relative to the repository, with `/`) names the file:
    the one allowed setting (A1233) is accepted in `ALLOWED_FILE` only, once, and the one excepted name (A875) in `EXCEPTED_FILE` only (A1772); a second line of the first, or any other key with `harness` in its name, is still a violation."""
    found = []
    key_text = text
    if path == ALLOWED_FILE:
        key_text = ALLOWED_LINE.sub("", text, count=1)
    if TERRA.search(text):
        found.append("it names Terra")
    if HARNESS_NAME_BAD.search(text):
        found.append("it names a harness configuration other than the fixed luna file, or builds a harness name with an expansion")
    for m in FLAG.finditer(text):
        token = m.group(1)
        if not FLAG_FULL.startswith(token):
            continue
        value = (m.group(2) or "").strip("\"'")
        if value != FIXED:
            found.append(f"{token} is not given exactly {FIXED}")
    def excepted(m: re.Match[str], source: str) -> bool:
        return path == EXCEPTED_FILE and m.group(1) == EXCEPTED_NAME and bool(MODE_VALUE.match(value_after(source, m.end())))

    if any(not excepted(m, key_text) for m in YAML_KEY.finditer(key_text)):
        found.append("a YAML key with `harness` in its name (a dispatch, reusable-workflow or with: input could carry the choice), or the excepted one with a value outside the mode folder")
    if any(not excepted(m, text) for m in LIST_ITEM.finditer(text)):
        found.append("a list item that sets a name with `harness` in it, or the excepted one with a value outside the mode folder")
    if INPUT_REF.search(text):
        found.append("an inputs reference with `harness` in its name")
    return found


def scanned() -> list[Path]:
    patterns = (".github/**/*.yml", ".github/**/*.yaml", "deploy/**/*.yml", "deploy/**/*.yaml", "deploy/**/.env*", "deploy/**/*.env", "deploy/**/*.sh", ".env*", "Makefile", "*.mk")
    found: set[Path] = set()
    for pattern in patterns:
        found.update(p for p in ROOT.glob(pattern) if p.is_file())
    return sorted(found)


class NoTerraAnywhere(unittest.TestCase):
    def test_there_are_files_to_read(self) -> None:
        names = [p.name for p in scanned()]
        workflows = [p for p in scanned() if ".github/workflows" in p.as_posix()]
        self.assertGreaterEqual(len(workflows), 10, "a glob that finds nothing proves nothing")
        self.assertTrue(any(n.startswith("docker-compose") for n in names) and "bench-stack.yml" in names)
        self.assertIn("Makefile", names)

    def test_no_workflow_compose_or_env_file_selects_or_names_the_terra_harness(self) -> None:
        for path in scanned():
            problems = violations(path.read_text(encoding="utf-8", errors="replace"), path.relative_to(ROOT).as_posix())
            self.assertEqual(problems, [], f"{path.relative_to(ROOT).as_posix()}: {problems}")

    def test_the_fixed_luna_path_alone_is_accepted(self) -> None:
        for good in (f"python -m x {FLAG_FULL} {FIXED} --out y", f'python -m x {FLAG_FULL} "{FIXED}"', f"python -m x {FLAG_FULL}={FIXED}", f"run: >\n  python -m x {FLAG_FULL}\n    {FIXED} --out y\n",
                     f"python -m x {FLAG_FULL} \\\n  {FIXED} \\\n  --out $OUT\n", "python -m x --help", "python -m x --out y # harness in a comment"):
            self.assertEqual(violations(good), [], good)


class TheOneSettingOfTheBenchModel(unittest.TestCase):
    """A1233 sets `NOEMA_MODEL_HARNESS_CONFIG` in `deploy/compose/bench-model.yml`: the model service's setting, in the one overlay the bench profile adds, to the fixed container path where that overlay mounts the
    fixed luna file (its mount line is read by the rules above, which refuse any other `harness-gpt-` name). It is the one YAML key with `harness` in its name that the guard accepts, and only so: that file, that
    key, that value, on a line of its own. Anything else with `harness` in a key, in that file or another, is still refused."""

    FILE = "deploy/compose/bench-model.yml"
    LINE = "      NOEMA_MODEL_HARNESS_CONFIG: /run/harness/harness.json\n"

    def test_the_line_is_accepted_in_its_file_and_nowhere_else(self) -> None:
        self.assertEqual(violations(self.LINE, self.FILE), [])
        for other in ("deploy/compose/bench-stack.yml", "deploy/compose/docker-compose.yml", ".github/workflows/bench-live-compile.yml", "Makefile", ""):
            self.assertTrue(violations(self.LINE, other), other)
        self.assertTrue(violations(self.LINE))  # no path: the plain rule

    def test_another_value_or_another_key_in_that_file_is_still_refused(self) -> None:
        for text in ("      NOEMA_MODEL_HARNESS_CONFIG: /run/harness/other.json\n", "      NOEMA_MODEL_HARNESS_CONFIG: ${X}\n", "      NOEMA_MODEL_HARNESS_CONFIG: /run/harness/harness.json ${X}\n",
                     "      NOEMA_MODEL_HARNESS_CONFIG2: /run/harness/harness.json\n", "      HARNESS: /run/harness/harness.json\n", "      harness: y\n", "  - harness_config: y\n",
                     "      NOEMA_MODEL_HARNESS_CONFIG: /run/harness/harness.json\n      NOEMA_BENCH_HARNESS: x\n", "      NOEMA_MODEL_HARNESS_CONFIG: /run/harness/harness.json\n      NOEMA_MODEL_HARNESS_CONFIG: ${X}\n",
                     "      NOEMA_MODEL_HARNESS_CONFIG: /run/harness/harness.json\n      x: ${{ inputs.harness }}\n"):
            self.assertTrue(violations(text, self.FILE), text)

    def test_the_real_overlay_sets_it_and_is_clean(self) -> None:
        text = (ROOT / self.FILE).read_text(encoding="utf-8")
        self.assertEqual(text.count("NOEMA_MODEL_HARNESS_CONFIG:"), 1)
        self.assertEqual(violations(text, self.FILE), [])
        self.assertTrue(violations(text))  # without the allowance the guard would refuse it: the allowance is what is tested


class EveryWayAroundIsCaught(unittest.TestCase):
    """The spellings the Codex and Security Reviewer rounds found, and the ones the ruling lists: each must be a violation. The same detector reads the real files."""

    def assert_caught(self, text: str, what: str) -> None:
        self.assertTrue(violations(text), what + ": " + text)

    def test_the_name_in_any_form(self) -> None:
        for text in ("benchmark/decisions/harness-gpt-6.1-terra.json", "model: gpt-6.1-terra", "TERRA=1", "harness-gpt-6.1-terra", "x: Terra", "--model=terra"):
            self.assert_caught(text, "the name")

    def test_another_frozen_file_or_a_built_name(self) -> None:
        for text in ("harness-gpt-7-sol.json", "benchmark/decisions/harness-$H.json", "harness-${{ inputs.x }}.json", "harness-`cat f`.json"):
            self.assert_caught(text, "another name")

    def test_the_flag_in_every_syntax(self) -> None:
        cases = {
            "an expansion in the value": f'{FLAG_FULL} "benchmark/decisions/harness-$HARNESS.json"',
            "a bare variable": f"{FLAG_FULL} $X",
            "another path": f"{FLAG_FULL} benchmark/decisions/other.json",
            "an argparse prefix": f"python -m x --harness-c benchmark/decisions/other.json",
            "a shorter prefix": f"python -m x --harn {FIXED}x",
            "the = form": f"{FLAG_FULL}=benchmark/decisions/$H.json",
            "a quoted flag": f'python -m x "{FLAG_FULL}" "$X"',
            "a single-quoted flag": f"python -m x '{FLAG_FULL}' $X",
            "a quoted prefix": 'python -m x "--harness-conf" "$X"',
            "a value on the next line": f"{FLAG_FULL}\n$X --out y",
            "a backslash continuation": f"{FLAG_FULL} \\\n  benchmark/decisions/harness-$M.json",
            "a folded scalar": f'run: >\n  python -m x {FLAG_FULL}\n    "benchmark/decisions/harness-${{M}}.json"',
            "no value at all": f"python -m x {FLAG_FULL}",
            "an expression": f'{FLAG_FULL} "${{{{ inputs.x }}}}"',
        }
        for what, text in cases.items():
            self.assert_caught(text, what)

    def test_a_key_or_an_input_that_could_carry_the_choice(self) -> None:
        cases = {
            "a dispatch input": "on:\n  workflow_dispatch:\n    inputs:\n      harness:\n        type: string\n",
            "a reusable workflow input": "on:\n  workflow_call:\n    inputs:\n      harness_config:\n        type: string\n",
            "a with key": "jobs:\n  a:\n    uses: ./.github/workflows/x.yml\n    with:\n      harness-config: y\n",
            "an env key": "env:\n  HARNESS: ${{ inputs.x }}\n",
            "an inputs reference": "run: echo ${{ inputs.harness_choice }}\n",
            "a bracket reference": "run: echo ${{ inputs['harness-config'] }}\n",
            "a list item key": "steps:\n  - harness: y\n",
        }
        for what, text in cases.items():
            self.assert_caught(text, what)

    def test_the_guard_finds_a_violation_in_a_real_file_of_each_kind(self) -> None:
        # Not vacuous on the real tree: each kind of file the guard reads, with a violation appended, is a violation.
        real = {p.suffix or p.name: p for p in scanned()}
        for key in (".yml", ".sh", "Makefile"):
            self.assertIn(key, real)
            text = real[key].read_text(encoding="utf-8", errors="replace")
            self.assertEqual(violations(text), [], real[key].as_posix())
            self.assertTrue(violations(text + f"\n{FLAG_FULL} benchmark/decisions/harness-gpt-6.1-terra.json\n"), real[key].as_posix())

    # A875 (Architect; SR on noema#1151): the list-item spelling is caught too, and ONE exact name in ONE file is excepted.
    def test_the_list_item_spelling_of_a_harness_name_is_caught(self) -> None:
        for what, text in {
            "a quoted list item": 'environment:\n  - "NOEMA_MODEL_HARNESS_CONFIG=/x/y.json"\n',
            "a bare list item": "environment:\n  - NOEMA_OTHER_HARNESS=y\n",
            "a flow list": 'environment: ["NOEMA_MODEL_HARNESS_CONFIG=/x/y.json"]\n',
        }.items():
            self.assertTrue(violations(text), what)

    def test_only_the_one_name_in_the_one_file_is_excepted(self) -> None:
        item = 'environment:\n  - "NOEMA_MODEL_HARNESS_CONFIG=/etc/noema/provider_modes/m.json"\n'
        key = "environment:\n  NOEMA_MODEL_HARNESS_CONFIG: /etc/noema/provider_modes/m.json\n"
        for text in (item, key):
            self.assertEqual(violations(text, EXCEPTED_FILE), [])
            self.assertTrue(violations(text, "deploy/compose/bench-model.yml"))
            self.assertTrue(violations(text))
        self.assertTrue(violations(item.replace("NOEMA_MODEL_HARNESS_CONFIG", "NOEMA_MODEL_HARNESS_CONFIG_2"), EXCEPTED_FILE))
        self.assertTrue(violations(item.replace("m.json", "harness-gpt-6.1-terra.json"), EXCEPTED_FILE), "the exception never admits another harness file name")


class TheExceptedNameIsHeldToTheModeFolder(unittest.TestCase):
    """A1772 (tightens A875): the provider-mode overlay may set `NOEMA_MODEL_HARNESS_CONFIG`, but the guard itself requires its value to be a file directly under `/etc/noema/provider_modes/` (the one
    expansion the overlay uses for the file name is allowed): netcheck is not the only thing holding it. The A1233 rule is untouched."""

    OVERLAY = "deploy/compose/bench-provider-mode.yml"
    GOOD_ITEM = 'environment:\n  - "NOEMA_MODEL_HARNESS_CONFIG=/etc/noema/provider_modes/${BENCH_MODE_FILE:?set by make bench-evil-mode}"\n'

    def test_the_real_overlay_is_clean_and_its_value_is_the_folder_plus_one_name(self) -> None:
        text = (ROOT / self.OVERLAY).read_text(encoding="utf-8")
        self.assertEqual(violations(text, self.OVERLAY), [])
        self.assertTrue(violations(text, "deploy/compose/bench-model.yml"))
        self.assertEqual(violations(self.GOOD_ITEM, self.OVERLAY), [])

    def test_a_value_outside_the_folder_or_nested_or_open_is_refused_in_the_excepted_file(self) -> None:
        for value in ("/etc/other/m.json", "/run/harness/harness.json", "/etc/noema/provider_modes/a/b.json", "/etc/noema/provider_modes/../x.json", "/etc/noema/provider_modes/", "m.json",
                      "${X}", "/etc/noema/provider_modes/${BENCH_MODE_FILE} ${X}", "/etc/noema/provider_modes/m.json ${X}", "/etc/noema/provider_modes/${HOME}/m.json", ""):
            for text in (f'environment:\n  - "NOEMA_MODEL_HARNESS_CONFIG={value}"\n', f"environment:\n  NOEMA_MODEL_HARNESS_CONFIG: {value}\n"):
                self.assertTrue(violations(text, self.OVERLAY), text)

    def test_a_plain_file_name_in_the_folder_is_accepted_in_both_spellings(self) -> None:
        for text in ('environment:\n  - "NOEMA_MODEL_HARNESS_CONFIG=/etc/noema/provider_modes/free_text_params.json"\n', "environment:\n  NOEMA_MODEL_HARNESS_CONFIG: /etc/noema/provider_modes/free_text_params.json\n"):
            self.assertEqual(violations(text, self.OVERLAY), [], text)

    def test_the_a1233_line_is_not_widened_by_the_overlay_rule(self) -> None:
        line = "      NOEMA_MODEL_HARNESS_CONFIG: /etc/noema/provider_modes/m.json\n"
        self.assertTrue(violations(line, "deploy/compose/bench-model.yml"))
        self.assertTrue(violations("      NOEMA_MODEL_HARNESS_CONFIG: /run/harness/harness.json\n", self.OVERLAY), "the A1233 value is not the overlay's")


if __name__ == "__main__":
    unittest.main()
