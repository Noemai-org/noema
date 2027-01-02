"""A deterministic stream of draws: SHA-256 of the seed, a label and a counter (INV-21). No `random`, no clock, no environment."""
import hashlib


class Stream:
    def __init__(self, seed: int, label: str) -> None:
        self._seed, self._label, self._i = seed, label, 0

    def _next(self) -> int:
        h = hashlib.sha256(f"{self._seed}|{self._label}|{self._i}".encode()).digest()
        self._i += 1
        return int.from_bytes(h[:8], "big")

    def below(self, n: int) -> int:
        if n <= 0:
            raise ValueError("below(n) needs n > 0")
        return self._next() % n

    def between(self, low: int, high: int) -> int:
        """An integer in [low, high]."""
        return low + self.below(high - low + 1)

    def pick[T](self, items: tuple[T, ...] | list[T]) -> T:
        return items[self.below(len(items))]
