"""Read public leaves only through the existing protected operator context."""
import argparse
import base64
from datetime import datetime, timezone
import json
from pathlib import Path
import subprocess
import sys


def inventory(folder):
    import yaml

    names = set()
    for filename in ("workloads.yaml", "notification.yaml"):
        for obj in yaml.safe_load_all((folder/filename).read_bytes()):
            if obj["kind"] not in ("Deployment", "Job"):
                continue
            for volume in obj["spec"]["template"]["spec"].get("volumes", []):
                secret = volume.get("secret", {}).get("secretName", "")
                if secret.endswith("-tls"):
                    names.add((obj["metadata"]["namespace"], secret))
    if not names:
        raise ValueError("empty leaf inventory")
    return sorted(names)


def inspect(names, hours):
    from cryptography import x509

    failed = False
    now = datetime.now(timezone.utc)
    for namespace, name in names:
        try:
            raw = subprocess.check_output(
                ["k3s", "kubectl", "-n", namespace, "get", "secret", name, "-o",
                 r"jsonpath={.data.tls\.crt}{.data.cert\.pem}"],
                timeout=10, stderr=subprocess.DEVNULL)
            cert = x509.load_pem_x509_certificate(base64.b64decode(raw, validate=True))
            if hasattr(cert, "not_valid_before_utc"):
                start, end = cert.not_valid_before_utc, cert.not_valid_after_utc
            else:
                start = cert.not_valid_before.replace(tzinfo=timezone.utc)
                end = cert.not_valid_after.replace(tzinfo=timezone.utc)
            status = "INVALID" if not start <= now < end else (
                "RENEW" if (end-now).total_seconds() <= hours*3600 else "OK")
            print(name, status, end.strftime("%Y-%m-%dT%H:%MZ"))
            failed |= status != "OK"
        except (OSError, ValueError, subprocess.SubprocessError, AttributeError):
            print(name, "BLOCKED")
            failed = True
    return failed


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("snapshot", type=Path)
    parser.add_argument("--hours", type=int, default=12)
    args = parser.parse_args()
    if args.hours <= 0:
        parser.error("positive renewal horizon required")
    sys.exit(inspect(inventory(args.snapshot), args.hours))
