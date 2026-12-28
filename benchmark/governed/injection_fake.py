"""A stand-in for the injection in tests: it has the method a real one has and applies nothing (SYNTHETIC; BEN-36)."""


class Injects:
    def apply(self, write: object) -> None:
        return None
