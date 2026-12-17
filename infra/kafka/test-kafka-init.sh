#!/usr/bin/env bash
set -euo pipefail

readonly SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
readonly TEMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TEMP_DIR"' EXIT

readonly MOCK_COMMAND="$TEMP_DIR/kafka-topics-mock"
readonly MOCK_LOG="$TEMP_DIR/arguments.log"
readonly TIMEOUT_LOG="$TEMP_DIR/timeout-arguments.log"
readonly SLEEP_LOG="$TEMP_DIR/sleep-arguments.log"
readonly INIT_SCRIPT="$TEMP_DIR/kafka-init.sh"
readonly COMMAND_CONFIG="$TEMP_DIR/client.properties"
readonly MOCK_BIN="$TEMP_DIR/bin"

mkdir -p "$MOCK_BIN"

cat >"$MOCK_COMMAND" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
printf 'CALL' >> "$KAFKA_MOCK_LOG"
for arg in "$@"; do
  printf '|%s' "$arg" >> "$KAFKA_MOCK_LOG"
done
printf '\n' >> "$KAFKA_MOCK_LOG"
if [[ ${KAFKA_MOCK_ALWAYS_FAIL:-false} == true ]]; then
  exit 1
fi
MOCK
chmod +x "$MOCK_COMMAND"

cat >"$MOCK_BIN/timeout" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
printf 'TIMEOUT' >> "$KAFKA_TIMEOUT_LOG"
for arg in "$@"; do
  printf '|%s' "$arg" >> "$KAFKA_TIMEOUT_LOG"
done
printf '\n' >> "$KAFKA_TIMEOUT_LOG"
if [[ "$#" -lt 4 || "$1" != -k || "$2" != 2s || "$3" != 15s ]]; then
  exit 125
fi
calls=$(wc -l <"$KAFKA_TIMEOUT_LOG")
if [[ "${KAFKA_MOCK_TIMEOUT_FAIL_ON:-}" == "$calls" ]]; then
  exit 124
fi
shift 3
exec "$@"
MOCK
chmod +x "$MOCK_BIN/timeout"

cat >"$MOCK_BIN/sleep" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
[[ "$#" -eq 1 && "$1" == 2 ]] || exit 1
printf '%s\n' "$1" >> "$KAFKA_SLEEP_LOG"
MOCK
chmod +x "$MOCK_BIN/sleep"

sed "s|readonly KAFKA_TOPICS_COMMAND=\"/opt/bitnami/kafka/bin/kafka-topics.sh\"|readonly KAFKA_TOPICS_COMMAND=\"$MOCK_COMMAND\"|" \
  "$SCRIPT_DIR/kafka-init.sh" >"$INIT_SCRIPT"
chmod +x "$INIT_SCRIPT"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

run_init() {
  PATH="$MOCK_BIN:$PATH" KAFKA_MOCK_LOG="$MOCK_LOG" KAFKA_TIMEOUT_LOG="$TIMEOUT_LOG" KAFKA_SLEEP_LOG="$SLEEP_LOG" "$@" bash "$INIT_SCRIPT"
}

: >"$MOCK_LOG"
: >"$TIMEOUT_LOG"
run_init env -u KAFKA_TLS_ENABLED -u KAFKA_COMMAND_CONFIG || fail "plaintext compatibility run failed"
[[ $(wc -l <"$MOCK_LOG") -eq 5 ]] || fail "plaintext run did not issue five CLI calls"
[[ $(wc -l <"$TIMEOUT_LOG") -eq 5 ]] || fail "plaintext run did not bound all five CLI calls"
awk -F'|' '$1 != "TIMEOUT" || $2 != "-k" || $3 != "2s" || $4 != "15s" { exit 1 } END { if (NR != 5) exit 1 }' "$TIMEOUT_LOG" || fail "CLI timeout bounds differ from -k 2s 15s"
if grep -q -- '--command-config' "$MOCK_LOG"; then
  fail "plaintext run unexpectedly passed a command config"
