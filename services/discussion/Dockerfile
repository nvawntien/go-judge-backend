# Build from the repository root. Packaging only; runtime registration is separate.
FROM golang:1.25.8-alpine@sha256:8e02eb337d9e0ea459e041f1ee5eece41cbb61f1d83e7d883a3e2fb4862063fa AS builder
WORKDIR /workspace
RUN printf 'go 1.25.8\n\nuse (\n\t./pkg\n\t./services/discussion\n)\n' > go.work
COPY pkg/go.mod pkg/go.sum ./pkg/
COPY services/discussion/go.mod services/discussion/go.sum ./services/discussion/
RUN --mount=type=cache,target=/go/pkg/mod cd services/discussion && go mod download
COPY pkg/ ./pkg/
COPY services/discussion/ ./services/discussion/
ARG SOURCE_DATE_EPOCH
RUN --mount=type=cache,target=/root/.cache/go-build --mount=type=cache,target=/go/pkg/mod \
    cd services/discussion && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/discussion ./cmd/server && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/healthcheck ./cmd/healthcheck
FROM scratch
ARG VERSION
ARG COMMIT_SHA
ARG BUILD_TIME
LABEL org.opencontainers.image.title="discussion-service" \
      org.opencontainers.image.source="https://github.com/nvawntien/astracode" \
      org.opencontainers.image.revision="${COMMIT_SHA}" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.created="${BUILD_TIME}"
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /out/ /app/
USER 65532:65532
WORKDIR /app
ENTRYPOINT ["/app/discussion"]
