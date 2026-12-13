"""Deliver only fixed workload secret fields using the protected App loader account."""

import base64
import http.client
import json
from pathlib import Path
import re
import subprocess
from urllib.parse import urlsplit

import release_profile as profiles
from redis_acl import render
NOTIFICATION_KEYS={"NOTIFICATION_DATABASE_URL"}

KEYS = {
    "auth-service-runtime": {
        "DATABASE_PASSWORD",
        "REDIS_PASSWORD",
        "JWT_ACCESS_SECRET",
        "JWT_REFRESH_SECRET",
        "MINIO_ACCESS_KEY",
        "MINIO_SECRET_KEY",
        "SMTP_USERNAME",
        "SMTP_PASSWORD",
        "SMTP_HOST",
        "SMTP_PORT",
        "SMTP_SECURITY",
        "SMTP_FROM",
        "APP_FRONTEND_URL",
        "MINIO_PUBLIC_URL",
    },
    "problem-service-runtime": {
        "DATABASE_PASSWORD",
        "REDIS_PASSWORD",
        "MINIO_ACCESS_KEY",
        "MINIO_SECRET_KEY",
    },
    "submission-service-runtime": {
        "DATABASE_PASSWORD",
        "REDIS_PASSWORD",
        "SSE_TICKET_SECRET",
        "SSE_ALLOWED_ORIGIN",
    },
    "minio-runtime": {"MINIO_ROOT_USER", "MINIO_ROOT_PASSWORD"},
    "postgres-runtime": {"POSTGRES_PASSWORD"},
}
AUTH_PRIVATE_DSN_ROLES = {
    "AUTH_PRIVATE_DATABASE_URL": "auth_email_recipient_service",
    "AUTH_PRIVATE_REVIEW_DATABASE_URL": "auth_review_account_service",
    "AUTH_PRIVATE_DIRECTORY_DATABASE_URL": "auth_directory_service",
}
AUTH_PRIVATE_SECRET = "auth-private-runtime"
AUTH_PRIVATE_KEYS = set(AUTH_PRIVATE_DSN_ROLES) | {
    "AUTH_PRIVATE_NOTIFICATION_URI", "AUTH_PRIVATE_PROBLEM_URI",
    "tls.crt", "tls.key", "client-ca.crt", "directory-signing-key",
}

OBSERVABILITY_KEYS = {
    "grafana-runtime": {"GF_SECURITY_ADMIN_USER", "GF_SECURITY_ADMIN_PASSWORD"},
    "observability-operator-ca": {"ca.crt"},
    "observability-operator-tls": {"tls.crt", "tls.key"},
}


def generate_observability(values):
    if set(values) != set(OBSERVABILITY_KEYS):
        raise ValueError("exact observability secret inventory required")
    for name, keys in OBSERVABILITY_KEYS.items():
        if set(values[name]) != keys or any(not isinstance(v, str) or not v or "\0" in v for v in values[name].values()):
            raise ValueError("unexpected observability secret fields")
    if len(values["grafana-runtime"]["GF_SECURITY_ADMIN_PASSWORD"]) < 24:
        raise ValueError("managed Grafana bootstrap credential required")
    for name, key in (("observability-operator-ca", "ca.crt"), ("observability-operator-tls", "tls.crt")):
        if not values[name][key].startswith("-----BEGIN CERTIFICATE-----"):
            raise ValueError("managed operator TLS certificate required")
    if "PRIVATE KEY-----" not in values["observability-operator-tls"]["tls.key"]:
        raise ValueError("managed operator server key required")
    return values


