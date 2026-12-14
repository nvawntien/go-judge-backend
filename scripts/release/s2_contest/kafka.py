"""No writes. Check protected operator material locally before native Secret delivery."""
from hashlib import sha256
from pathlib import Path
import ssl
import subprocess
import sys

ROOT = "a2f147d42f6d5b43cd0e60b3a552e6349e8db12d71ed0a3c544edc3c39f7a848"
JOBS = "judge.submission.jobs.contest"
EVENTS = "astracode.contest.events"
RESULTS = "astracode.submission.events"
TOPICS = {JOBS: 6, EVENTS: 3, RESULTS: 3}
# Keys identify workloads. Resolve the actual principal DNs from their validated leaves.
LITERAL = [
    ("submission", "Topic", "Write", JOBS),
    ("submission", "Topic", "Write", RESULTS),
    ("judge", "Topic", "Read", JOBS),
    ("contest", "Topic", "Write", EVENTS),
    ("contest", "Topic", "Read", RESULTS),
    ("contest", "Group", "Read", "contest-standings-v1"),
    ("notification", "Topic", "Read", EVENTS),
    ("notification", "Group", "Read", "notification-reminder-v1"),
] + [("topic-init", "Topic", op, topic) for topic in TOPICS for op in ("Create", "Describe")]


def openssl(*args):
    return subprocess.run(["openssl", *args], capture_output=True, check=True,
                          stdin=subprocess.DEVNULL, timeout=5).stdout.strip()


def check(directory):
    ca, cert, key = [directory / name for name in ("ca.crt", "tls.crt", "tls.key")]
    if any(p.is_symlink() or not p.is_file() for p in (ca, cert, key)) or key.stat().st_mode & 0o077:
        raise ValueError
    root = ssl.PEM_cert_to_DER_cert(ca.read_text().strip())
    if sha256(root).hexdigest() != ROOT or ca.read_bytes().count(b"-----BEGIN") != 1:
        raise ValueError
    if cert.read_bytes().count(b"-----BEGIN") != 1:
        raise ValueError
    openssl("verify", "-no-CApath", "-no-CAstore", "-CAfile", ca, "-purpose", "sslclient", cert)
    openssl("x509", "-in", cert, "-noout", "-checkend", "14400")
    if openssl("x509", "-in", cert, "-noout", "-subject", "-nameopt", "RFC2253") != b"subject=CN=contest":
        raise ValueError
    eku = openssl("x509", "-in", cert, "-noout", "-ext", "extendedKeyUsage")
    if eku.splitlines()[-1].strip() != b"TLS Web Client Authentication":
        raise ValueError
    if openssl("x509", "-in", cert, "-pubkey", "-noout") != openssl("pkey", "-in", key, "-pubout"):
        raise ValueError


if __name__ == "__main__":
    try:
        check(Path(sys.argv[1]))
    except Exception:
        raise SystemExit("Contest Kafka credential refused") from None
    print("Contest Kafka client verified")
