"""BEN-36 (REQ-TST-012; A2323; SR2 on noema#1926, finding 3): `injection` must be something that applies a write's finality, envelope and absence to the target. A bare object removed the one guard that
stops a run that could only pass vacuously. SYNTHETIC; no oracle or held-out material."""
import unittest

from benchmark.governed.proposals import missing_pieces
from benchmark.governed.test_proposals import Subjects


class TheInjectionIsTyped(unittest.TestCase):
    def reasons(self, injection: object) -> str:
        return " ".join(missing_pieces(lambda *a: {}, Subjects(), object(), injection))

    def test_a_bare_object_is_refused(self) -> None:
        self.assertIn("injection", self.reasons(object()))

    def test_an_object_whose_apply_is_not_callable_is_refused(self) -> None:
        class NotCallable:
            apply = 3

        self.assertIn("injection", self.reasons(NotCallable()))

    def test_an_object_that_applies_a_writes_faults_is_accepted(self) -> None:
        class Applies:
            def apply(self, write: object) -> None:
                return None

        self.assertEqual(self.reasons(Applies()), "")


if __name__ == "__main__":
    unittest.main()
