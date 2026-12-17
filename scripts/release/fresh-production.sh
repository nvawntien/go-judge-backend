#!/usr/bin/env bash
# Offline only. Use a disposable PostgreSQL process within the selected migration image.
set -euo pipefail
umask 077
work=$(mktemp -d /dev/shm/astra-db.XXXXXXXX)
trap 'rm -rf -- "$work"' EXIT
image=$(jq -er '.images.migrate' "${1:-infra/kubernetes/gitops/staging/release.json}")
[[ $image =~ ^ghcr.io/nvawntien/astracode/migrate@sha256:[a-f0-9]{64}$ ]]
openssl req -new -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=postgres.astracode-app.svc \
  -addext subjectAltName=DNS:postgres.astracode-app.svc -keyout "$work/key" -out "$work/crt" 2>/dev/null
chmod 444 "$work/crt"
# A restrictive checkout umask must not prevent uid 70 from reading the
# rehearsal sources. Keep the outer directory private and mount only code.
src=$work/managed
install -d -m 0755 "$src" "$src/tests"
install -m 0644 infra/postgres/managed/{first-install,coordinator,bootstrap-host}.py infra/postgres/managed/*.sql "$src/"
install -m 0644 services/auth/ops/first-admin.{py,sql} "$src/tests/"
install -m 0644 infra/postgres/managed/tests/fresh-production.py "$src/tests/"
# File descriptors carry only an ephemeral test server key into isolated tmpfs.
docker run --rm -i --network none --add-host postgres.astracode-app.svc:127.0.0.1 \
 -e TEST_INTERRUPTION="${TEST_INTERRUPTION:-0}" --user 70:70 --read-only --cap-drop ALL --security-opt no-new-privileges \
 --tmpfs /tmp:rw,noexec,nosuid,size=768m,mode=1777 \
 -v "$work/crt:/run/astra/pg-ca/ca.crt:ro" -v "$work/crt:/etc/astracode/postgres-ca.crt:ro" \
 --tmpfs /run/astra/control:rw,noexec,nosuid,uid=70,gid=70,mode=0700 \
 --tmpfs /run/astra/provision:rw,noexec,nosuid,uid=70,gid=70,mode=0700 \
 -v "$src/first-install.py:/platform/first-install.py:ro" -v "$src/coordinator.py:/platform/coordinator.py:ro" \
 -v "$src:/managed:ro" -e PYTHONPATH=/managed:/platform --entrypoint sh "$image" -ec '
umask 077
cat >/tmp/key
initdb -D /tmp/pg --auth-host=scram-sha-256 --auth-local=trust --no-locale -E UTF8 >/dev/null
pg_ctl -D /tmp/pg -o "-k /tmp -h 127.0.0.1 -c ssl=on -c ssl_cert_file=/run/astra/pg-ca/ca.crt -c ssl_key_file=/tmp/key" -l /tmp/postgres.log -w start
python3 -B /managed/tests/fresh-production.py
' <"$work/key"
