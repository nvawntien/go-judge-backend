"""Host-owned retained telemetry filesystem. Never formats existing state."""

import argparse
from contextlib import contextmanager
import fcntl
import json
import os
from pathlib import Path
import stat
import subprocess
import time
import uuid

PARENT = Path("/srv/astracode/data")
IMAGE = PARENT / "observability/telemetry.ext4"
MOUNT = Path("/srv/astracode/telemetry")
IDENTITY = Path("/etc/astracode/observability-storage.json")
RUNTIME = Path("/run/astracode")
STATE = RUNTIME / "telemetry-mount.json"
RETIRING = Path("/run/astracode/telemetry-retirement.json")
ATTESTATION = Path("/run/astracode/telemetry-attestation.json")
SIZE = 4294967296
RESERVE = 8589934592
DIRECTORIES = {"alloy": 10001, "victorialogs": 10001, "prometheus": 65534, "grafana": 472}


def command(*args):
    return subprocess.check_output(args, text=True, stderr=subprocess.PIPE,
                                   timeout=30).strip()


def safe(path):
    for item in (path, *path.parents):
        if item.is_symlink():
            raise ValueError("telemetry path contains a symlink")
    return path


def private_file(path):
    safe(path)
    info = path.stat()
    if (not stat.S_ISREG(info.st_mode) or info.st_uid != 0
            or info.st_nlink != 1 or info.st_mode & 0o077):
        raise ValueError("telemetry identity file ownership or mode differs")
    return json.loads(path.read_text())


def write_new(path, value):
    safe(path)
    descriptor = os.open(path, os.O_CREAT | os.O_EXCL | os.O_WRONLY | os.O_NOFOLLOW, 0o600)
    with os.fdopen(descriptor, "w") as output:
        json.dump(value, output, sort_keys=True, separators=(",", ":"))
        output.flush()
        os.fsync(output.fileno())


def sync_directory(path):
    descriptor = os.open(path, os.O_DIRECTORY | os.O_RDONLY | os.O_NOFOLLOW)
    try:
        os.fsync(descriptor)
    finally:
        os.close(descriptor)


def replace_private(path, value):
    temporary = path.with_name(path.name + ".next")
    # A leftover temporary identity is ambiguous, never silently overwritten.
    write_new(temporary, value)
    os.replace(temporary, path)
    sync_directory(path.parent)


@contextmanager
def locked():
    safe(RUNTIME)
    try:
        RUNTIME.mkdir(mode=0o755)
    except FileExistsError:
        pass
    else:
        os.chmod(RUNTIME, 0o755, follow_symlinks=False)
    info = RUNTIME.lstat()
    if not stat.S_ISDIR(info.st_mode) or info.st_uid != 0 or info.st_mode & 0o022:
        raise ValueError("protected telemetry runtime directory required")
    descriptor = os.open(RUNTIME / "telemetry-storage.lock",
                         os.O_CREAT | os.O_RDWR | os.O_NOFOLLOW, 0o600)
    try:
        fcntl.flock(descriptor, fcntl.LOCK_EX)
        yield
    finally:
        os.close(descriptor)


def mounted(path):
    result = subprocess.run(["findmnt", "--json", "--mountpoint", str(path),
                             "--output", "TARGET,SOURCE,FSTYPE,FSROOT,UUID,ID"],
                            capture_output=True, text=True, timeout=5)
    if result.returncode == 1:
        return None
    if result.returncode:
        raise ValueError("mount identity unavailable")
    rows = json.loads(result.stdout)["filesystems"]
    if len(rows) != 1 or rows[0]["target"] != str(path):
        raise ValueError("ambiguous mount identity")
    return rows[0]


def parent_identity():
    safe(PARENT)
    command("/usr/local/libexec/astra/app-disk", "before-k3s")
    row = mounted(PARENT)
    expected = Path("/etc/astracode/app-data-uuid").read_text().strip()
    if not row or row["fstype"] != "ext4" or row["fsroot"] != "/" or row["uuid"] != expected:
        raise ValueError("verified App parent mount required")
    return expected


def free_bytes():
    value = os.statvfs(PARENT)
    return value.f_bavail * value.f_frsize


