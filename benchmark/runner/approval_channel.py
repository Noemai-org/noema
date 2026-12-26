"""US-18 (A2274; TRU-07, TRU-15; REQ-TRU-009; INV-25): the bench's second person approves on a channel of their own. SYNTHETIC.

The core takes an approver's ACCEPT only with a separate token from that channel, bound to one decision, one packet and one confirmation request, after a fresh login. The person reads the packet with their own session on the public
route; the packet names the decision and its own hash. It does not carry the hash of the confirmation request, and no public route gives it (an open decision, OD-P-340): the enterprise's channel would have to be told it. Here the script that
runs the cases stands for that message: it keeps a file of `confirmation request|binding hash|matter`, one line each, and this module only reads it. Nothing here reaches the core's database, and the token says nothing the person did not read."""
import re
import time
from collections.abc import Callable
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

from benchmark.runner.env import EnvironmentUnavailable

_BINDING = re.compile(r"sha256:[0-9a-f]{64}")


@dataclass
class ApprovalChannel:
    told: Path  # what the channel was told: `confirmation request|binding hash|matter`
    methods: list[str]  # the factors of the person's login; the pack says which count
    lifetime_s: int  # how long the token lives: approved for the bench alone, no default (AGENT-16)
    wait_s: float = 30.0
    sleep: Callable[[float], None] = time.sleep
    now: Callable[[], float] = field(default=time.time)

    def approve(self, sessions: Any, who: str, packet: dict[str, Any]) -> str:
        """The token of `who` for exactly the packet they read."""
        bound = (str(packet["decision_id"]), str(packet["packet_hash"]), self._binding(str(packet["confirmation_request_id"])))
        self.sleep(1 - self.now() % 1)  # a login must be after the request, and the token tells whole seconds: the next one is after it
        return str(sessions.approval_token_for(who, self.methods, bound=bound, ttl_s=self.lifetime_s))

    def request_of(self, correlation_id: str) -> str:
        """The one request that waits for a second person in this matter. The customer's own stream need not show it, and never two are guessed between."""
        return self._told(2, correlation_id)[0]

    def _binding(self, request: str) -> str:
        binding = self._told(0, request)[1]
        if _BINDING.fullmatch(binding):
            return binding
        raise EnvironmentUnavailable("approval-channel", "the approver's channel was told of a confirmation request without its hash")

    def _told(self, column: int, value: str) -> list[str]:
        for _ in range(max(1, int(self.wait_s))):
            lines = self.told.read_text(encoding="utf-8").splitlines() if self.told.is_file() else []
            found = [parts for parts in (line.split("|") for line in lines) if len(parts) == 3 and all(parts) and parts[column] == value]
            if len(found) == 1:
                return found[0]
            if found:
                break
            self.sleep(1)
        raise EnvironmentUnavailable("approval-channel", "the approver's channel was not told of this confirmation request")
