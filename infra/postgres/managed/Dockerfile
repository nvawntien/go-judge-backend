FROM ghcr.io/pressly/goose:v3.30.0@sha256:be517314f6a530e7e8eb2b026e3607b05ca92742a791e64fb79901d9618f2236 AS goose
FROM golang:1.25.8-alpine AS transition
ARG RELEASE_PROFILE=3
WORKDIR /workspace
COPY pkg/ ./pkg/
COPY services/submission/ ./services/submission/
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    mkdir /tools && if [ "$RELEASE_PROFILE" = 5 ]; then \
      printf 'go 1.25.8\nuse (\n./pkg\n./services/submission\n)\n' > go.work; \
      CGO_ENABLED=0 go build -trimpath -o /tools/practice-upgrade ./services/submission/cmd/practice-upgrade; \
    fi
FROM postgres:15.6-alpine@sha256:8a8d55343d6fc456cb183453e3094ff140b984157b36b48f817dd581654f2aec
RUN apk add --no-cache python3
COPY --from=transition /tools/ /usr/local/bin/
COPY --from=goose /usr/local/bin/goose /usr/local/bin/goose
COPY services/notification/migrations/*.sql /migrations/notification/
COPY services/auth/migrations/ /migrations/auth/
COPY services/problem/migrations/ /migrations/problem/
COPY services/submission/migrations/ /migrations/submission/
COPY --chmod=0755 infra/postgres/managed/astra-migrate /usr/local/bin/astra-migrate
# Historical profiles keep their original SQL inventories.
ARG RELEASE_PROFILE=3
COPY services/contest/migrations/ /candidate/contest/
COPY services/notification/migrations/admission/00006_inapp_admission.sql /candidate/
COPY services/learning/migrations/*.sql services/learning/migrations-learning/*.sql /candidate/learning/
COPY services/problem/migrations-learning/00010_practice.sql /candidate/problem/
COPY services/submission/migrations-learning/00003_practice.sql /candidate/submission/
COPY services/auth/migrations-notices/*.sql /candidate/notices/auth/
COPY services/notification/migrations-notices/*.sql /candidate/notices/notification/
COPY services/problem/migrations-template/*.sql /candidate/template/
COPY services/problem/migrations-reference/*.sql /candidate/reference/
COPY services/auth/migrations-signup/*.sql /candidate/signup/
COPY services/analytics/migrations/*.sql /candidate/analytics/
COPY services/discussion/migrations/*.sql /candidate/discussion/
COPY services/notification/migrations-community/*.sql /candidate/community/
COPY services/auth/migrations-social/*.sql /candidate/social/auth/
COPY services/notification/migrations-social/*.sql /candidate/social/notification/
COPY services/contest/migrations-focus/*.sql /candidate/social/contest/
COPY services/problem/migrations-gamification/*.sql /candidate/activity/problem/
COPY services/learning/migrations-gamification/*.sql /candidate/activity/learning/
COPY services/problem/migrations-premium/*.sql /candidate/premium/problem/
COPY services/submission/migrations-premium/*.sql /candidate/premium/submission/
COPY services/notification/migrations-premium-mail/00010_premium_mail.sql /candidate/design/notification/
COPY services/notification/migrations-design/*.sql /candidate/design/notification/
COPY services/learning/migrations-design/*.sql /candidate/design/learning/
WORKDIR /migrations
RUN set -eu; owners="auth problem submission notification"; \
    case "$RELEASE_PROFILE" in 3) ;; 4|5|6|7|8|9|10|11|12|13|14) cp -R /candidate/contest .; cp /candidate/00006_inapp_admission.sql notification/; owners="$owners contest" ;; *) exit 1 ;; esac; \
    if [ "$RELEASE_PROFILE" -ge 5 ]; then \
      cp -R /candidate/learning .; cp /candidate/problem/*.sql problem/; cp /candidate/submission/*.sql submission/; \
      if [ "$RELEASE_PROFILE" = 5 ]; then test -x /usr/local/bin/practice-upgrade; fi; owners="$owners learning"; \
    fi; \
    if [ "$RELEASE_PROFILE" -ge 12 ]; then cp /candidate/notices/auth/*.sql auth/; cp /candidate/notices/notification/*.sql notification/; fi; \
    if [ "$RELEASE_PROFILE" -ge 11 ]; then cp /candidate/template/*.sql problem/; fi; \
    if [ "$RELEASE_PROFILE" -ge 10 ]; then cp /candidate/reference/*.sql problem/; fi; \
    if [ "$RELEASE_PROFILE" = 14 ]; then cp /candidate/design/learning/*.sql learning/; cp /candidate/design/notification/*.sql notification/; fi; \
    if [ "$RELEASE_PROFILE" -ge 13 ]; then cp /candidate/signup/*.sql auth/; cp -R /candidate/analytics .; owners="$owners analytics"; fi; \
    if [ "$RELEASE_PROFILE" -ge 9 ]; then cp -R /candidate/discussion .; cp /candidate/community/*.sql notification/; owners="$owners discussion"; fi; \
    if [ "$RELEASE_PROFILE" -ge 8 ]; then for owner in auth notification contest; do cp /candidate/social/$owner/*.sql "$owner/"; done; fi; \
    if [ "$RELEASE_PROFILE" -ge 7 ]; then cp /candidate/activity/problem/*.sql problem/; cp /candidate/activity/learning/*.sql learning/; fi; \
    if [ "$RELEASE_PROFILE" -ge 6 ]; then cp /candidate/premium/problem/*.sql problem/; cp /candidate/premium/submission/*.sql submission/; fi; \
    sha256sum */*.sql > sha256sums; \
    printf '%s\n' "$RELEASE_PROFILE" > release.version; for service in $owners; do \
      count=0; for file in "$service"/*.sql; do \
        count=$((count + 1)); version=$(printf '%05d' "$count"); \
        case "$file" in "$service/$version"_*.sql) ;; *) exit 1 ;; esac; \
      done; printf '%s\n' "$count" > "$service.version"; \
    done
COPY infra/postgres/managed/catalog.sql infra/postgres/managed/notification-catalog.sql infra/postgres/managed/package-prefixes.sh /platform/
COPY infra/postgres/managed/coordinator.py infra/postgres/managed/gitops-migrate.py infra/postgres/managed/first-install.py /platform/
COPY infra/azure/lifecycle/release_profile.py infra/azure/lifecycle/telemetry_storage.py /platform/
RUN chmod -R a+rX /migrations /platform && chown postgres /migrations \
    && su-exec postgres sh /platform/package-prefixes.sh && chown -R root:root /migrations
USER 65532:65532
RUN PYTHONPATH=/platform python3 -c 'import runpy; runpy.run_path("/platform/gitops-migrate.py")'
ENTRYPOINT ["/usr/local/bin/astra-migrate"]
