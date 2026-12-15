FROM node:22-alpine@sha256:c610fcdfb1d5b4740dd70c284ed3cb16bb857e0f7166196e36a5501df7a3aa32 AS dependencies

WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci

FROM node:22-alpine@sha256:c610fcdfb1d5b4740dd70c284ed3cb16bb857e0f7166196e36a5501df7a3aa32 AS builder

WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1
ARG NEXT_PUBLIC_NOTIFICATION_REVIEW_DETAILS=false
ENV NEXT_PUBLIC_NOTIFICATION_REVIEW_DETAILS=$NEXT_PUBLIC_NOTIFICATION_REVIEW_DETAILS
ARG NEXT_PUBLIC_CPP_TEMPLATE=false
ENV NEXT_PUBLIC_CPP_TEMPLATE=$NEXT_PUBLIC_CPP_TEMPLATE
ARG NEXT_PUBLIC_ACTIVITY_REPORT=false
ENV NEXT_PUBLIC_ACTIVITY_REPORT=${NEXT_PUBLIC_ACTIVITY_REPORT}
ARG NEXT_PUBLIC_ADMIN_DASHBOARD=false
ENV NEXT_PUBLIC_ADMIN_DASHBOARD=$NEXT_PUBLIC_ADMIN_DASHBOARD
ARG NEXT_PUBLIC_CODING_REFERENCE=false
ENV NEXT_PUBLIC_CODING_REFERENCE=$NEXT_PUBLIC_CODING_REFERENCE
ARG NEXT_PUBLIC_FOLLOW_ENABLED=false
ENV NEXT_PUBLIC_FOLLOW_ENABLED=$NEXT_PUBLIC_FOLLOW_ENABLED
ARG NEXT_PUBLIC_NOTIFICATIONS_ENABLED=false
ENV NEXT_PUBLIC_NOTIFICATIONS_ENABLED=$NEXT_PUBLIC_NOTIFICATIONS_ENABLED
COPY --from=dependencies /app/node_modules ./node_modules
COPY . .
RUN mkdir -p public && npm run build

FROM node:22-alpine@sha256:c610fcdfb1d5b4740dd70c284ed3cb16bb857e0f7166196e36a5501df7a3aa32 AS runtime

ENV NODE_ENV=production \
    NEXT_TELEMETRY_DISABLED=1 \
    HOSTNAME=0.0.0.0 \
    PORT=3000

WORKDIR /app
RUN addgroup --system --gid 1001 nodejs && \
    adduser --system --uid 1001 nextjs

COPY --from=builder --chown=nextjs:nodejs /app/.next/standalone ./
COPY --from=builder --chown=nextjs:nodejs /app/.next/static ./.next/static
COPY --from=builder --chown=nextjs:nodejs /app/public ./public

USER nextjs
EXPOSE 3000

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
  CMD wget -qO- http://127.0.0.1:3000/ >/dev/null || exit 1

CMD ["node", "server.js"]
