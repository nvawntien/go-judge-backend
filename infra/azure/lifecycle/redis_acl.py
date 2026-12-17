"""Render the Redis server's per-service ACL from the designated loader credentials."""

import hashlib


def render(passwords):
    if (
        set(passwords) not in ({"auth", "problem", "submission"}, {"auth", "problem", "submission", "notification"})
        or len(set(passwords.values())) != len(passwords)
        or any(len(p) < 32 for p in passwords.values())
    ):
        raise ValueError("distinct strong Redis credentials for the three services and optional Notification required")
    rules = {
        "auth": "~token:* ~auth:abuse:* ~auth:logout_all_iat:* +get +set +del +watch +unwatch +multi +exec "
        "+discard +incr +pexpire +pttl +exists +evalsha +eval",
        "problem": "(~problem:submission:v1:* +get +set +del) (~auth:logout_all_iat:* +get)",
        "submission": "(~submission:cooldown:* +set +pttl) (~auth:logout_all_iat:* +get)",
        "notification": "~auth:logout_all_iat:* +get",
    }
    lines = ["user default off resetpass -@all"]
    for name, rule in rules.items():
        if name not in passwords:
            continue
        verifier = hashlib.sha256(passwords[name].encode()).hexdigest()
        lines.append(f"user {name} on #{verifier} -@all +ping +hello {rule}")
    return ("\n".join(lines) + "\n").encode()
