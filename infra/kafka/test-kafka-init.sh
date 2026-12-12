#!/usr/bin/env bash
set -euo pipefail

readonly SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
readonly TEMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TEMP_DIR"' EXIT

readonly MOCK_COMMAND="$TEMP_DIR/kafka-topics-mock"
readonly MOCK_LOG="$TEMP_DIR/arguments.log"
readonly INIT_SCRIPT="$TEMP_DIR/kafka-init.sh"
readonly COMMAND_CONFIG="$TEMP_DIR/client.properties"

cat >"$MOCK_COMMAND" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
printf 'CALL' >> "$KAFKA_MOCK_LOG"
for arg in "$@"; do
  printf '|%s' "$arg" >> "$KAFKA_MOCK_LOG"
done
printf '\n' >> "$KAFKA_MOCK_LOG"
MOCK
chmod +x "$MOCK_COMMAND"

sed "s|readonly KAFKA_TOPICS_COMMAND=\"/opt/bitnami/kafka/bin/kafka-topics.sh\"|readonly KAFKA_TOPICS_COMMAND=\"$MOCK_COMMAND\"|" \
  "$SCRIPT_DIR/kafka-init.sh" >"$INIT_SCRIPT"
chmod +x "$INIT_SCRIPT"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

run_init() {
  KAFKA_MOCK_LOG="$MOCK_LOG" "$@" bash "$INIT_SCRIPT"
}

: >"$MOCK_LOG"
run_init env -u KAFKA_TLS_ENABLED -u KAFKA_COMMAND_CONFIG || fail "plaintext compatibility run failed"
[[ $(wc -l <"$MOCK_LOG") -eq 5 ]] || fail "plaintext run did not issue five CLI calls"
if grep -q -- '--command-config' "$MOCK_LOG"; then
  fail "plaintext run unexpectedly passed a command config"
fi
grep -Fq 'CALL|--bootstrap-server|kafka:9092|--list' "$MOCK_LOG" || fail "readiness invocation changed"
grep -Fq 'CALL|--bootstrap-server|kafka:9092|--create|--if-not-exists|--topic|judge.submission.jobs|--partitions|6|--replication-factor|1' "$MOCK_LOG" || fail "jobs topic declaration changed"
grep -Fq 'CALL|--bootstrap-server|kafka:9092|--create|--if-not-exists|--topic|judge.submission.jobs.dlt|--partitions|1|--replication-factor|1' "$MOCK_LOG" || fail "jobs DLT declaration changed"
grep -Fq 'CALL|--bootstrap-server|kafka:9092|--create|--if-not-exists|--topic|judge.submission.results|--partitions|6|--replication-factor|1' "$MOCK_LOG" || fail "results topic declaration changed"

cat >"$COMMAND_CONFIG" <<'PROPERTIES'
security.protocol=SSL
ssl.truststore.location=/fixture/ca.p12
ssl.keystore.location=/fixture/client.p12
PROPERTIES
: >"$MOCK_LOG"
run_init env KAFKA_TLS_ENABLED=true KAFKA_COMMAND_CONFIG="$COMMAND_CONFIG" || fail "TLS run failed"
[[ $(wc -l <"$MOCK_LOG") -eq 5 ]] || fail "TLS run did not issue five CLI calls"
awk -F'|' -v config="$COMMAND_CONFIG" '
  $1 != "CALL" { exit 1 }
  {
    calls++
    found = 0
    for (i = 2; i < NF; i++) if ($i == "--command-config" && $(i + 1) == config) found++
    if (found != 1) exit 1
  }
  END { if (calls != 5) exit 1 }
' "$MOCK_LOG" || fail "not every TLS CLI call received exactly one command config"

expect_rejected_before_cli() {
  local name="$1"
  shift
  : >"$MOCK_LOG"
  if run_init "$@" >"$TEMP_DIR/$name.out" 2>&1; then
    fail "$name was accepted"
  fi
  [[ ! -s "$MOCK_LOG" ]] || fail "$name reached Kafka CLI before rejection"
}

expect_rejected_before_cli missing-config env KAFKA_TLS_ENABLED=true KAFKA_COMMAND_CONFIG="$TEMP_DIR/missing.properties"
expect_rejected_before_cli malformed-boolean env KAFKA_TLS_ENABLED=yes -u KAFKA_COMMAND_CONFIG
expect_rejected_before_cli disabled-profile env KAFKA_TLS_ENABLED=false KAFKA_COMMAND_CONFIG="$COMMAND_CONFIG"
printf 'security.protocol=PLAINTEXT\n' >"$TEMP_DIR/invalid.properties"
expect_rejected_before_cli invalid-client-config env KAFKA_TLS_ENABLED=true KAFKA_COMMAND_CONFIG="$TEMP_DIR/invalid.properties"

echo "PASS: kafka-init plaintext compatibility, TLS CLI propagation, and fail-closed validation"