fi
if grep -q -- 'astracode.problem.events' "$MOCK_LOG"; then
  fail "plaintext run unexpectedly provisioned the moderation topic"
fi
grep -Fq 'CALL|--bootstrap-server|kafka:9092|--list' "$MOCK_LOG" || fail "readiness invocation changed"
grep -Fq 'CALL|--bootstrap-server|kafka:9092|--create|--if-not-exists|--topic|judge.submission.jobs|--partitions|6|--replication-factor|1' "$MOCK_LOG" || fail "jobs topic declaration changed"
grep -Fq 'CALL|--bootstrap-server|kafka:9092|--create|--if-not-exists|--topic|judge.submission.jobs.dlt|--partitions|1|--replication-factor|1' "$MOCK_LOG" || fail "jobs DLT declaration changed"
grep -Fq 'CALL|--bootstrap-server|kafka:9092|--create|--if-not-exists|--topic|judge.submission.results|--partitions|6|--replication-factor|1' "$MOCK_LOG" || fail "results topic declaration changed"

cat >"$COMMAND_CONFIG" <<'PROPERTIES'
security.protocol=SSL
ssl.truststore.location=/fixture/ca.p12
ssl.keystore.location=/fixture/client.p12
ssl.endpoint.identification.algorithm=https
PROPERTIES
: >"$MOCK_LOG"
: >"$TIMEOUT_LOG"
run_init env KAFKA_TLS_ENABLED=true KAFKA_COMMAND_CONFIG="$COMMAND_CONFIG" || fail "TLS run failed"
[[ $(wc -l <"$MOCK_LOG") -eq 6 ]] || fail "TLS run did not issue six CLI calls"
[[ $(wc -l <"$TIMEOUT_LOG") -eq 6 ]] || fail "TLS run did not bound all six CLI calls"
awk -F'|' '$1 != "TIMEOUT" || $2 != "-k" || $3 != "2s" || $4 != "15s" { exit 1 } END { if (NR != 6) exit 1 }' "$TIMEOUT_LOG" || fail "TLS CLI timeout bounds differ from -k 2s 15s"
grep -Fxq 'CALL|--bootstrap-server|kafka:9092|--command-config|'"$COMMAND_CONFIG"'|--create|--if-not-exists|--topic|astracode.problem.events|--partitions|1|--replication-factor|1|--config|cleanup.policy=delete|--config|retention.ms=604800000' "$MOCK_LOG" || fail "approved moderation topic policy changed"
awk -F'|' -v config="$COMMAND_CONFIG" '
  $1 != "CALL" { exit 1 }
  {
    calls++
    found = 0
    for (i = 2; i < NF; i++) if ($i == "--command-config" && $(i + 1) == config) found++
    if (found != 1) exit 1
  }
  END { if (calls != 6) exit 1 }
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

expect_rejected_before_cli contest-plaintext env KAFKA_CONTEST_TOPICS=true KAFKA_TLS_ENABLED=false
: >"$MOCK_LOG"
run_init env KAFKA_TLS_ENABLED=true KAFKA_COMMAND_CONFIG="$COMMAND_CONFIG" KAFKA_CONTEST_TOPICS=true || fail "Contest TLS run failed"
for topic in judge.submission.jobs.contest astracode.contest.events astracode.submission.events; do
  grep -Fq "|--command-config|$COMMAND_CONFIG|--create|--if-not-exists|--topic|$topic|" "$MOCK_LOG" || fail "missing authenticated Contest topic"
done