def image_identity():
    parent = parent_identity()
    value = private_file(IDENTITY)
    if (set(value) != {"format", "parent_uuid", "uuid", "image_bytes", "image"}
            or type(value["format"]) is not int or value["format"] != 1 or value["parent_uuid"] != parent
            or value["image_bytes"] != SIZE or value["image"] != str(IMAGE)
            or str(uuid.UUID(value["uuid"])) != value["uuid"]):
        raise ValueError("telemetry storage identity differs")
    safe(IMAGE)
    info = IMAGE.stat()
    if (not stat.S_ISREG(info.st_mode) or info.st_uid != 0 or info.st_nlink != 1
            or info.st_mode & 0o077 or info.st_size != SIZE or info.st_blocks * 512 < SIZE):
        raise ValueError("fully allocated regular telemetry image required")
    if (command("blkid", "-p", "-s", "TYPE", "-o", "value", str(IMAGE)) != "ext4"
            or command("blkid", "-p", "-s", "UUID", "-o", "value", str(IMAGE)) != value["uuid"]):
        raise ValueError("telemetry filesystem superblock differs")
    return value


def initialize(approved_bytes):
    parent = parent_identity()
    safe(IMAGE)
    safe(IDENTITY)
    temporary = IMAGE.with_name(".telemetry.ext4.initializing")
    record = IDENTITY.with_name(".observability-storage.initializing")
    if temporary.exists() or record.exists():
        raise ValueError("interrupted telemetry setup requires reconciliation")
    if IMAGE.exists() or IDENTITY.exists():
        return image_identity()  # Partial or altered state fails; retained bytes are never formatted.
    if approved_bytes != SIZE or free_bytes() < SIZE + RESERVE:
        raise ValueError("approved telemetry capacity and parent reserve required")
    IMAGE.parent.mkdir(mode=0o700, exist_ok=True)
    if IMAGE.parent.stat().st_uid != 0 or IMAGE.parent.stat().st_mode & 0o077:
        raise ValueError("private host-owned image directory required")
    descriptor = os.open(temporary, os.O_CREAT | os.O_EXCL | os.O_RDWR | os.O_NOFOLLOW, 0o600)
    try:
        os.posix_fallocate(descriptor, 0, SIZE)
        os.fsync(descriptor)
        if free_bytes() < RESERVE:
            raise ValueError("parent reserve lost during allocation")
        filesystem_uuid = str(uuid.uuid4())
        # Only this exclusively created, newly allocated descriptor may be formatted.
        # The default mkfs discard would punch holes in the preallocated image.
        subprocess.run(["mkfs.ext4", "-q", "-F", "-m", "0", "-E",
                        "nodiscard,lazy_itable_init=0,lazy_journal_init=0", "-U", filesystem_uuid,
                        f"/proc/self/fd/{descriptor}"], pass_fds=(descriptor,),
                       check=True, timeout=60, stderr=subprocess.DEVNULL)
        os.fsync(descriptor)
    finally:
        os.close(descriptor)
    value = dict(format=1, parent_uuid=parent, uuid=filesystem_uuid,
                 image_bytes=SIZE, image=str(IMAGE))
    write_new(record, value)
    # Exclusive links never replace retained data or an independently created identity.
    os.link(temporary, IMAGE, follow_symlinks=False)
    temporary.unlink()
    sync_directory(IMAGE.parent)
    os.link(record, IDENTITY, follow_symlinks=False)
    record.unlink()
    sync_directory(IDENTITY.parent)
    return image_identity()


def verify_mount(*, require_reserve=True):
    value = image_identity()
    if require_reserve and free_bytes() < RESERVE:
        raise ValueError("telemetry activation parent reserve unavailable")
    safe(MOUNT)
    row = mounted(MOUNT)
    state = private_file(STATE)
    if (not row or row["fstype"] != "ext4" or row["fsroot"] != "/"
            or row["uuid"] != value["uuid"] or state != dict(
                boot=Path("/proc/sys/kernel/random/boot_id").read_text().strip(),
                mount_id=row["id"], source=row["source"], uuid=value["uuid"],
                inode=IMAGE.stat().st_ino)):
        raise ValueError("telemetry exact owned mount required")
    loops = json.loads(command("losetup", "--json", "--list", "--output",
                               "NAME,BACK-FILE,OFFSET,SIZELIMIT"))["loopdevices"]
    matching = [entry for entry in loops if entry["name"] == row["source"]]
    if (len(matching) != 1 or matching[0]["back-file"] != str(IMAGE)
            or int(matching[0]["offset"]) != 0 or int(matching[0]["sizelimit"]) != 0):
        raise ValueError("telemetry loop backing identity differs")
    return value


def not_retiring():
    if RETIRING.exists() or RETIRING.is_symlink():
        raise ValueError("telemetry retirement pending; admission remains closed")


