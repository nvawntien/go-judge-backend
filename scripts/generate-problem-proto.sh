#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
[[ $(protoc --version) == 'libprotoc 36.1' ]]
[[ $(protoc-gen-go --version) == 'protoc-gen-go v1.36.11' ]]
[[ $(protoc-gen-go-grpc --version) == 'protoc-gen-go-grpc 1.6.2' ]]
output=.
if [[ ${1:-} == --check ]]; then
    output=$(mktemp -d /tmp/m103-proto-check.XXXXXXXX)
    trap 'rm -rf "$output"' EXIT
elif [[ $# != 0 ]]; then
    echo 'Usage: scripts/generate-problem-proto.sh [--check]' >&2
    exit 1
fi
protoc -I . --go_out="$output" --go_opt=module=go-judge-system \
    --go-grpc_out="$output" --go-grpc_opt=module=go-judge-system proto/problem/v1/problem.proto
if [[ $output != . ]]; then
    # The shared package also contains two independently owned contracts.
    # Preserve each original descriptor path when verifying the full tree.
    protoc -I . --go_out="$output" --go_opt=module=go-judge-system \
        --go-grpc_out="$output" --go-grpc_opt=module=go-judge-system proto/problem/v1/review_digest.proto
    protoc -I proto --go_out="$output" --go_opt=module=go-judge-system \
        --go-grpc_out="$output" --go-grpc_opt=module=go-judge-system proto/problem/v1/contest_reservations.proto
    diff -ru pkg/pb/problem/v1 "$output/pkg/pb/problem/v1"
fi
