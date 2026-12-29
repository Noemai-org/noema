"""One-shot step that makes the ops process's two anchor store identity files (REC-07; REQ-AUD-007, REQ-SEC-001; INV-29, AGENT-16, AGENT-13; A2390d).

The ops process reads two identities of the anchor store, a put-only writer and a read-only reader, each from one file with the shared checked reader (keyfiles.ReadFile): a regular file owned by the
process user, mode 0400, no link. Compose bind-mounts a host file at the host user's owner and mode and cannot change either, so this step runs once, as root, in a container with no network: for each
`<secret name>=<absolute file path>` of ANCHOR_INIT_FILES it reads the file secret from ANCHOR_INIT_SRC, checks it is the store document the loader accepts (the same strict shape as
record/anchor.LoadStoreSettings: schema_version "1.0", region, bucket, key_id and secret, nothing else), writes it at mode 0400 owned by ANCHOR_INIT_UID:ANCHOR_INIT_GID (the ops user, never root), and
checks the file by reading it as that user. Exactly two files: the second must be another identity than the first (another key_id and another secret). Every value is checked before anything is
written; a directory that holds anything but the files this step writes is refused; any problem exits non-zero and leaves no file behind. It prints only file names, never a value. SYNTHETIC local values."""
import json
import os
import re
import stat
import sys

SRC = os.environ.get("ANCHOR_INIT_SRC", "/run/secrets")
NAME = re.compile(r"^[a-z][a-z0-9_]{2,63}$")
REGION = re.compile(r"^[a-z]{2}(-[a-z]+)+-[0-9]$")
BUCKET = re.compile(r"^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$")
MEMBERS = {"schema_version", "region", "bucket", "key_id", "secret"}
MAX_BYTES = 4096  # the ops process's reader bound is the same (storeFileMaxBytes)
WRITTEN: list[str] = []


def fail(message: str) -> None:
    print(f"ops-anchor-init: {message}", file=sys.stderr)
    for path in WRITTEN:
        try:
            os.unlink(path)
        except FileNotFoundError:
            pass
    sys.exit(1)


def ident(name: str) -> int:
    raw = os.environ.get(name, "")
    if not raw.isdigit() or int(raw) == 0:
        fail(f"{name} must be the numeric id of a user that is not root")
    return int(raw)


def read_as(path: str, uid: int, gid: int) -> bytes | None:
    """The file's content read by the target user in a child, so this process keeps its own identity; None when that user cannot read it."""
    r, w = os.pipe()
    pid = os.fork()
    if pid == 0:
        code = 1
        try:
            os.close(r)
            if os.geteuid() == 0:
                os.setgroups([])
                os.setgid(gid)
                os.setuid(uid)
            with open(path, "rb") as f:
                os.write(w, f.read())
            code = 0
        except OSError:
            code = 1
        os._exit(code)
    os.close(w)
    data = b""
    while chunk := os.read(r, 65536):
        data += chunk
    os.close(r)
    _, status = os.waitpid(pid, 0)
    return data if os.waitstatus_to_exitcode(status) == 0 else None


def spec() -> list[tuple[str, str]]:
    found: list[tuple[str, str]] = []
    for item in os.environ.get("ANCHOR_INIT_FILES", "").split():
        name, _, path = item.partition("=")
        if not NAME.match(name) or not path.startswith("/") or ".." in path.split("/") or path.endswith("/"):
            fail("an entry of ANCHOR_INIT_FILES is not <secret name>=<absolute file path>")
        found.append((name, path))
    if len(found) != 2 or len({n for n, _ in found}) != 2 or len({p for _, p in found}) != 2:
        fail("ANCHOR_INIT_FILES must name exactly two files, the writer and the reader, each secret and each path once")
    return found


def document(raw: bytes) -> dict[str, str]:
    """The store document of record/anchor.LoadStoreSettings: strict members, no trailing data."""
    try:
        text = raw.decode("utf-8")
        doc, end = json.JSONDecoder().raw_decode(text)
    except (UnicodeDecodeError, ValueError):
        fail("a secret of ANCHOR_INIT_FILES is not a JSON document")
    if text[end:].strip():
        fail("a secret of ANCHOR_INIT_FILES carries data after the document")
    if not isinstance(doc, dict) or set(doc) != MEMBERS or any(not isinstance(v, str) or not v for v in doc.values()):
        fail("a secret of ANCHOR_INIT_FILES does not hold exactly the five members of a store identity, each a non-empty string")
    if doc["schema_version"] != "1.0" or not REGION.match(doc["region"]) or not BUCKET.match(doc["bucket"]):
        fail("a secret of ANCHOR_INIT_FILES names another schema version, or a region or bucket of the wrong shape")
    return doc


def main() -> None:
    uid, gid = ident("ANCHOR_INIT_UID"), ident("ANCHOR_INIT_GID")
    files = spec()
    values: dict[str, bytes] = {}
    docs: dict[str, dict[str, str]] = {}
    for name, _ in files:
        src = os.path.join(SRC, name)
        try:
            st = os.lstat(src)
            if not stat.S_ISREG(st.st_mode) or st.st_size == 0 or st.st_size > MAX_BYTES:
                fail("a secret of ANCHOR_INIT_FILES is not a regular file of a sane size")
            with open(src, "rb") as f:
                values[name] = f.read(MAX_BYTES + 1).strip()
        except OSError:
            fail("a secret of ANCHOR_INIT_FILES cannot be read")
        docs[name] = document(values[name])
    first, second = (docs[n] for n, _ in files)
    if first["key_id"] == second["key_id"] or first["secret"] == second["secret"]:
        fail("the two identities are not two: the reader must have its own key_id and secret")
    expected: dict[str, set[str]] = {}
    for _, path in files:
        expected.setdefault(os.path.dirname(path), set()).add(os.path.basename(path))
    for directory, names in expected.items():
        try:
            entries = os.listdir(directory)
        except OSError:
            fail("an output directory cannot be read")
        for entry in entries:
            full = os.path.join(directory, entry)
            if entry not in names or os.path.islink(full) or not os.path.isfile(full):
                fail("an output directory holds an entry this step does not write")
    for name, path in files:
        try:
            os.unlink(path)
        except FileNotFoundError:
            pass
        fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o400)
        WRITTEN.append(path)
        try:
            os.write(fd, values[name])
            os.fchown(fd, uid, gid)
            os.fchmod(fd, 0o400)
        finally:
            os.close(fd)
    for name, path in files:
        st = os.lstat(path)
        if not stat.S_ISREG(st.st_mode) or stat.S_IMODE(st.st_mode) != 0o400 or st.st_uid != uid:
            fail(f"{os.path.basename(path)} is not a regular file of mode 0400 owned by {uid}")
        if read_as(path, uid, gid) != values[name]:
            fail(f"{os.path.basename(path)} cannot be read as user {uid}")
        print(f"ops-anchor-init: {os.path.basename(path)} written, mode 0400, owner {uid}, readable by that user")


if __name__ == "__main__":
    main()
