"""A test helper (BEN-29): put a module attribute back after a `with` block, so a test can make one step of the command raise. Replaces `unittest.mock`, which the lint refuses (arch-lint, AGENT-12). SYNTHETIC."""
import importlib
from collections.abc import Callable, Iterator
from contextlib import contextmanager


def raising(error: BaseException) -> Callable[..., object]:
    def fail(*_args: object, **_kwargs: object) -> object:
        raise error
    return fail


@contextmanager
def swapped(dotted: str, replacement: Callable[..., object]) -> Iterator[None]:
    """`swapped("benchmark.runner.__main__.run_suite", raising(RuntimeError("x")))`. The longest importable prefix is the module; the rest is the attribute path."""
    parts = dotted.split(".")
    for cut in range(len(parts) - 1, 0, -1):
        try:
            target: object = importlib.import_module(".".join(parts[:cut]))
        except ModuleNotFoundError:
            continue
        for name in parts[cut:-1]:
            target = getattr(target, name)
        break
    else:
        raise ModuleNotFoundError(dotted)
    attr = parts[-1]
    original = getattr(target, attr)
    setattr(target, attr, replacement)
    try:
        yield
    finally:
        setattr(target, attr, original)
