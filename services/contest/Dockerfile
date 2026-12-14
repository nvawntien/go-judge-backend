FROM golang:1.25.8-alpine AS builder
ARG CONTEST_BUILD_TAGS=""
WORKDIR /workspace
COPY pkg/go.mod pkg/go.sum ./pkg/
COPY services/contest/go.mod services/contest/go.sum ./services/contest/
RUN printf 'go 1.25.8\nuse (\n ./pkg\n ./services/contest\n)\n' > go.work
RUN --mount=type=cache,target=/go/pkg/mod cd services/contest && go mod download
COPY pkg/ ./pkg/
COPY services/contest/ ./services/contest/
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
 cd services/contest && CGO_ENABLED=0 go build -tags="$CONTEST_BUILD_TAGS" -trimpath -ldflags='-s -w' -o /contest-service ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /contest-service /app/contest-service
USER 65532:65532
ENV CONTEST_HTTP_ADDR=0.0.0.0:8085 GIN_MODE=release
EXPOSE 8085
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
 CMD wget -qO- http://127.0.0.1:8085/healthz || exit 1
ENTRYPOINT ["/app/contest-service"]
