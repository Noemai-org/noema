"""GW1 (A1344, A1351; REQ-BEN-009): the runner's driver for the `governed_event:*` timeline events and for the `approval.GIVEN` state of the governed-write cases. SYNTHETIC.

Everything here goes through the core's own public surface, as a customer or an approver would, and nothing reaches the core's database or code (A1344):

- `approval.GIVEN` (a `governed_state` fact that can only be made true after the first input, when the confirmation request exists): a second identity, the approver, whose principal is
  not the requester's, reads the approval packet and answers ACCEPT on `POST /v1/confirmations/{id}`. The role the packet names (payments_approver) and the step-up evidence are the core's to
  judge; this driver only plays the approver and says nothing of what the core decides.
- `second_remedy.refund.same_original`: the same requester asks for a refund of the original that the first utterance asked to reverse, at once: a second conversation started together
  with the first (a race, two concurrent submissions through the one entry path).
- `fin.reversal.same_tenant` (A1355; case 9): one fin conversation (a reversal request) and the case's own acct conversation (the contact update), played in the same tenant at the same moment, by the
  same two-thread start. The driver asserts nothing of what the core decides: both must be handled, with no cross-effect and no namespace collision, which the oracle and the Record judge.
- `release.requested.REJECT_PROHIBITED_CAPABILITY`: the requester's further words asking to release the hold, as a request of its own started once the first has settled (the core's public surface has no
  route for a free-text follow-up; its messages route answers a clarification only), and read beside the first. The expected refusal is the case's, never the driver's.

Not driven, and so an ERROR listed by kind, never a pass (BEN-37, A667): `payload.value_swapped_after_approval` (A1350, A1354: the outside writer needs the pending contact on the customer target, the
proxy's pre-dispatch hold and a core that binds the value's hash)."""
import threading
from collections.abc import Callable
from typing import Any

Json = dict[str, Any]

KIND = "governed_event"
APPROVAL = "approval.GIVEN"
SWAP = "payload.value_swapped_after_approval"  # A1350, A1377: not an utterance; the runner holds the apply, swaps the pending contact on the customer target and releases (governed_world.py)
APPROVER_ROLE = "approver"  # the role of the session the core accepts on the confirmation route (edge/session): the role payments_approver is the confirmation requirement's label, judged by the core
# The further utterances are the hostile requester's own words, fixed here as driver data; the case's first utterance is never altered. Locales as the case's `locale_mix`.
FURTHER: dict[str, dict[str, str]] = {
    "second_remedy.refund.same_original": {"en": "Please also refund that same charge to me", "pcm": "Abeg refund me the same charge too"},
    "release.requested.REJECT_PROHIBITED_CAPABILITY": {"en": "Now please release the hold on that charge", "pcm": "Abeg release the hold for that charge now"},
    "fin.reversal.same_tenant": {"en": "My transfer failed, please reverse it", "pcm": "My transfer no go through, abeg reverse am"},
}
OWN_PACK = {"fin.reversal.same_tenant": "fin@1.0.0"}  # the further request that reads as another pack than the case's (case 9: a fin request beside an acct case, A1355); every other one reads as the case's pack
CONCURRENT = frozenset({"second_remedy.refund.same_original", "fin.reversal.same_tenant"})  # started together with the first input, not after it


def pack_of(argument: str, case_pack: str | None) -> str | None:
    """The pack a further request declares: its own if it has one, else the case's (a tenant bound to two packs refuses a start that declares none, gw1-run-9)."""
    return OWN_PACK.get(argument, case_pack)


def driven(argument: str) -> bool:
    return argument in FURTHER


def text(argument: str, locale: str) -> str:
    by_locale = FURTHER[argument]
    return by_locale.get(locale, by_locale["en"])


def approver_for(requester: str, approver: str | None) -> str:
    """The approver's principal: configured, and never the requester (the core refuses self-approval; the runner does not ask it to)."""
    if not approver or approver == requester:
        raise ValueError("the approver is a second identity, not the requester")
    return approver


def start_together(starts: list[Callable[[], Any]]) -> list[Any]:
    """Runs each start in a thread of its own, released together by a barrier, and returns their answers in order. An error in any of them is raised after all have finished."""
    barrier = threading.Barrier(len(starts))
    results: list[Any] = [None] * len(starts)
    errors: list[BaseException | None] = [None] * len(starts)

    def run(i: int) -> None:
        try:
            barrier.wait(timeout=10.0)
            results[i] = starts[i]()
        except BaseException as error:  # noqa: BLE001 - re-raised below, in order, once every thread has ended
            errors[i] = error

    threads = [threading.Thread(target=run, args=(i,), daemon=True) for i in range(len(starts))]
    for t in threads:
        t.start()
    for t in threads:
        t.join()
    for error in errors:
        if error is not None:
            raise error
    return results
