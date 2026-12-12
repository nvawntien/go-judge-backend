#!/usr/bin/env bash
# Exercise the proposed S2 listener/ACL cutover using one disposable pinned broker.
set -euo pipefail
root=$(cd -- "$(dirname -- "$0")/../../.." && pwd)
image=bitnamilegacy/kafka@sha256:aa0b2aee8c5610dd1d18d48b4f1df0dbe3267b5d4c338d36c9af9cbf0529c0b0
probe_mount=()
if (($# > 1)); then
    echo "usage: $0 [linux-go-test-binary]" >&2
    exit 2
fi
if (($# == 1)); then
    probe=$(realpath -e -- "$1")
    [[ -f "$probe" && -x "$probe" ]]
    probe_mount=(--mount "type=bind,source=$probe,target=/go-kafka-fixture-test,readonly")
fi
fixture=$(mktemp -d)
container=
cleanup() {
    local result=$?
    trap - EXIT
    if [[ -n "$container" ]]; then
        docker rm -f "$container" >/dev/null
        ! docker container inspect "$container" >/dev/null 2>&1 || result=1
    fi
    rm -rf -- "$fixture"
    return "$result"
}
trap cleanup EXIT
trap 'exit 124' TERM INT
docker image inspect "$image" >/dev/null
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=KafkaFixtureCA \
    -keyout "$fixture/ca.key" -out "$fixture/ca.pem" >/dev/null 2>&1
password=$(openssl rand -hex 20)
printf 'store=%s\n' "$password" > "$fixture/password.properties"
keytool -importcert -noprompt -alias fixture-ca -file "$fixture/ca.pem" \
    -storetype PKCS12 -keystore "$fixture/trust.p12" -storepass "$password" >/dev/null 2>&1
for identity in broker admin submission judge problem notification topic-init unprivileged; do
    openssl req -new -newkey rsa:2048 -nodes -subj "/CN=$identity" \
        -keyout "$fixture/$identity.key" -out "$fixture/$identity.csr" >/dev/null 2>&1
    if [[ "$identity" == broker ]]; then
        printf 'extendedKeyUsage=serverAuth,clientAuth\nsubjectAltName=DNS:localhost\n' > "$fixture/extensions"
    else
        printf 'extendedKeyUsage=clientAuth\n' > "$fixture/extensions"
    fi
    openssl x509 -req -in "$fixture/$identity.csr" -CA "$fixture/ca.pem" -CAkey "$fixture/ca.key" \
        -set_serial "0x$(openssl rand -hex 12)" -days 1 -extfile "$fixture/extensions" \
        -out "$fixture/$identity.pem" >/dev/null 2>&1
    openssl pkcs12 -export -in "$fixture/$identity.pem" -inkey "$fixture/$identity.key" \
        -certfile "$fixture/ca.pem" -out "$fixture/$identity.p12" -passout "pass:$password"
    cat > "$fixture/$identity.properties" <<PROPERTIES
security.protocol=SSL
ssl.truststore.type=PKCS12
ssl.truststore.location=/fixture/trust.p12
ssl.truststore.password=$password
ssl.keystore.type=PKCS12
ssl.keystore.location=/fixture/$identity.p12
ssl.keystore.password=$password
ssl.key.password=$password
ssl.endpoint.identification.algorithm=https
request.timeout.ms=2500
default.api.timeout.ms=5000
PROPERTIES
done
sed '/^ssl.keystore/d; /^ssl.key.password/d' "$fixture/admin.properties" > "$fixture/no-client.properties"
cat > "$fixture/baseline.properties" <<'PROPERTIES'
process.roles=broker,controller
node.id=1
controller.quorum.voters=1@localhost:9093
listeners=INTERNAL://localhost:9092,CONTROLLER://localhost:9093
advertised.listeners=INTERNAL://localhost:9092
listener.security.protocol.map=INTERNAL:PLAINTEXT,CONTROLLER:PLAINTEXT
controller.listener.names=CONTROLLER
inter.broker.listener.name=INTERNAL
log.dirs=/bitnami/kafka/data
auto.create.topics.enable=false
offsets.topic.replication.factor=1
offsets.topic.num.partitions=3
transaction.state.log.replication.factor=1
transaction.state.log.min.isr=1
group.initial.rebalance.delay.ms=0
num.network.threads=2
num.io.threads=3
log.cleaner.dedupe.buffer.size=16777216
PROPERTIES
sed 's/INTERNAL:PLAINTEXT,CONTROLLER:PLAINTEXT/INTERNAL:SSL,CONTROLLER:SSL/' \
    "$fixture/baseline.properties" > "$fixture/secure.properties"
cat >> "$fixture/secure.properties" <<'PROPERTIES'
authorizer.class.name=org.apache.kafka.metadata.authorizer.StandardAuthorizer
allow.everyone.if.no.acl.found=false
super.users=User:CN=broker;User:CN=admin
ssl.client.auth=required
ssl.endpoint.identification.algorithm=https
ssl.keystore.type=PKCS12
ssl.keystore.location=/fixture/broker.p12
ssl.truststore.type=PKCS12
ssl.truststore.location=/fixture/trust.p12
config.providers=file
config.providers.file.class=org.apache.kafka.common.config.provider.FileConfigProvider
ssl.keystore.password=${file:/fixture/password.properties:store}
ssl.key.password=${file:/fixture/password.properties:store}
ssl.truststore.password=${file:/fixture/password.properties:store}
PROPERTIES
# Only disposable client credentials are shared with the optional Go process.
if ((${#probe_mount[@]})); then
    for identity in admin submission judge problem notification unprivileged; do
        mkdir -p "$fixture/clients/$identity"
        mv "$fixture/$identity.pem" "$fixture/clients/$identity/tls.crt"
        mv "$fixture/$identity.key" "$fixture/clients/$identity/tls.key"
    done
    mv "$fixture/ca.pem" "$fixture/clients/ca.crt"
fi
# The CA signing key and any raw broker private key are never mounted.
rm -- "$fixture"/*.key "$fixture"/*.csr "$fixture"/*.pem "$fixture/extensions"
chmod -R g+rX "$fixture"
chmod -R o-rwx "$fixture"
container=$(docker run -d --rm --pull never --network none --hostname localhost --cpus 1 --memory 512m \
    --tmpfs /bitnami/kafka:rw,size=192m,uid=1001,gid=1001 \
    --group-add "$(id -g)" \
    --mount "type=bind,source=$fixture,target=/fixture,readonly" \
    "${probe_mount[@]}" \
    --entrypoint /bin/bash "$image" -c 'sleep infinity')
exec_broker() {
    docker exec -i -e KAFKA_HEAP_OPTS='-Xms32m -Xmx80m' \
        -e KAFKA_JVM_PERFORMANCE_OPTS='-XX:ActiveProcessorCount=1 -XX:+UseSerialGC' "$container" "$@"
}
bin() {
    local command=$1; shift
    exec_broker "/opt/bitnami/kafka/bin/kafka-$command.sh" "$@"
}
endpoint=localhost:9092
launch() {
    docker exec -d -e KAFKA_HEAP_OPTS='-Xms128m -Xmx192m' \
        -e KAFKA_JVM_PERFORMANCE_OPTS='-XX:ActiveProcessorCount=1 -XX:+UseSerialGC' "$container" \
        /bin/bash -c 'k=/opt/bitnami/kafka/bin/kafka-server-start.sh; echo "$$" >/tmp/broker.pid; exec "$k" "$1" >/tmp/broker.log 2>&1' bash "/fixture/$1.properties"
}
wait_ready() {
    local client=$1
    # Startup is bounded by the outer fixture timeout.
    for _ in {1..9}; do
        if [[ "$client" == plain ]]; then
            if bin topics --bootstrap-server "$endpoint" --list >/dev/null 2>&1; then return; fi
        elif bin topics --bootstrap-server "$endpoint" --command-config /fixture/admin.properties --list >/dev/null 2>&1; then return
        fi
        if ! exec_broker /bin/bash -c 'kill -0 "$(cat /tmp/broker.pid)"' 2>/dev/null; then break; fi
    done
    echo "Kafka failed startup ($client); inspect sanitized fixture broker diagnostics." >&2
    exec_broker /bin/bash -c 'grep -E "ERROR|FATAL|Exception" /tmp/broker.log | tail -6' >&2 || true
    return 1
}
cluster=$(bin storage random-uuid | tail -n 1)
[[ "$cluster" =~ ^[a-zA-Z0-9_-]{22}$ ]]
bin storage format --cluster-id "$cluster" --config /fixture/baseline.properties >/dev/null
phase=baseline
trap 'echo "Kafka fixture phase failed: $phase" >&2' ERR
launch baseline
wait_ready plain
exec_broker env KAFKA_BOOTSTRAP_SERVER="$endpoint" bash -s < "$root/infra/kafka/kafka-init.sh" >/dev/null
printf 'judge-fixture\tprocessed-before-cutover\n' | bin console-producer --bootstrap-server "$endpoint" \
    --topic judge.submission.jobs --property parse.key=true --sync
[[ $(bin console-consumer --bootstrap-server "$endpoint" --topic judge.submission.jobs \
    --group judge-worker-v1 --from-beginning --max-messages 1 --timeout-ms 9000 2>/dev/null) == processed-before-cutover ]]
printf 'judge-fixture\tretained-judge-fixture\n' | bin console-producer --bootstrap-server "$endpoint" \
    --topic judge.submission.jobs --property parse.key=true --sync
exec_broker /bin/bash -c 'pid=$(cat /tmp/broker.pid); kill -TERM "$pid"; for n in {1..24}; do kill -0 "$pid" 2>/dev/null || exit 0; sleep 0.5; done; exit 1'
phase=authenticated-restart
launch secure
wait_ready tls
echo 'PASS authenticated KRaft broker/controller restart on the same disposable data'
topic=astracode.problem.events
group=notification-moderation-v1
acl() {
    bin acls --bootstrap-server "$endpoint" --command-config /fixture/admin.properties --add "$@" >/dev/null
}
acl --allow-principal User:CN=problem --operation Write --topic "$topic"
acl --allow-principal User:CN=notification --operation Read --topic "$topic"
acl --allow-principal User:CN=notification --operation Read --group "$group"
acl --allow-principal User:CN=submission --operation Write --topic judge.submission.jobs --topic judge.submission.jobs.dlt
acl --allow-principal User:CN=submission --operation Read --topic judge.submission.results
acl --allow-principal User:CN=submission --operation Read --group submission-service-v1
acl --allow-principal User:CN=judge --operation Read --topic judge.submission.jobs
acl --allow-principal User:CN=judge --operation Read --group judge-worker-v1
acl --allow-principal User:CN=judge --operation Write --topic judge.submission.results --topic judge.submission.jobs.dlt
phase=authenticated-topic-init
acl --allow-principal User:CN=topic-init --operation Create --operation Describe \
    --topic judge.submission.jobs --topic judge.submission.jobs.dlt --topic judge.submission.results --topic "$topic"
exec_broker env KAFKA_BOOTSTRAP_SERVER="$endpoint" KAFKA_TLS_ENABLED=true \
    KAFKA_COMMAND_CONFIG=/fixture/topic-init.properties bash -s < "$root/infra/kafka/kafka-init.sh"
description=$(bin topics --bootstrap-server "$endpoint" --command-config /fixture/admin.properties --describe --topic "$topic")
[[ "$description" == *$'PartitionCount: 1'* && "$description" == *$'ReplicationFactor: 1'* ]]
[[ "$description" == *cleanup.policy=delete* && "$description" == *retention.ms=604800000* ]]
echo 'PASS existing initializer provisioned the approved topic using literal Create/Describe ACLs'
produce() {
    bin console-producer --bootstrap-server "$endpoint" --topic "$2" \
        --producer.config "/fixture/$1.properties" --producer-property enable.idempotence=true \
        --producer-property max.in.flight.requests.per.connection=1 --producer-property acks=all \
        --producer-property max.block.ms=6000 --producer-property delivery.timeout.ms=7500 \
        --producer-property linger.ms=0 --producer-property retries=1 \
        --producer-property request.timeout.ms=2500 --sync
}
consume() {
    bin console-consumer --bootstrap-server "$endpoint" --topic "$2" --group "$3" \
        --consumer.config "/fixture/$1.properties" --from-beginning --max-messages 1 --timeout-ms 7000
}
expect_denied() {
    local expected=$1; shift
    local output result
    result=0
    output=$("$@" 2>&1) || result=$?
    if [[ "$output" != *"$expected"* ]]; then
        echo "Expected Kafka denial $expected (CLI status $result)" >&2
        return 1
    fi
}
phase=judge-acls
[[ $(consume judge judge.submission.jobs judge-worker-v1 2>/dev/null) == retained-judge-fixture ]]
printf 'new-job\n' | produce submission judge.submission.jobs
printf 'new-result\n' | produce judge judge.submission.results
[[ $(consume submission judge.submission.results submission-service-v1 2>/dev/null) == new-result ]]
printf 'fixture-dlt\n' | produce judge judge.submission.jobs.dlt
[[ $(consume admin judge.submission.jobs.dlt verify-admin-dlt 2>/dev/null) == fixture-dlt ]]
echo 'PASS retained Judge group offset and next job, Submission publication, authenticated result consumption and DLT transport'
phase=moderation-acls
printf 'fixture-event\n' | produce problem "$topic"
[[ $(consume notification "$topic" "$group" 2>/dev/null) == fixture-event ]]
expect_denied TopicAuthorizationException produce judge "$topic" <<< wrong-principal
expect_denied TopicAuthorizationException consume unprivileged "$topic" "$group"
expect_denied GroupAuthorizationException consume notification "$topic" other-group
expect_denied SSLHandshakeException produce no-client "$topic" <<< missing-client-cert
echo 'PASS authenticated moderation delivery and topic, group and missing certificate denials'
if ((${#probe_mount[@]})); then
    phase=authenticated-go
    timeout 60 docker exec -i \
        -e ASTRACODE_KAFKA_FIXTURE_BROKERS="$endpoint" \
        -e ASTRACODE_KAFKA_FIXTURE_SERVER_NAME=localhost \
        -e ASTRACODE_KAFKA_FIXTURE_CA_FILE=/fixture/clients/ca.crt \
        -e ASTRACODE_KAFKA_FIXTURE_CLIENTS=/fixture/clients \
        "$container" /go-kafka-fixture-test -test.v -test.timeout=55s
fi