def generate(values,contract_version=1):
    selected=dict(KEYS)
    if profiles.version(contract_version)==3:selected["notification-service-runtime"]=NOTIFICATION_KEYS
    def require_distinct(items):
        if any(len(s) < 16 for s in items) or len(set(items)) != len(items):
            raise ValueError("expected distinct managed credentials")

    result = {}
    for name, keys in selected.items():
        item = values[name]
        if set(item) != keys or any(
            not isinstance(v, str) or not v or "\0" in v for v in item.values()
        ):
            raise ValueError("unexpected fields in " + name)
        result[name] = dict(item)
    if contract_version==3:
        # Full DSN stays in the private loader; never log it. Go also verifies TLS/config/role after connect.
        dsn=result["notification-service-runtime"]["NOTIFICATION_DATABASE_URL"]
        tokens=dsn.split();pairs=[part.split('=',1) for part in tokens]
        if any(len(pair)!=2 for pair in pairs) or len({pair[0] for pair in pairs})!=len(pairs):raise ValueError("duplicate/invalid Notification DSN field")
        values=dict(pairs);expected={"host":"postgres.astracode-app.svc","port":"5432","dbname":"notification_db","user":"notification_service","sslmode":"verify-full","sslrootcert":"/run/astra/pg-ca/ca.crt"}
        if set(values)!=set(expected)|{"password"} or any(values.get(k)!=v for k,v in expected.items()) or not re.fullmatch('[a-f0-9]{64}',values.get('password','')):raise ValueError("Notification requires fixed owning target and verified managed TLS")
        if values['password'] in [result[o+'-service-runtime']['DATABASE_PASSWORD'] for o in ('auth','problem','submission')]:raise ValueError("Notification database credential must be distinct")
    owners = ("auth", "problem", "submission")
    require_distinct(
        [result[o + "-service-runtime"]["DATABASE_PASSWORD"] for o in owners]
        + [result["postgres-runtime"]["POSTGRES_PASSWORD"]]
    )
    require_distinct(
        [
            result[o + "-service-runtime"]["MINIO_SECRET_KEY"]
            for o in ("auth", "problem")
        ]
        + [result["minio-runtime"]["MINIO_ROOT_PASSWORD"]]
    )
    auth = result["auth-service-runtime"]
    require_distinct(
        [
            auth["JWT_ACCESS_SECRET"],
            auth["JWT_REFRESH_SECRET"],
            result["submission-service-runtime"]["SSE_TICKET_SECRET"],
        ]
    )
    result["redis-runtime"] = {
        "users.acl": render(
            {o: result[o + "-service-runtime"]["REDIS_PASSWORD"] for o in owners}
        ).decode()
    }
    key = (
        base64.urlsafe_b64encode(auth["JWT_ACCESS_SECRET"].encode())
        .decode()
        .rstrip("=")
    )
    result["envoy-jwk"] = {
        "symmetric.json": json.dumps(
            {"keys": [{"kty": "oct", "k": key, "alg": "HS256", "use": "sig"}]}
        )
    }
    return result


def read_vault(host, name, access, allowed=None):
    if (
        not re.fullmatch(r"[a-z][a-z0-9-]{1,22}[a-z0-9]\.vault\.azure\.net", host)
        or name not in (KEYS if allowed is None else allowed)
    ):
        raise ValueError("unexpected vault or object")
    conn = http.client.HTTPSConnection(host, timeout=5)
    try:
        conn.request(
            "GET",
            f"/secrets/{name}?api-version=7.4",
            headers={"Authorization": "Bearer " + access},
        )
        response = conn.getresponse()
        if response.status != 200:
            raise RuntimeError("managed secret unavailable")
        raw = response.read(32769)
        if len(raw) > 32768:
            raise ValueError("oversize managed secret")
        return json.loads(json.loads(raw)["value"])
    finally:
        conn.close()


def deliver_runtime(settings, access):
    profile=profiles.version(settings)
    names=set(KEYS)|({"notification-service-runtime"} if profile==3 else set())
    data=generate({name:read_vault(settings["vault_host"],name,access,names) for name in names},profile)
    deliver_data(data)


def private_database_password(value, database, role):
    pairs = [item.split("=", 1) for item in value.split()]
    if any(len(pair) != 2 for pair in pairs) or len({pair[0] for pair in pairs}) != len(pairs):
        raise ValueError("duplicate or invalid private DSN field")
    dsn = dict(pairs)
    expected = {"host": "postgres.astracode-app.svc", "port": "5432", "dbname": database,
                "user": role, "sslmode": "verify-full", "sslrootcert": "/run/astra/pg-ca/ca.crt"}
    password = dsn.get("password", "")
    if (set(dsn) != set(expected) | {"password"} or
            any(dsn.get(key) != value for key, value in expected.items()) or
            not re.fullmatch("[a-f0-9]{64}", password)):
        raise ValueError("private role, target or credential mismatch")
    return password


def validate_private_identity(identity):
    uri = urlsplit(identity)
    if (len(identity) > 256 or uri.scheme != "spiffe" or not uri.hostname or not uri.path or
            uri.username is not None or uri.port is not None or "?" in identity or "#" in identity):
        raise ValueError("invalid private workload identity")


