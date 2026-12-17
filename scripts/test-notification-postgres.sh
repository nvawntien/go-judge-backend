#!/usr/bin/env bash
# Every supported invocation enters the same lock/deadline supervisor. No recursive enrollment bypass.
set -euo pipefail
set +x
umask 077
cd "$(dirname "$0")/.."
exec python3 scripts/notification/postgres_fixture.py
