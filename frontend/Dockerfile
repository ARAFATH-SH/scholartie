# The ScholarTie web client for production (docker-compose.prod.yml, docs/deploy.md): a
# `next build` with output "standalone", run by Node.js as a non-root user.
#
# API_URL and the NEXT_PUBLIC_ addresses are fixed when `next build` runs (docs/decisions.md,
# 2026-10-09 and 2026-11-06), so they are build arguments: the compose file passes them from
# .env.prod. APP_BASE_URL and STORAGE_ORIGIN are read per request (src/proxy.ts), from the
# container's environment.

FROM node:22.23.3-alpine@sha256:0a7108bf6c7bf5de370ffb1a3ed6be93d405b43ff159f681a8d18c0e2bc2e402 AS deps
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund

FROM node:22.23.3-alpine@sha256:0a7108bf6c7bf5de370ffb1a3ed6be93d405b43ff159f681a8d18c0e2bc2e402 AS build
WORKDIR /app
ARG API_URL
ARG NEXT_PUBLIC_WS_URL
ARG NEXT_PUBLIC_SYNC_URL
ARG APP_BASE_URL
RUN test -n "$API_URL" && test -n "$NEXT_PUBLIC_WS_URL" && test -n "$NEXT_PUBLIC_SYNC_URL" \
  || (echo "set the build arguments API_URL, NEXT_PUBLIC_WS_URL and NEXT_PUBLIC_SYNC_URL" && exit 1)
ENV API_URL=$API_URL NEXT_PUBLIC_WS_URL=$NEXT_PUBLIC_WS_URL NEXT_PUBLIC_SYNC_URL=$NEXT_PUBLIC_SYNC_URL \
    APP_BASE_URL=$APP_BASE_URL NEXT_TELEMETRY_DISABLED=1
COPY --from=deps /app/node_modules ./node_modules
COPY . .
RUN npm run build

FROM node:22.23.3-alpine@sha256:0a7108bf6c7bf5de370ffb1a3ed6be93d405b43ff159f681a8d18c0e2bc2e402
WORKDIR /app
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 HOSTNAME=0.0.0.0 PORT=3000
COPY --from=build --chown=node:node /app/.next/standalone ./
COPY --from=build --chown=node:node /app/.next/static ./.next/static
COPY --from=build --chown=node:node /app/public ./public
USER node
EXPOSE 3000
HEALTHCHECK --interval=10s --timeout=3s --start-period=20s --retries=3 \
  CMD wget -q -O /dev/null http://127.0.0.1:3000/ || exit 1
CMD ["node", "server.js"]