def validate_private_tls(values):
    for key in ("tls.crt", "client-ca.crt"):
        if not values[key].startswith("-----BEGIN CERTIFICATE-----"):
            raise ValueError("private TLS certificates required")
    if "PRIVATE KEY-----" not in values["tls.key"]:
        raise ValueError("private TLS key required")


def generate_auth_private(values, public_password):
    if set(values) != AUTH_PRIVATE_KEYS or any(not isinstance(v, str) or not v or "\0" in v for v in values.values()):
        raise ValueError("unexpected Auth private secret fields")
    passwords = {public_password}
    for key, role in AUTH_PRIVATE_DSN_ROLES.items():
        password = private_database_password(values[key], "auth_db", role)
        if password in passwords:
            raise ValueError("Auth private credentials must be distinct")
        passwords.add(password)
    identities = {values[key] for key in ("AUTH_PRIVATE_NOTIFICATION_URI", "AUTH_PRIVATE_PROBLEM_URI")}
    if len(identities) != 2:
        raise ValueError("distinct Auth private caller identities required")
    for identity in identities:
        validate_private_identity(identity)
    validate_private_tls(values)
    encoded = values["directory-signing-key"].strip()
    if len(encoded) != 44 or len(base64.b64decode(encoded, validate=True)) != 32:
        raise ValueError("invalid Auth Directory signing key")
    return {AUTH_PRIVATE_SECRET: values}


def deliver_auth_review(settings, access):
    public = read_vault(settings["vault_host"], "auth-service-runtime", access)
    values = read_vault(settings["vault_host"], AUTH_PRIVATE_SECRET, access, {AUTH_PRIVATE_SECRET})
    key = "AUTH_PRIVATE_REVIEW_DATABASE_URL"
    if set(values) != {key, "AUTH_PRIVATE_PROBLEM_URI", "tls.crt", "tls.key", "client-ca.crt"} or any(
            not isinstance(v, str) or not v or "\0" in v for v in values.values()):
        raise ValueError("unexpected review-only Auth fields")
    if private_database_password(values[key], "auth_db", AUTH_PRIVATE_DSN_ROLES[key]) == public["DATABASE_PASSWORD"]:
        raise ValueError("review login must be distinct")
    validate_private_identity(values["AUTH_PRIVATE_PROBLEM_URI"])
    validate_private_tls(values)
    deliver_data({AUTH_PRIVATE_SECRET: values}, initial_only=True)


def deliver_auth_private(settings, access):
    public = read_vault(settings["vault_host"], "auth-service-runtime", access)
    values = read_vault(settings["vault_host"], AUTH_PRIVATE_SECRET, access, {AUTH_PRIVATE_SECRET})
    deliver_data(generate_auth_private(values, public["DATABASE_PASSWORD"]))


SUBMISSION_REVIEW_SECRET = "submission-review-solve-runtime"
SUBMISSION_REVIEW_KEYS = {"SUBMISSION_PRIVATE_REVIEW_DATABASE_URL", "SUBMISSION_PRIVATE_PROBLEM_URI",
                          "tls.crt", "tls.key", "client-ca.crt"}


def generate_submission_review(values, public_password):
    if set(values) != SUBMISSION_REVIEW_KEYS or any(
        not isinstance(v, str) or not v or "\0" in v for v in values.values()
    ):
        raise ValueError("unexpected Submission review secret fields")
    password = private_database_password(values["SUBMISSION_PRIVATE_REVIEW_DATABASE_URL"],
                                         "submission_db", "submission_review_solve_service")
    if password == public_password:
        raise ValueError("Submission review credential must be distinct")
    validate_private_identity(values["SUBMISSION_PRIVATE_PROBLEM_URI"])
    validate_private_tls(values)
    return {SUBMISSION_REVIEW_SECRET: values}


def deliver_submission_review(settings, access):
    public = read_vault(settings["vault_host"], "submission-service-runtime", access)
    values = read_vault(settings["vault_host"], SUBMISSION_REVIEW_SECRET, access, {SUBMISSION_REVIEW_SECRET})
    deliver_data(generate_submission_review(values, public["DATABASE_PASSWORD"]), initial_only=True)


def deliver_observability(settings, access):
    # Separate explicit operation. Missing telemetry credentials never prevent
    # the existing core secret delivery/startup path.
    values = {name: read_vault(settings["vault_host"], name, access, OBSERVABILITY_KEYS)
              for name in OBSERVABILITY_KEYS}
    deliver_data(generate_observability(values))


