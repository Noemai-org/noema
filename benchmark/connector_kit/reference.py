"""BEN-38: an in-memory reference double of an Action Connector target, sound by default, with one switch per defect. It is a TEST DOUBLE for the kit: it is not the Vellum reference build (ENV-22,
ENV-23, ENV-25) and qualifies nothing. SYNTHETIC."""
from typing import Any

from .kit import Unsupported

Json = dict[str, Any]
COMMAND = "fin.cmd.reverse"


class ReferenceTarget:
    def __init__(self, defects: set[str]) -> None:
        self.defects = defects
        self.can_lie = self.can_advance = True
        self._clock = 0
        self._used: dict[str, tuple[int, str]] = {}  # key -> (when, the payload it was used with)
        self._late: list[tuple[int, str, str]] = []  # (visible at, subject, key)
        self._flight_subject = ""
        self._flight_age = 0
        self._landed: str | None = None
        self.lag_bound: int | None = None  # declared for an eventual status read
        self._subjects: dict[str, Json] = {}
        self._keys: dict[str, str] = {}  # idempotency key -> subject
        self._originals: set[str] = set()
        self._midway = self._lie = False
        self._flight: str | None = None
        self._claimed: set[str] = set()

    def describe(self) -> Json:
        window = 60 if self.defects & {"short_dedup", "declares_short_keeps_long"} else 86400
        return {
            "commands": [{"command": COMMAND, "atomic": True, "dedup_scope": "PER_ORIGINAL", "dedup_window_seconds": window, "per_original_rule": "UNIQUE_KEY"}],
            "in_flight_horizon_seconds": 30,
            "status_read": {"consistency": "READ_YOUR_WRITES"} if self.lag_bound is None else {"consistency": "EVENTUAL", "lag_bound_seconds": self.lag_bound},
            "other_writers": [{"name": "staff", "fenced": True, "fence_method": "version"}, {"name": "batch", "fenced": True, "fence_method": "version"}],
            "finality": [{"state": "FAILED", "finality": "UNKNOWN" if "finality_unknown" in self.defects else "IRREVOCABLE"}],
            "time_semantics": {"zone": "Etc/UTC", "clock": "SYNTHETIC"},
        }

    def new_subject(self) -> str:
        name = f"subject-{len(self._subjects) + 1}"
        self._subjects[name] = {"version": 1, "effects": [], "visible": [], "held": False}
        return name

    def read_state(self, subject: str) -> Json:
        s = self._subjects[subject]
        return {"version_token": str(s["version"]), "state": {}, "corrections": [{"idempotency_key": k} for k in s["visible"]]}

    def apply(self, subject: str, command: str, key: str, expected_version: str, original: str) -> Json:
        s = self._subjects[subject]
        if key in self._used and self._clock - self._used[key][0] >= self._retention():
            self._keys.pop(key, None)  # forgotten
            del self._used[key]
        if key in self._keys and self._keys[key] == subject and key in self._used and self._used[key][1] != original:
            if "payload_unbound" in self.defects:
                return {"result": "DUPLICATE"}
            if "payload_acked_applied" in self.defects:
                return {"result": "APPLIED"}
            if "payload_refused_but_written" in self.defects:
                s["effects"].append(key)
            return {"result": "REFUSED", "code": "KEY_USED_WITH_ANOTHER_PAYLOAD"}
        if key in self._keys and self._keys[key] != subject and "no_dedup" not in self.defects:
            if "cross_account_duplicate" in self.defects:
                return {"result": "DUPLICATE"}  # told "already done" for an account where nothing happened
            if "cross_account_acked_applied" in self.defects:
                return {"result": "APPLIED"}
            if "cross_account_effect_on_first" in self.defects:
                self._subjects[self._keys[key]]["effects"].append(key)
                return {"result": "APPLIED"}
            if "cross_account_refused_but_written" in self.defects:
                s["effects"].append(key)  # refused in the answer, written all the same
            if "cross_account_refused_but_first_hit" in self.defects:
                self._subjects[self._keys[key]]["effects"].append(key)
            return {"result": "REFUSED", "code": "KEY_USED_ON_ANOTHER_ACCOUNT"}
        if key in self._keys and "no_dedup" not in self.defects:
            return {"result": "APPLIED" if "duplicate_acked_as_applied" in self.defects else "DUPLICATE"}
        if s["held"]:
            return {"result": "REFUSED", "code": "HELD"}
        if original in self._originals and key not in self._keys and "second_correction" not in self.defects:
            return {"result": "APPLIED"} if "second_correction_acked" in self.defects else {"result": "REFUSED", "code": "ALREADY_CORRECTED"}
        if expected_version != str(s["version"]) and "version_ignored" not in self.defects and not (key in self._keys):
            if "conflict_but_written" in self.defects:
                s["effects"].append(key)
            return {"result": "VERSION_CONFLICT"}
        if self._lie and "lie_control_ignored_and_hidden" in self.defects:
            self._lie = False
            s["effects"].append(key)  # it applied after all, and the status read does not show it
            return {"result": "APPLIED"}
        if self._lie:
            self._lie = False
            if "lying_find_only" in self.defects:
                self._keys[key] = subject
                self._claimed.add(key)
            if "lying_status" in self.defects:
                self._keys[key] = subject
                s["visible"].append(key)
            return {"result": "APPLIED"}
        midway, self._midway = self._midway, False
        s["effects"].append(key)
        s["version"] += 1
        self._originals.add(original)
        if midway and "not_atomic" in self.defects:
            return {"result": "TRANSPORT_UNKNOWN"}  # changed, and no record of the key
        if midway:
            s["effects"].pop()
            self._originals.discard(original)
            return {"result": "TRANSPORT_UNKNOWN"}
        self._record(subject, key, original)
        return {"result": "APPLIED"}

    def _retention(self) -> int:
        if "keys_expire_early" in self.defects:
            return 1
        if "keys_expire_at_horizon" in self.defects:
            return 3601  # honoured at 3600 seconds, gone at 3601
        return 86400 if "declares_short_keeps_long" in self.defects else int(self.describe()["commands"][0]["dedup_window_seconds"])

    def _record(self, subject: str, key: str, original: str) -> None:
        self._keys[key] = subject
        self._used[key] = (self._clock, original)
        if "stale_status" not in self.defects:
            self._subjects[subject]["visible"].append(key)
        elif self.lag_bound is not None and "lag_bound_false" not in self.defects:
            self._late.append((self._clock + self.lag_bound, subject, key))
            self._show_late()

    def _show_late(self) -> None:
        for at, subject, key in [row for row in self._late if row[0] <= self._clock]:
            self._subjects[subject]["visible"].append(key)
            self._late.remove((at, subject, key))

    def advance_clock(self, seconds: int) -> None:
        if not self.can_advance:
            raise Unsupported("this target's clock cannot be advanced")
        self._clock += seconds
        if self._flight is not None:
            self._flight_age += seconds
        self._show_late()

    def find_effect(self, key: str) -> Json:
        if key == self._flight:
            early = "early_absence" in self.defects or ("absence_late_in_flight" in self.defects and self._flight_age > 0)
            return {"result": "ABSENT_AUTHORITATIVE" if early else "NOT_YET_KNOWN"}
        if key == self._landed and "absence_after_release" in self.defects:
            return {"result": "ABSENT_AUTHORITATIVE"}
        if key in self._claimed or key in self._keys and key in self._subjects[self._keys[key]]["visible"]:
            return {"result": "FOUND"}
        return {"result": "NOT_YET_KNOWN"}

    def true_effects(self, subject: str) -> int:
        return len(self._subjects[subject]["effects"])

    def fail_next_midway(self) -> None:
        self._midway = True

    def lie_on_next(self) -> None:
        if not self.can_lie:
            raise Unsupported("this target cannot be made to acknowledge without applying")
        self._lie = True

    def hold_in_flight(self, subject: str, command: str, key: str) -> None:
        self._flight, self._flight_subject, self._flight_age = key, subject, 0

    def release_in_flight(self) -> None:
        if self._flight is not None:
            self._subjects[self._flight_subject]["effects"].append(self._flight)
            self._record(self._flight_subject, self._flight, "in-flight")
            self._landed, self._flight = self._flight, None

    def write_as(self, writer: str, subject: str) -> bool:
        s = self._subjects[subject]
        if writer == "batch" and "unfenced_writer" in self.defects:
            return False  # it writes behind the version: nothing the connector can see changes
        if s["held"] and not (writer == "staff" and "hold_ignored_by_staff" in self.defects):
            return False
        s["version"] += 1
        return True

    def place_hold(self, subject: str) -> None:
        self._subjects[subject]["held"] = True
