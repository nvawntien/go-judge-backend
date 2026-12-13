#!/usr/bin/env bash
# Exercise the proposed S2 listener/ACL cutover using one disposable pinned broker.
set -euo pipefail
set +x
umask 077
root=$(cd -- "$(dirname -- "$0")/../../.." && pwd)
image=bitnamilegacy/kafka@sha256:aa0b2aee8c5610dd1d18d48b4f1df0dbe3267b5d4c338d36c9af9cbf0529c0b0
docker_cli=(docker --context default)
probe_mount=()
combined=${ASTRACODE_REVIEW_KAFKA_COMBINED:-0}
combined_mounts=()
network_args=(--network none)
container_name_args=()
container_args=(--rm)
data_tmpfs=/bitnami/kafka:rw,size=192m,uid=1001,gid=1001
broker_fixture_root=/fixture
if [[ "$combined" == 1 ]]; then
    if (($# != 0)) || [[ ! ${ASTRACODE_REVIEW_KAFKA_CONTAINER:-} =~ ^astracode-notification-[0-9a-f]{32}-kafka$ ]] ||
        [[ ! ${ASTRACODE_REVIEW_PG_CONTAINER:-} =~ ^astracode-notification-[0-9a-f]{32}$ ]] ||
        [[ ! ${ASTRACODE_REVIEW_OWNER_TOKEN:-} =~ ^[0-9a-f]{32}$ ]] ||
        [[ ! ${ASTRACODE_REVIEW_SOURCE_SHA:-} =~ ^[0-9a-f]{40}$ ]]; then
        echo "invalid combined fixture enrollment" >&2
        exit 2
    fi
    fixture=${ASTRACODE_REVIEW_KAFKA_DIR:?}
    [[ -d "$fixture" && ! -L "$fixture" && $(realpath -e -- "$fixture") == "$fixture" ]]
    artifacts=${ASTRACODE_REVIEW_ARTIFACT_DIR:?}
    [[ -d "$artifacts" && ! -L "$artifacts" && $(realpath -e -- "$artifacts") == "$artifacts" ]]
    for artifact in problem-postgres.test notification-postgres.test problem-service; do
        [[ -f "$artifacts/$artifact" && -x "$artifacts/$artifact" && ! -L "$artifacts/$artifact" ]]
    done
    [[ ${ASTRACODE_REVIEW_NOTIFICATION_PASSWORD:-} =~ ^[0-9a-f]{64}$ ]]
    event_assets=${ASTRACODE_REVIEW_EVENT_ASSETS:?}
    event_target=/go-judge-system/docs/architecture/contracts/events
    [[ "$event_assets" == "$root/docs/architecture/contracts/events" &&
        $(realpath -e -- "$event_assets") == "$event_assets" &&
        -f "$event_assets/registry.json" && -f "$event_assets/envelope.schema.json" ]]
    [[ -z $(find "$event_assets" -type l -print -quit) ]]
    event_manifest=$(cd -- "$event_assets" && find . -type f -print0 | LC_ALL=C sort -z | xargs -0 -r sha256sum)
    binary_manifest=$(cd -- "$artifacts" && sha256sum problem-postgres.test notification-postgres.test problem-service)
    combined_mounts+=(--mount "type=bind,source=$event_assets,target=$event_target,readonly")
    combined_mounts+=(--mount "type=bind,source=$fixture/clients,target=/fixture/clients,readonly")
    [[ ! -e "$fixture/committed-moderation.json" && ! -L "$fixture/committed-moderation.json" ]]
    : > "$fixture/committed-moderation.json"
    chmod 444 "$fixture/committed-moderation.json"
    combined_mounts+=(--mount "type=bind,source=$fixture/committed-moderation.json,target=/fixture/committed-moderation.json,readonly")
    combined_mounts+=(--mount "type=bind,source=$artifacts,target=/fixture-artifacts,readonly")
    broker_fixture_root=/fixture-input
    pg_id=$("${docker_cli[@]}" inspect -f '{{.Id}}' "$ASTRACODE_REVIEW_PG_CONTAINER")
    [[ "$pg_id" =~ ^[0-9a-f]{64}$ ]]
    [[ $("${docker_cli[@]}" inspect -f '{{index .Config.Labels "astracode.notification.owner"}}' "$pg_id") == "$ASTRACODE_REVIEW_OWNER_TOKEN" ]]
    [[ $("${docker_cli[@]}" inspect -f '{{index .Config.Labels "astracode.notification.fixture"}}' "$pg_id") == "$ASTRACODE_REVIEW_SOURCE_SHA" ]]
    [[ $("${docker_cli[@]}" inspect -f '{{.HostConfig.NetworkMode}} {{.State.Running}}' "$pg_id") == 'none true' ]]
    network_args=(--network "container:$pg_id")
    container_args=(--memory-swap 512m --pids-limit 128 --shm-size 64m --user 1001)
    data_tmpfs=/bitnami/kafka:rw,nosuid,nodev,size=192m,uid=1001,gid=1001
    container_name_args=(--name "$ASTRACODE_REVIEW_KAFKA_CONTAINER")
elif (($# > 1)); then
    echo "usage: $0 [linux-go-test-binary]" >&2
    exit 2
fi
if [[ "$combined" != 1 ]] && (($# == 1)); then
    probe=$(realpath -e -- "$1")
    [[ -f "$probe" && -x "$probe" ]]
    probe_mount=(--mount "type=bind,source=$probe,target=/go-kafka-fixture-test,readonly")
fi
if [[ "$combined" != 1 ]]; then fixture=$(mktemp -d); fi
container=
cleanup() {
    local result=$?
    trap - EXIT
    if [[ -n "$container" ]]; then
        "${docker_cli[@]}" rm -f "$container" >/dev/null
        ! "${docker_cli[@]}" container inspect "$container" >/dev/null 2>&1 || result=1
    fi
    rm -rf -- "$fixture"
    return "$result"
}
if [[ "$combined" != 1 ]]; then trap cleanup EXIT; fi
trap 'exit 124' TERM INT
image_id=$("${docker_cli[@]}" image inspect -f '{{.Id}}' "$image")
[[ "$image_id" =~ ^sha256:[0-9a-f]{64}$ ]]
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=KafkaFixtureCA \
    -keyout "$fixture/ca.key" -out "$fixture/ca.pem" >/dev/null 2>&1
password=$(openssl rand -hex 20)
printf 'store=%s\n' "$password" > "$fixture/password.properties"
ASTRACODE_KAFKA_STORE_PASSWORD=$password keytool -importcert -noprompt -alias fixture-ca -file "$fixture/ca.pem" \
    -storetype PKCS12 -keystore "$fixture/trust.p12" -storepass:env ASTRACODE_KAFKA_STORE_PASSWORD >/dev/null 2>&1
identities=(broker admin judge problem notification topic-init unprivileged)
if [[ "$combined" != 1 ]]; then identities+=(submission); fi
for identity in "${identities[@]}"; do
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
    ASTRACODE_KAFKA_STORE_PASSWORD=$password openssl pkcs12 -export -in "$fixture/$identity.pem" -inkey "$fixture/$identity.key" \
        -certfile "$fixture/ca.pem" -out "$fixture/$identity.p12" -passout env:ASTRACODE_KAFKA_STORE_PASSWORD
    cat > "$fixture/$identity.properties" <<PROPERTIES
security.protocol=SSL
ssl.truststore.type=PKCS12
ssl.truststore.location=$broker_fixture_root/trust.p12
ssl.truststore.password=$password
ssl.keystore.type=PKCS12
ssl.keystore.location=$broker_fixture_root/$identity.p12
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
cat >> "$fixture/secure.properties" <<PROPERTIES
authorizer.class.name=org.apache.kafka.metadata.authorizer.StandardAuthorizer
allow.everyone.if.no.acl.found=false
super.users=User:CN=broker;User:CN=admin
ssl.client.auth=required
ssl.endpoint.identification.algorithm=https
ssl.keystore.type=PKCS12
ssl.keystore.location=$broker_fixture_root/broker.p12
ssl.truststore.type=PKCS12
ssl.truststore.location=$broker_fixture_root/trust.p12
config.providers=file
config.providers.file.class=org.apache.kafka.common.config.provider.FileConfigProvider
ssl.keystore.password=\${file:$broker_fixture_root/password.properties:store}
ssl.key.password=\${file:$broker_fixture_root/password.properties:store}
ssl.truststore.password=\${file:$broker_fixture_root/password.properties:store}
PROPERTIES
# Only the Go selectors' disposable identities need PEM files.
pem_clients=()
if [[ "$combined" == 1 ]]; then
    pem_clients=(problem notification)
elif ((${#probe_mount[@]})); then
    pem_clients=(admin submission judge problem notification unprivileged)
fi
if ((${#pem_clients[@]})); then
    for identity in "${pem_clients[@]}"; do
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
run_identity_args=("${network_args[@]}" "${container_name_args[@]}")
if [[ "$combined" != 1 ]]; then run_identity_args+=(--hostname localhost); fi
if [[ "$combined" == 1 ]]; then
    run_identity_args+=(--label "astracode.notification.fixture=$ASTRACODE_REVIEW_SOURCE_SHA" --label "astracode.notification.owner=$ASTRACODE_REVIEW_OWNER_TOKEN")
fi
container=$("${docker_cli[@]}" run -d --pull never "${run_identity_args[@]}" "${container_args[@]}" --cpus 1 --memory 512m \
    --tmpfs "$data_tmpfs" \
    --group-add "$(id -g)" \
    --mount "type=bind,source=$fixture,target=$broker_fixture_root,readonly" \
    "${probe_mount[@]}" \
    "${combined_mounts[@]}" \
    --entrypoint /bin/bash "$image" -c 'sleep infinity')
if [[ "$combined" == 1 ]]; then
    [[ "$container" =~ ^[0-9a-f]{64}$ ]]
    printf 'KAFKA_FIXTURE_CREATED=%s\n' "$ASTRACODE_REVIEW_KAFKA_CONTAINER"
    # Pass only selected observations out of the inspector.
    "${docker_cli[@]}" inspect "$container" | python3 -c '
import json, sys

container_id, name, pg_id, source, owner, image_id, tmpfs, fixture, artifacts, events, event_target = sys.argv[1:]
rows = json.load(sys.stdin)
if len(rows) != 1:
    raise SystemExit("invalid Kafka container observation")
row = rows[0]
host = row["HostConfig"]
labels = row["Config"]["Labels"]
expected_mounts = {
    "/fixture-input": fixture,
    "/fixture/clients": fixture + "/clients",
    "/fixture/committed-moderation.json": fixture + "/committed-moderation.json",
    "/fixture-artifacts": artifacts,
    event_target: events,
}
mounts = [mount for mount in row["Mounts"] if mount["Type"] != "tmpfs"]
mount_sources = {mount["Destination"]: mount["Source"] for mount in mounts}
if row["Id"] != container_id or row["Name"] != "/" + name or row["Image"] != image_id or not row["State"]["Running"]:
    raise SystemExit("Kafka container identity differs from enrollment")
if labels.get("astracode.notification.fixture") != source or labels.get("astracode.notification.owner") != owner:
    raise SystemExit("Kafka owner or source label differs from enrollment")
if (
    host["NetworkMode"] != "container:" + pg_id or host["NanoCpus"] != 1000000000 or
    host["Memory"] != 536870912 or host["MemorySwap"] != 536870912 or
    host["PidsLimit"] != 128 or host["ShmSize"] != 67108864 or
    host["Tmpfs"] != {"/bitnami/kafka": tmpfs} or host["PortBindings"] or
    host["Binds"] or host["Privileged"] or host["AutoRemove"] or row["Config"]["User"] != "1001"
):
    raise SystemExit("Kafka runtime settings differ from enrollment")
if len(mounts) != len(expected_mounts) or mount_sources != expected_mounts or any(
    mount["Type"] != "bind" or mount["RW"] for mount in mounts
):
    raise SystemExit("Kafka mounts differ from enrollment")
proof = {
    "container_id": container_id, "name": name, "image_id": row["Image"],
    "network_mode": host["NetworkMode"], "nano_cpus": host["NanoCpus"], "memory_bytes": host["Memory"],
    "memory_swap_bytes": host["MemorySwap"], "pids_limit": host["PidsLimit"], "shm_size": host["ShmSize"],
    "tmpfs": host["Tmpfs"], "published_ports": 0,
    "read_only_mounts": sorted(mount_sources), "uid": 1001,
}
print("KAFKA_FIXTURE_RESOURCES=" + json.dumps(proof, separators=(",", ":")))
' "$container" "$ASTRACODE_REVIEW_KAFKA_CONTAINER" "$pg_id" "$ASTRACODE_REVIEW_SOURCE_SHA" \
        "$ASTRACODE_REVIEW_OWNER_TOKEN" "$image_id" "${data_tmpfs#*:}" "$fixture" "$artifacts" "$event_assets" "$event_target"
    "${docker_cli[@]}" exec --workdir / "$container" /bin/bash -ec '
        test "$(id -u)" = 1001
        for file in /fixture/clients/ca.crt /fixture/clients/{problem,notification}/tls.{crt,key}; do
            test -r "$file" && test -s "$file" || exit 1
        done
        for file in /fixture-artifacts/{problem-postgres.test,notification-postgres.test,problem-service}; do
            test -r "$file" && test -x "$file" || exit 1
        done
        test -r /fixture/committed-moderation.json
        for file in /fixture-input/{secure.properties,broker.p12,trust.p12,password.properties}; do
            test -r "$file" && test -s "$file" || exit 1
        done
    '
    "${docker_cli[@]}" exec -i --workdir "$event_target" "$container" sha256sum --check --status <<<"$event_manifest"
    "${docker_cli[@]}" exec -i --workdir /fixture-artifacts "$container" sha256sum --check --status <<<"$binary_manifest"
    event_digest=$(sha256sum <<<"$event_manifest")
    binary_digest=$(sha256sum <<<"$binary_manifest")
    printf 'KAFKA_FIXTURE_ASSETS={"uid":1001,"event_manifest_sha256":"%s","binary_manifest_sha256":"%s"}\n' \
        "${event_digest%% *}" "${binary_digest%% *}"
fi
exec_broker() {
    "${docker_cli[@]}" exec -i -e KAFKA_HEAP_OPTS='-Xms32m -Xmx80m' \
        -e KAFKA_JVM_PERFORMANCE_OPTS='-XX:ActiveProcessorCount=1 -XX:+UseSerialGC' "$container" "$@"
}
bin() {
    local command=$1; shift
    exec_broker "/opt/bitnami/kafka/bin/kafka-$command.sh" "$@"
}
endpoint=localhost:9092
launch() {
    "${docker_cli[@]}" exec -d -e KAFKA_HEAP_OPTS='-Xms128m -Xmx192m' \
        -e KAFKA_JVM_PERFORMANCE_OPTS='-XX:ActiveProcessorCount=1 -XX:+UseSerialGC' "$container" \
        /bin/bash -c 'k=/opt/bitnami/kafka/bin/kafka-server-start.sh; echo "$$" >/tmp/broker.pid; exec "$k" "$1" >/tmp/broker.log 2>&1' bash "$broker_fixture_root/$1.properties"
}
wait_ready() {
    local client=$1
    # Startup is bounded by the outer fixture timeout.
    for _ in {1..9}; do
        if [[ "$client" == plain ]]; then
            if bin topics --bootstrap-server "$endpoint" --list >/dev/null 2>&1; then return; fi
        elif bin topics --bootstrap-server "$endpoint" --command-config "$broker_fixture_root/admin.properties" --list >/dev/null 2>&1; then return
        fi
        if ! exec_broker /bin/bash -c 'kill -0 "$(cat /tmp/broker.pid)"' 2>/dev/null; then break; fi
    done
    echo "Kafka failed startup ($client); inspect sanitized fixture broker diagnostics." >&2
    if [[ "$combined" != 1 ]]; then
        exec_broker /bin/bash -c 'grep -E "ERROR|FATAL|Exception" /tmp/broker.log | tail -6' >&2 || true
    fi
    return 1
}
cluster=$(bin storage random-uuid | tail -n 1)
[[ "$cluster" =~ ^[a-zA-Z0-9_-]{22}$ ]]
phase=storage-format
trap 'echo "Kafka fixture phase failed: $phase" >&2' ERR
if [[ "$combined" == 1 ]]; then
    bin storage format --cluster-id "$cluster" --config "$broker_fixture_root/secure.properties" >/dev/null
    phase=authenticated-startup
else
    bin storage format --cluster-id "$cluster" --config "$broker_fixture_root/baseline.properties" >/dev/null
    phase=baseline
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
fi
launch secure
wait_ready tls
if [[ "$combined" == 1 ]]; then
    echo 'PASS authenticated KRaft broker started directly with the secure profile'
else
    echo 'PASS authenticated KRaft broker/controller restart on the same disposable data'
fi
topic=astracode.problem.events
group=notification-moderation-v1
acl() {
    bin acls --bootstrap-server "$endpoint" --command-config "$broker_fixture_root/admin.properties" --add "$@" >/dev/null
}
acl --allow-principal User:CN=problem --operation Write --topic "$topic"
acl --allow-principal User:CN=notification --operation Read --topic "$topic"
acl --allow-principal User:CN=notification --operation Read --group "$group"
if [[ "$combined" != 1 ]]; then
    acl --allow-principal User:CN=submission --operation Write --topic judge.submission.jobs --topic judge.submission.jobs.dlt
    acl --allow-principal User:CN=submission --operation Read --topic judge.submission.results
    acl --allow-principal User:CN=submission --operation Read --group submission-service-v1
    acl --allow-principal User:CN=judge --operation Read --topic judge.submission.jobs
    acl --allow-principal User:CN=judge --operation Read --group judge-worker-v1
    acl --allow-principal User:CN=judge --operation Write --topic judge.submission.results --topic judge.submission.jobs.dlt
fi
phase=authenticated-topic-init
acl --allow-principal User:CN=topic-init --operation Create --operation Describe \
    --topic judge.submission.jobs --topic judge.submission.jobs.dlt --topic judge.submission.results --topic "$topic"
exec_broker env KAFKA_BOOTSTRAP_SERVER="$endpoint" KAFKA_TLS_ENABLED=true \
    KAFKA_COMMAND_CONFIG="$broker_fixture_root/topic-init.properties" bash -s < "$root/infra/kafka/kafka-init.sh"
description=$(bin topics --bootstrap-server "$endpoint" --command-config "$broker_fixture_root/admin.properties" --describe --topic "$topic")
[[ "$description" == *$'PartitionCount: 1'* && "$description" == *$'ReplicationFactor: 1'* ]]
[[ "$description" == *cleanup.policy=delete* && "$description" == *retention.ms=604800000* ]]
echo 'PASS existing initializer provisioned the approved topic using literal Create/Describe ACLs'
produce() {
    bin console-producer --bootstrap-server "$endpoint" --topic "$2" \
        --producer.config "$broker_fixture_root/$1.properties" --producer-property enable.idempotence=true \
        --producer-property max.in.flight.requests.per.connection=1 --producer-property acks=all \
        --producer-property max.block.ms=6000 --producer-property delivery.timeout.ms=7500 \
        --producer-property linger.ms=0 --producer-property retries=1 \
        --producer-property request.timeout.ms=2500 --sync
}
consume() {
    bin console-consumer --bootstrap-server "$endpoint" --topic "$2" --group "$3" \
        --consumer.config "$broker_fixture_root/$1.properties" --from-beginning --max-messages 1 --timeout-ms 7000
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
if [[ "$combined" != 1 ]]; then
    phase=judge-acls
    [[ $(consume judge judge.submission.jobs judge-worker-v1 2>/dev/null) == retained-judge-fixture ]]
    printf 'new-job\n' | produce submission judge.submission.jobs
    printf 'new-result\n' | produce judge judge.submission.results
    [[ $(consume submission judge.submission.results submission-service-v1 2>/dev/null) == new-result ]]
    printf 'fixture-dlt\n' | produce judge judge.submission.jobs.dlt
    [[ $(consume admin judge.submission.jobs.dlt verify-admin-dlt 2>/dev/null) == fixture-dlt ]]
    echo 'PASS retained Judge group offset and next job, Submission publication, authenticated result consumption and DLT transport'
    printf 'fixture-event\n' | produce problem "$topic"
    [[ $(consume notification "$topic" "$group" 2>/dev/null) == fixture-event ]]
fi
phase=moderation-acls
expect_denied TopicAuthorizationException produce judge "$topic" <<< wrong-principal
expect_denied TopicAuthorizationException consume unprivileged "$topic" "$group"
expect_denied GroupAuthorizationException consume notification "$topic" other-group
expect_denied SSLHandshakeException produce no-client "$topic" <<< missing-client-cert
if [[ "$combined" == 1 ]]; then
    echo 'PASS authenticated moderation topic, group and missing certificate denials'
else
    echo 'PASS authenticated moderation delivery and topic, group and missing certificate denials'
fi
if ((${#probe_mount[@]})); then
    phase=authenticated-go
    timeout 60 "${docker_cli[@]}" exec -i \
        -e ASTRACODE_KAFKA_FIXTURE_BROKERS="$endpoint" \
        -e ASTRACODE_KAFKA_FIXTURE_SERVER_NAME=localhost \
        -e ASTRACODE_KAFKA_FIXTURE_CA_FILE=/fixture/clients/ca.crt \
        -e ASTRACODE_KAFKA_FIXTURE_CLIENTS=/fixture/clients \
        "$container" /go-kafka-fixture-test -test.v -test.timeout=55s
fi
retain_selector_failure() {
    local output=$1
    output=${output//"$password"/[redacted]}
    output=${output//"$ASTRACODE_REVIEW_NOTIFICATION_PASSWORD"/[redacted]}
    printf '%s\n' "$output" >&2
}
selector_passed() {
    local output=$1 selector=$2
    [[ "$output" != *'--- SKIP:'* ]] &&
        [[ $(awk -v selector="$selector" '$1 == "---" && $2 == "PASS:" && $3 == selector {count++} END {print count+0}' <<<"$output") == 1 ]]
}
if [[ "$combined" == 1 ]]; then
    phase=problem-selector
    problem_env=(
        -e ASTRACODE_REVIEW_KAFKA_COMBINED=1
        -e ASTRACODE_REVIEW_LIFECYCLE_SQL=1
        -e ASTRACODE_REVIEW_LIFECYCLE_TEST_PGPORT=5432
        -e ASTRACODE_REVIEW_FIXTURE_PROBLEM_BINARY=/fixture-artifacts/problem-service
        -e ASTRACODE_KAFKA_FIXTURE_BROKERS=localhost:9092
        -e ASTRACODE_KAFKA_FIXTURE_SERVER_NAME=localhost
        -e ASTRACODE_KAFKA_FIXTURE_CA_FILE=/fixture/clients/ca.crt
        -e ASTRACODE_KAFKA_FIXTURE_CLIENTS=/fixture/clients
    )
    export NOTIFICATION_TEST_PASSWORD="$ASTRACODE_REVIEW_NOTIFICATION_PASSWORD"
    if ! producer_output=$("${docker_cli[@]}" exec --workdir / "${problem_env[@]}" "$container" /fixture-artifacts/problem-postgres.test \
        -test.run '^TestReviewLifecycleSQLAuthenticatedBroker$' -test.v -test.count=1 -test.timeout=75s 2>&1); then
        retain_selector_failure "$producer_output"
        echo 'combined Problem producer selector failed' >&2
        exit 1
    fi
    if ! selector_passed "$producer_output" TestReviewLifecycleSQLAuthenticatedBroker; then
        retain_selector_failure "$producer_output"
        echo 'combined Problem producer selector did not execute exactly as enrolled' >&2
        exit 1
    fi
    mapfile -t witnesses < <(sed -nE 's/^[[:space:]]+review_broker_sql_test\.go:[0-9]+: COMMITTED_MODERATION_WITNESS=(.*)$/\1/p' <<<"$producer_output")
    unset producer_output
    [[ "${#witnesses[@]}" == 1 && -n "${witnesses[0]}" ]]
    witness=${witnesses[0]}
    python3 -c 'import json,re,sys
raw=sys.stdin.read(1025).rstrip("\n")
if len(raw)>1024: raise SystemExit("committed moderation witness exceeds limit")
obj=json.loads(raw)
keys=["event_id","recipient_id","subject","partition","offset","sha256"]
if not isinstance(obj,dict) or list(obj)!=keys: raise SystemExit("invalid committed moderation witness fields")
for name in ("event_id","recipient_id"):
 if not isinstance(obj[name],str) or obj[name]=="00000000-0000-0000-0000-000000000000" or not re.fullmatch(r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}",obj[name]): raise SystemExit("invalid committed moderation witness identity")
if not isinstance(obj["subject"],str) or not obj["subject"] or len(obj["subject"])>256: raise SystemExit("invalid committed moderation witness subject")
if type(obj["partition"]) is not int or obj["partition"]!=0 or type(obj["offset"]) is not int or not 0<=obj["offset"]<2**63: raise SystemExit("invalid committed moderation witness position")
if not isinstance(obj["sha256"],str) or not re.fullmatch(r"[0-9a-f]{64}",obj["sha256"]): raise SystemExit("invalid committed moderation witness digest")
if json.dumps(obj,separators=(",",":"))!=raw: raise SystemExit("noncanonical committed moderation witness")' <<<"$witness"
    [[ -f "$fixture/committed-moderation.json" && ! -L "$fixture/committed-moderation.json" &&
        ! -s "$fixture/committed-moderation.json" ]]
    chmod 644 "$fixture/committed-moderation.json"
    printf '%s\n' "$witness" > "$fixture/committed-moderation.json"
    chmod 444 "$fixture/committed-moderation.json"
    witness_digest=$(sha256sum -- "$fixture/committed-moderation.json")
    printf '%s  /fixture/committed-moderation.json\n' "${witness_digest%% *}" |
        "${docker_cli[@]}" exec -i --workdir / "$container" sha256sum --check --status
    printf 'KAFKA_FIXTURE_WITNESS_SHA256=%s\n' "${witness_digest%% *}"
    phase=notification-selector
    notification_env=(
        -e ASTRACODE_REVIEW_KAFKA_COMBINED=1
        -e NOTIFICATION_FIXTURE_ALLOW=1
        -e NOTIFICATION_TEST_SOURCE="$ASTRACODE_REVIEW_SOURCE_SHA"
        -e NOTIFICATION_TEST_PORT=5432
        -e NOTIFICATION_TEST_PASSWORD
    )
    if ! consumer_output=$("${docker_cli[@]}" exec --workdir / "${notification_env[@]}" "$container" /fixture-artifacts/notification-postgres.test \
        -test.run '^TestCommittedModerationBrokerDurability$' -test.v -test.count=1 -test.timeout=75s 2>&1); then
        retain_selector_failure "$consumer_output"
        echo 'combined Notification consumer selector failed' >&2
        exit 1
    fi
    if ! selector_passed "$consumer_output" TestCommittedModerationBrokerDurability; then
        retain_selector_failure "$consumer_output"
        echo 'combined Notification consumer selector did not execute exactly as enrolled' >&2
        exit 1
    fi
    unset consumer_output witnesses witness
    echo 'PASS exact Problem producer witness and Notification durable replay selectors'
fi
