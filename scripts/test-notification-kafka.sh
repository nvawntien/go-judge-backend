#!/usr/bin/env bash
# Same owning fixture supervisor, lock, caps, deadline and independently verified cleanup.
set -euo pipefail
set +x
umask 077
cd "$(dirname "$0")/.."
[[ ${SLICE:-moderation-kafka} == moderation-kafka ]] || { echo 'Unknown registered Notification Kafka slice.' >&2; exit 2; }
export SLICE=moderation-kafka
exec python3 scripts/notification/postgres_fixture.py
