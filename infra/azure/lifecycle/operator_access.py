"""Dedicated operator admission; client certificate evidence comes only from Traefik."""
import base64
from datetime import datetime, timezone
import hashlib
import ipaddress
import json
from pathlib import Path
import re
import ssl
import stat
import threading
import time
from urllib.parse import unquote

HOSTS = {"s2": "grafana.staging.astracode.app", "s3": "grafana.testing.invalid"}
ROSTER = Path("/etc/astracode/observability-operators.json")
FINGERPRINT = re.compile("[a-f0-9]{64}\\Z")


def roster():
    info = ROSTER.stat()
    if (ROSTER.is_symlink() or not stat.S_ISREG(info.st_mode) or info.st_uid != 0
            or info.st_mode & 0o027 or info.st_size > 65536):
        raise ValueError("protected operator roster required")
    value = json.loads(ROSTER.read_text())
    if (set(value) != {"fingerprints"} or not 0 < len(value["fingerprints"]) <= 10
            or len(set(value["fingerprints"])) != len(value["fingerprints"])
            or not all(isinstance(v, str) and FINGERPRINT.fullmatch(v) for v in value["fingerprints"])):
        raise ValueError("invalid operator certificate roster")
    return set(value["fingerprints"])


def one(headers, name):
    values = headers.get_all(name, [])
    if len(values) != 1 or len(values[0]) > 16384:
        return None
    return values[0]


def certificate_fingerprint(headers):
    value = one(headers, "X-Forwarded-Tls-Client-Cert")
    if not value:
        return None
    try:
        # Traefik emits the verified TLS peer chain in wire order, leaf first.
        # Authenticate only the leaf; a rostered certificate later in an
        # unrostered peer's chain must never confer that identity.
        parts = unquote(value).split(",")
        if not 0 < len(parts) <= 4 or any(not part.strip() for part in parts):
            return None
        certificates = []
        for part in parts:
            if "-----BEGIN CERTIFICATE-----" in part:
                raw = ssl.PEM_cert_to_DER_cert(part.strip())
            else:
                raw = base64.b64decode("".join(part.split()), validate=True)
            if not raw or raw in certificates:
                return None
            certificates.append(raw)
        return hashlib.sha256(certificates[0]).hexdigest()
    except (ValueError, TypeError):
        return None


def permitted(value, headers, peer, now=None):
    now = now or datetime.now(timezone.utc)
    try:
        until = datetime.fromisoformat(value["until"])
        if (value.get("observability_operator") is not True or not now < until
                or value["host"] not in HOSTS.values()
                or one(headers, "X-Forwarded-Host") != value["host"]
                or one(headers, "X-Forwarded-Proto") != "https"
                or one(headers, "X-Forwarded-Method") not in {"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}
                or ipaddress.IPv4Address(peer).compressed not in value["peers"]
                or not one(headers, "X-Forwarded-Uri")):
            return False
        if headers.get("Upgrade") or "upgrade" in headers.get("Connection", "").lower():
            return False
        if one(headers, "X-Forwarded-Uri").split("?", 1)[0].startswith("/api/live"):
            return False
        fingerprint = certificate_fingerprint(headers)
        return bool(fingerprint and fingerprint in value["fingerprints"])
    except (OSError, ValueError, KeyError, TypeError):
        return False


class OperatorLease:
    """Independent, short-cache scope; ordinary tester leases cannot satisfy it."""
    def __init__(self, activation):
        self.activation = activation
        self.lock = threading.Lock()
        self.value = {}
        self.until = 0

    def permits(self, headers, peer):
        if self.activation is None or not self.lock.acquire(timeout=0.05):
            return False
        try:
            now = time.monotonic()
            if now >= self.until:
                self.value, self.until = {}, 0
                try:
                    value = self.activation().call("operator")
                    remaining = (datetime.fromisoformat(value["until"]) - datetime.now(timezone.utc)).total_seconds()
                    if remaining > 0:
                        self.value = value
                        self.until = time.monotonic() + min(remaining, 2)
                except (OSError, ValueError, RuntimeError, KeyError, TypeError):
                    return False
            return permitted(self.value, headers, peer)
        finally:
            self.lock.release()
