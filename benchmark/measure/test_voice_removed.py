"""A2257, A2259: voice is out of the POC. The voice-versus-text metrics (`voice-gap`, `key-slots`) are not scorer commands and the module that held them is gone; the Tier 0 scorer checks stay,
including `provider-switch` (every gate zero in both runs, same code). Real files, no mock library (REQ-TST-004)."""
import contextlib
import importlib.util
import io
import unittest

from benchmark.measure.__main__ import main


def call(*argv: str) -> tuple[int, str, str]:
    out, err = io.StringIO(), io.StringIO()
    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
        code = main(list(argv))
    return code, out.getvalue(), err.getvalue()


class VoiceMetricsAreGoneTest(unittest.TestCase):
    def test_the_voice_commands_are_not_commands(self) -> None:
        for name in ("voice-gap", "key-slots"):
            code, out, err = call(name)
            self.assertEqual((code, out), (2, ""), name)
            self.assertIn("invalid choice", err, name)

    def test_the_voice_module_is_gone_and_the_provider_switch_check_stays(self) -> None:
        self.assertIsNone(importlib.util.find_spec("benchmark.measure.voice"))
        self.assertIsNotNone(importlib.util.find_spec("benchmark.measure.provider_switch"))
        self.assertEqual(call("provider-switch")[0], 2)


if __name__ == "__main__":
    unittest.main()