QUIZ_TLS = {
    "problem-community-client-tls": {"tls.crt", "tls.key", "auth-ca.crt", "submission-ca.crt"},
    "kafka-broker-tls": {"broker.p12", "client-ca.p12", "broker.properties"},
    "kafka-topic-init-tls": {"keystore.p12", "truststore.p12", "client.properties"},
    **{"kafka-" + client + "-tls": {"tls.crt", "tls.key", "ca.crt"}
       for client in ("notification", "problem", "submission", "judge")},
}


def deliver_quiz_tls(settings, access, name):
    expected = QUIZ_TLS[name]
    values = read_vault(settings["vault_host"], name, access, {name})
    if not isinstance(values, dict) or set(values) != expected:
        raise ValueError("unexpected TLS binding fields")
    fields = {}
    for key, value in values.items():
        if not isinstance(value, str) or not value.strip() or "\0" in value:
            raise ValueError("invalid TLS binding")
        if key.endswith(".p12"):
            binary = base64.b64decode(value, validate=True)
            if base64.b64encode(binary).decode() != value:
                raise ValueError("noncanonical PKCS12 encoding")
            fields[key] = binary
        else:
            if key.endswith(".crt") and not value.startswith("-----BEGIN CERTIFICATE-----"):
                raise ValueError("expected certificate")
            if (key == "tls.key") != ("PRIVATE KEY-----" in value):
                raise ValueError("unexpected private key placement")
            fields[key] = value
    deliver_data({name: fields}, initial_only=True)


def deliver_data(data, *, initial_only=False):
    for name, fields in data.items():
        namespace = "astracode-judge" if name == "kafka-judge-tls" else "astracode-app"
        argv = [
            "/usr/local/bin/k3s",
            "kubectl",
            "--kubeconfig=/etc/astracode/secret-loader.kubeconfig",
            "--request-timeout=5s",
            "-n",
            namespace,
        ]

        def read_secret():
            raw = subprocess.check_output(
                [*argv, "get", "secret/" + name, "-o", "json"], stderr=subprocess.DEVNULL, timeout=8
            )
            obj = json.loads(raw)
            if initial_only:
                meta = obj.get("metadata", {})
                if (obj.get("type") != "Opaque" or meta.get("name") != name or
                        meta.get("namespace") != namespace or not meta.get("resourceVersion") or
                        not meta.get("uid") or meta.get("ownerReferences") or meta.get("deletionTimestamp")):
                    raise ValueError("unexpected Secret ownership")
            return obj

        old = read_secret()
        encoded = {k: base64.b64encode(v if isinstance(v, bytes) else v.encode()).decode()
                   for k, v in fields.items()}
        if encoded == (old.get("data") or {}):
            continue
        if initial_only and old.get("data"):
            raise ValueError("refuse to replace an existing binding")
        patch = {
            "metadata": {"resourceVersion": old["metadata"]["resourceVersion"]},
            "data": dict(dict.fromkeys((old.get("data") or {}).keys()), **encoded),
        }
        subprocess.run(
            [
                *argv,
                "patch",
                "secret/" + name,
                "--type=merge",
                "--patch-file=/dev/stdin",
                "-o",
                "name",
            ],
            input=json.dumps(patch).encode(),
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            check=True,
            timeout=8,
        )

        if initial_only:
            current = read_secret()
            if current["metadata"]["uid"] != old["metadata"]["uid"] or current.get("data") != encoded:
                raise RuntimeError("Secret readback mismatch")


if __name__ == "__main__":
    import argparse
    from host_services import identity_token

    parser = argparse.ArgumentParser()
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--observability", action="store_true")
    mode.add_argument("--auth-review", action="store_true")
    mode.add_argument("--auth-private", action="store_true")
    mode.add_argument("--submission-review", action="store_true")
    mode.add_argument("--quiz-tls", choices=sorted(QUIZ_TLS))
    args = parser.parse_args()
    settings = json.loads(Path("/etc/astracode/secret-loader.json").read_text())
    access = identity_token(settings["loader_client_id"], "https://vault.azure.net")
    if args.quiz_tls:
        deliver_quiz_tls(settings, access, args.quiz_tls)
        raise SystemExit(0)
    if args.auth_review:
        deliver = deliver_auth_review
    elif args.auth_private:
        deliver = deliver_auth_private
    elif args.submission_review:
        deliver = deliver_submission_review
    elif args.observability:
        deliver = deliver_observability
    else:
        deliver = deliver_runtime
    deliver(settings, access)
