#!/usr/bin/env bash
set -euo pipefail

readonly KAFKA_BOOTSTRAP_SERVER="${KAFKA_BOOTSTRAP_SERVER:-kafka:9092}"
readonly KAFKA_TOPICS_COMMAND="/opt/bitnami/kafka/bin/kafka-topics.sh"
readonly KAFKA_COMMAND_CONFIG="${KAFKA_COMMAND_CONFIG:-}"
# Leave margin under kafka-init's 600-second Job deadline, including timeout kill grace.
readonly KAFKA_READY_MAX_ATTEMPTS=25
readonly KAFKA_READY_RETRY_SECONDS=2

kafka_tls_enabled=false
if [[ ${KAFKA_TLS_ENABLED+x} ]]; then
  case "$KAFKA_TLS_ENABLED" in
    true) kafka_tls_enabled=true ;;
    false) kafka_tls_enabled=false ;;
    *) echo "KAFKA_TLS_ENABLED must be true or false." >&2; exit 1 ;;
  esac
fi

property_has_value() {
  local wanted="$1"
  awk -F= -v wanted="$wanted" '
    /^[[:space:]]*#/ || /^[[:space:]]*$/ { next }
    {
      key = $1
      value = substr($0, index($0, "=") + 1)
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", key)
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", value)
      if (key == wanted) {
        count++
        if (value != "") found = 1
      }
    }
    END { exit !(count == 1 && found) }
  ' "$KAFKA_COMMAND_CONFIG"
}

property_is_https() {
  awk -F= '
    /^[[:space:]]*#/ || /^[[:space:]]*$/ { next }
    {
      key = $1
      value = substr($0, index($0, "=") + 1)
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", key)
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", value)
      if (key == "ssl.endpoint.identification.algorithm") {
        count++
        if (tolower(value) == "https") found = 1
      }
    }
    END { exit !(count == 1 && found) }
  ' "$KAFKA_COMMAND_CONFIG"
}

if [[ "$kafka_tls_enabled" == true ]]; then
  if [[ -z "$KAFKA_COMMAND_CONFIG" || ! -f "$KAFKA_COMMAND_CONFIG" || ! -r "$KAFKA_COMMAND_CONFIG" || ! -s "$KAFKA_COMMAND_CONFIG" ]]; then
    echo "TLS requires a readable, nonempty KAFKA_COMMAND_CONFIG file." >&2
    exit 1
  fi
  if ! property_has_value security.protocol || ! grep -Eq '^[[:space:]]*security\.protocol[[:space:]]*=[[:space:]]*SSL[[:space:]]*$' "$KAFKA_COMMAND_CONFIG" ||
    ! property_has_value ssl.truststore.location || ! property_has_value ssl.keystore.location || ! property_is_https; then
    echo "KAFKA_COMMAND_CONFIG must define SSL, client truststore/keystore locations, and HTTPS endpoint verification." >&2
    exit 1
  fi
elif [[ -n "$KAFKA_COMMAND_CONFIG" ]]; then
  echo "KAFKA_COMMAND_CONFIG requires KAFKA_TLS_ENABLED=true." >&2
  exit 1
fi

kafka_topics() {
  local args=(--bootstrap-server "$KAFKA_BOOTSTRAP_SERVER")
  if [[ -n "$KAFKA_COMMAND_CONFIG" ]]; then
    args+=(--command-config "$KAFKA_COMMAND_CONFIG")
  fi
  timeout -k 2s 15s "$KAFKA_TOPICS_COMMAND" "${args[@]}" "$@"
}

wait_for_kafka_protocol() {
  local attempt

  for ((attempt = 1; attempt <= KAFKA_READY_MAX_ATTEMPTS; attempt++)); do
    if kafka_topics --list >/dev/null 2>&1; then
      echo "Kafka protocol is ready at $KAFKA_BOOTSTRAP_SERVER (attempt $attempt/$KAFKA_READY_MAX_ATTEMPTS)."
      return 0
    fi

    if ((attempt == KAFKA_READY_MAX_ATTEMPTS)); then
      echo "Kafka did not become protocol-ready at $KAFKA_BOOTSTRAP_SERVER after $KAFKA_READY_MAX_ATTEMPTS attempts." >&2
      return 1
    fi

    echo "Kafka protocol is not ready at $KAFKA_BOOTSTRAP_SERVER (attempt $attempt/$KAFKA_READY_MAX_ATTEMPTS); retrying in ${KAFKA_READY_RETRY_SECONDS}s." >&2
    sleep "$KAFKA_READY_RETRY_SECONDS" || return 1
  done

  return 1
}

case "${KAFKA_CONTEST_TOPICS:-false}" in
  true) [[ "$kafka_tls_enabled" == true && -z "${LOCAL_CONTEST_TOPICS:-}" ]] || exit 1 ;;
  false) ;;
  *) exit 1 ;;
esac
wait_for_kafka_protocol || exit 1

kafka_topics --create --if-not-exists --topic judge.submission.jobs --partitions 6 --replication-factor 1
kafka_topics --create --if-not-exists --topic judge.submission.jobs.dlt --partitions 1 --replication-factor 1
kafka_topics --create --if-not-exists --topic judge.submission.results --partitions 6 --replication-factor 1
if [[ "$kafka_tls_enabled" == true ]]; then
  # Explicit moderation policy; an empty topic does not activate the producer
  # or consumer. The native cutover seeds exact workload ACLs before this Job.
  kafka_topics --create --if-not-exists --topic astracode.problem.events --partitions 1 --replication-factor 1 \
    --config cleanup.policy=delete --config retention.ms=604800000
fi
if [[ "${KAFKA_CONTEST_TOPICS:-}" == true || ( "${LOCAL_CONTEST_TOPICS:-}" == true && "$kafka_tls_enabled" != true ) ]]; then
  kafka_topics --create --if-not-exists --topic judge.submission.jobs.contest --partitions 6 --replication-factor 1
  for topic in astracode.contest.events astracode.submission.events; do
    kafka_topics --create --if-not-exists --topic "$topic" --partitions 3 --replication-factor 1
  done
fi
kafka_topics --list