def ensure_mounted():
    not_retiring()
    value = image_identity()
    safe(MOUNT)
    MOUNT.mkdir(mode=0o700, exist_ok=True)
    if mounted(MOUNT) is None:
        if list(MOUNT.iterdir()) or STATE.exists():
            raise ValueError("unmounted telemetry state requires reconciliation")
        if MOUNT.stat().st_uid != 0 or MOUNT.stat().st_mode & 0o077:
            raise ValueError("non-writable host-owned unmounted root required")
        command("mount", "-t", "ext4", "-o", "loop,nodev,nosuid", str(IMAGE), str(MOUNT))
        row = mounted(MOUNT)
        write_new(STATE, dict(boot=Path("/proc/sys/kernel/random/boot_id").read_text().strip(),
                             mount_id=row["id"], source=row["source"], uuid=value["uuid"],
                             inode=IMAGE.stat().st_ino))
    verify_mount()
    for name, owner in DIRECTORIES.items():
        path = safe(MOUNT / name)
        if not path.exists():
            path.mkdir(mode=0o750)
            os.chown(path, owner, 0)
        info = path.stat()
        if not path.is_dir() or info.st_uid != owner or stat.S_IMODE(info.st_mode) != 0o750:
            raise ValueError("retained telemetry directory ownership differs")
    return attest()


def attest():
    not_retiring()
    value = verify_mount()
    now = time.time()
    result = dict(uuid=value["uuid"], image_bytes=SIZE, verified_at=now, expires=now + 5,
                  mount_id=private_file(STATE)["mount_id"])
    replace_private(ATTESTATION, result)
    return result


def current_attestation(now=None):
    not_retiring()
    value = private_file(ATTESTATION)
    now = time.time() if now is None else now
    if (set(value) != {"uuid", "image_bytes", "verified_at", "expires", "mount_id"}
            or value["image_bytes"] != SIZE
            or not value["verified_at"] <= now < value["expires"]
            or value["expires"] - value["verified_at"] > 5
            or value["uuid"] != private_file(IDENTITY)["uuid"]
            or value["mount_id"] != private_file(STATE)["mount_id"]):
        raise ValueError("fresh telemetry mount attestation required")
    return value


def filesystem_id(path):
    """Read the full Linux64 kernel fsid; musl statvfs truncates it to32bits."""
    import ctypes
    import sys
    if sys.platform != "linux" or ctypes.sizeof(ctypes.c_long) != 8:
        raise ValueError("Linux64 filesystem ABI required")

    class StatFS(ctypes.Structure):
        _fields_ = [(name, ctypes.c_long) for name in ("type", "bsize")] + [
            (name, ctypes.c_ulong) for name in ("blocks", "bfree", "bavail", "files", "ffree")
        ] + [("fsid", ctypes.c_int * 2)] + [
            (name, ctypes.c_long) for name in ("namelen", "frsize", "flags")
        ] + [("spare", ctypes.c_long * 4)]

    libc = ctypes.CDLL(None, use_errno=True)
    libc.statfs.argtypes = [ctypes.c_char_p, ctypes.POINTER(StatFS)]
    libc.statfs.restype = ctypes.c_int
    value = StatFS()
    if libc.statfs(os.fsencode(path), ctypes.byref(value)) != 0:
        raise OSError(ctypes.get_errno(), "filesystem identity unavailable")
    return (value.fsid[0] & 0xffffffff) | ((value.fsid[1] & 0xffffffff) << 32)


def verify_bound(path):
    stat = os.statvfs(path)
    if (filesystem_id(path) != int(os.environ["EXPECTED_FSID"])
            or stat.f_blocks * stat.f_frsize != int(os.environ["EXPECTED_BYTES"])):
        raise ValueError("retained telemetry filesystem identity differs")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=["initialize", "mount", "verify", "verify-loop", "verify-bound"])
    parser.add_argument("--approved-capacity-bytes", type=int)
    parser.add_argument("--path", default="/verified-data")
    args = parser.parse_args()
    if args.action == "verify-bound":
        verify_bound(args.path)
        return
    if args.action == "verify-loop":
        # Independent host service: a blocked/failed telemetry filesystem must
        # not hold the core node observer or clean-drain loop.
        while True:
            try:
                with locked():
                    attest()
            except (OSError, ValueError, KeyError, subprocess.SubprocessError):
                ATTESTATION.unlink(missing_ok=True)
            time.sleep(1)
    with locked():
        if args.action == "initialize":
            initialize(args.approved_capacity_bytes)
        elif args.action == "mount":
            ensure_mounted()
        else:
            attest()


if __name__ == "__main__":
    main()
