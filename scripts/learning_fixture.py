"""Loopback-only Auth and mailbox helpers for the Learning demo."""
import email
import re
import time
from pathlib import Path

import requests

root = Path("environment/.learning")
accounts = root / "accounts.json"
premium = (root / "migrations/submission/00004_practice_tracks.sql").is_file()
activity = (root / "migrations/learning/00003_activity.sql").is_file()
api = "http://127.0.0.1:%d/api/v1" % (8380 if activity else 8280 if premium else 8180)
mail_url = "http://127.0.0.1:%d/api/v2/messages" % (8325 if activity else 8225 if premium else 8125)
if (root / "migrations/learning/00004_design.sql").is_file():
    api = "http://127.0.0.1:9180/api/v1"
    mail_url = "http://127.0.0.1:9125/api/v2/messages"
session = requests.Session()
session.trust_env = False


def post(path, **kwargs):
    response = session.post(api + path, timeout=15, allow_redirects=False, **kwargs)
    if not 200 <= response.status_code < 300:
        raise RuntimeError(f"{path}: HTTP {response.status_code}")
    return response.json().get("data")


def register(name, password):
    address = name + "@example.test"
    post("/auth/register", json=dict(username=name, password=password, full_name="Learning Demo", email=address))
    for _ in range(40):
        messages = session.get(mail_url, timeout=3, allow_redirects=False).json()
        for msg in messages["items"]:
            mail = email.message_from_string(msg["Raw"]["Data"])
            if address not in mail["To"]:
                continue
            for part in mail.walk():
                body = part.get_payload(decode=True) or b""
                token = re.search(rb"#token=([a-zA-Z0-9_-]+)", body)
                if token:
                    post("/auth/email/verify", json={"token": token[1].decode()})
                    return
        time.sleep(.25)
    raise RuntimeError("local verification message missing")
