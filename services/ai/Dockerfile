# Build from the repository root.
FROM golang:1.25.8-alpine@sha256:8e02eb337d9e0ea459e041f1ee5eece41cbb61f1d83e7d883a3e2fb4862063fa AS builder
WORKDIR /workspace
RUN printf 'go 1.25.8\n\nuse (\n\t./pkg\n\t./services/ai\n)\n' > go.work
COPY pkg/go.mod pkg/go.sum ./pkg/
COPY services/ai/go.mod services/ai/go.sum ./services/ai/
RUN --mount=type=cache,target=/go/pkg/mod cd services/ai && go mod download
COPY pkg/ ./pkg/
COPY services/ai/ ./services/ai/
ARG SOURCE_DATE_EPOCH
RUN --mount=type=cache,target=/root/.cache/go-build --mount=type=cache,target=/go/pkg/mod \
    cd services/ai && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/ai ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/healthcheck ./cmd/healthcheck
FROM scratch
ARG VERSION
ARG COMMIT_SHA
ARG BUILD_TIME
LABEL org.opencontainers.image.title="ai-service" \
      org.opencontainers.image.source="https://github.com/nvawntien/astracode" \
      org.opencontainers.image.revision="${COMMIT_SHA}" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.created="${BUILD_TIME}"
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /out/ /app/
USER 65532:65532
WORKDIR /app
EXPOSE 8087
ENTRYPOINT ["/app/ai"]