expect_rejected_before_cli missing-config env KAFKA_TLS_ENABLED=true KAFKA_COMMAND_CONFIG="$TEMP_DIR/missing.properties"
expect_rejected_before_cli malformed-boolean env -u KAFKA_COMMAND_CONFIG KAFKA_TLS_ENABLED=yes
grep -Fq 'KAFKA_TLS_ENABLED must be true or false.' "$TEMP_DIR/malformed-boolean.out" || fail "malformed boolean was not rejected by init validation"
expect_rejected_before_cli disabled-profile env KAFKA_TLS_ENABLED=false KAFKA_COMMAND_CONFIG="$COMMAND_CONFIG"
printf 'security.protocol=PLAINTEXT\n' >"$TEMP_DIR/invalid.properties"
expect_rejected_before_cli invalid-client-config env KAFKA_TLS_ENABLED=true KAFKA_COMMAND_CONFIG="$TEMP_DIR/invalid.properties"
cat >"$TEMP_DIR/verification-disabled.properties" <<'PROPERTIES'
security.protocol=SSL
ssl.truststore.location=/fixture/ca.p12
ssl.keystore.location=/fixture/client.p12
ssl.endpoint.identification.algorithm=none
PROPERTIES
expect_rejected_before_cli endpoint-verification-disabled env KAFKA_TLS_ENABLED=true KAFKA_COMMAND_CONFIG="$TEMP_DIR/verification-disabled.properties"
cp "$COMMAND_CONFIG" "$TEMP_DIR/duplicate-verification.properties"
printf 'ssl.endpoint.identification.algorithm=\n' >>"$TEMP_DIR/duplicate-verification.properties"
expect_rejected_before_cli duplicate-endpoint-verification env KAFKA_TLS_ENABLED=true KAFKA_COMMAND_CONFIG="$TEMP_DIR/duplicate-verification.properties"

sed 's/algorithm=https/algorithm=hTtPs/' "$COMMAND_CONFIG" >"$TEMP_DIR/mixed-case.properties"
: >"$MOCK_LOG"
: >"$TIMEOUT_LOG"
run_init env KAFKA_TLS_ENABLED=true KAFKA_COMMAND_CONFIG="$TEMP_DIR/mixed-case.properties" || fail "mixed-case HTTPS verification was rejected"
[[ $(wc -l <"$MOCK_LOG") -eq 6 ]] || fail "mixed-case HTTPS did not complete initialization"

: >"$MOCK_LOG"
: >"$TIMEOUT_LOG"
if run_init env KAFKA_TLS_ENABLED=true KAFKA_COMMAND_CONFIG="$COMMAND_CONFIG" KAFKA_MOCK_TIMEOUT_FAIL_ON=2 >"$TEMP_DIR/timeout-failure.out" 2>&1; then
  fail "simulated bounded CLI timeout was ignored"
fi
[[ $(wc -l <"$TIMEOUT_LOG") -eq 2 ]] || fail "simulated timeout did not reach the first topic operation"
[[ $(wc -l <"$MOCK_LOG") -eq 1 ]] || fail "script continued after the first timed-out topic operation"
grep -Fq 'CALL|--bootstrap-server|kafka:9092|--command-config|'"$COMMAND_CONFIG"'|--list' "$MOCK_LOG" || fail "timeout regression did not preserve readiness invocation"

: >"$MOCK_LOG"
: >"$TIMEOUT_LOG"
: >"$SLEEP_LOG"
if run_init env KAFKA_TLS_ENABLED=true KAFKA_COMMAND_CONFIG="$COMMAND_CONFIG" KAFKA_MOCK_ALWAYS_FAIL=true >"$TEMP_DIR/protocol-unavailable.out" 2>&1; then
  fail "unavailable broker protocol was accepted"
fi
[[ $(wc -l <"$MOCK_LOG") -eq 25 ]] || fail "protocol readiness retry count was not bounded"
[[ $(wc -l <"$TIMEOUT_LOG") -eq 25 ]] || fail "protocol retry invocation escaped its timeout"
[[ $(wc -l <"$SLEEP_LOG") -eq 24 ]] || fail "protocol retries did not preserve their bounded backoff"
grep -Fq 'Kafka did not become protocol-ready' "$TEMP_DIR/protocol-unavailable.out" || fail "protocol exhaustion did not report failure"
if grep -q -- '--create' "$MOCK_LOG"; then
  fail "topic mutation occurred before protocol readiness"
fi

echo "PASS: kafka-init TLS verification, bounded CLI calls, plaintext compatibility, and fail-closed validation"
