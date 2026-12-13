FROM ghcr.io/pressly/goose:v3.30.0@sha256:be517314f6a530e7e8eb2b026e3607b05ca92742a791e64fb79901d9618f2236 AS goose
FROM postgres:15.6-alpine@sha256:8a8d55343d6fc456cb183453e3094ff140b984157b36b48f817dd581654f2aec
RUN apk add --no-cache python3
COPY --from=goose /usr/local/bin/goose /usr/local/bin/goose
COPY services/notification/migrations/ /migrations/notification/
COPY services/auth/migrations/ /migrations/auth/
COPY services/problem/migrations/ /migrations/problem/
COPY services/submission/migrations/ /migrations/submission/
COPY --chmod=0755 infra/postgres/managed/astra-migrate /usr/local/bin/astra-migrate
WORKDIR /migrations
RUN set -eu; sha256sum */*.sql > sha256sums; \
    printf '3\n' > release.version; for service in auth problem submission notification; do \
      count=0; for file in "$service"/*.sql; do \
        count=$((count + 1)); version=$(printf '%05d' "$count"); \
        case "$file" in "$service/$version"_*.sql) ;; *) exit 1 ;; esac; \
      done; printf '%s\n' "$count" > "$service.version"; \
    done
COPY infra/postgres/managed/catalog.sql infra/postgres/managed/notification-catalog.sql infra/postgres/managed/package-prefixes.sh /platform/
COPY infra/postgres/managed/coordinator.py infra/postgres/managed/gitops-migrate.py /platform/
COPY infra/azure/lifecycle/release_profile.py infra/azure/lifecycle/telemetry_storage.py /platform/
RUN chmod -R a+rX /migrations /platform && chown postgres /migrations \
    && su-exec postgres sh /platform/package-prefixes.sh && chown -R root:root /migrations
USER 65532:65532
RUN PYTHONPATH=/platform python3 -c 'import runpy; runpy.run_path("/platform/gitops-migrate.py")'
ENTRYPOINT ["/usr/local/bin/astra-migrate"]
